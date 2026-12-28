package linux

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Sanjeever/lxnt/internal/cpu"
)

const pipeCapacity = 64 << 10
const epipe = -32

const (
	in      = 0x001 | 0x040
	out     = 0x004 | 0x100
	pollErr = 0x008
	hup     = 0x010
	invalid = 0x020
)

func (t *Task) fileEvents(f *openFile, events uint16) uint16 {
	if f.kind == signalFD {
		if _, sig := t.selectedSignal(f.sigMask); sig != 0 {
			return events & 1
		}
		return 0
	}
	if f.stream != nil {
		return f.stream.events(events)
	}
	p := f.pipe
	var result uint16
	if f.kind == pipeReadFD {
		if p.data.Len() > 0 {
			result = events & in
		}
		if p.writers == 0 {
			result |= hup
		}
	} else {
		if p.data.Len() < pipeCapacity {
			result = events & out
		}
		if p.readers == 0 {
			result |= pollErr
		}
	}
	return result
}

// poll 处理能立即确定结果的来宾描述符，不阻塞宿主。
func (t *Task) poll(addr uint64, count uint32, timeout int32) int64 {
	if count > t.nofile.soft {
		return einval
	}
	raw := t.buf[:count*8]
	if err := t.Memory.Read(addr, raw); err != nil {
		return efault
	}
	n := t.pollEntries(addr, raw, timeout != 0)
	if n == 0 && timeout != 0 {
		return enosys
	}
	return n
}

func (t *Task) pollEntries(addr uint64, raw []byte, waiting bool) int64 {
	var ready int64
	for i := 0; i < len(raw); i += 8 {
		fd := binary.LittleEndian.Uint32(raw[i:])
		events := binary.LittleEndian.Uint16(raw[i+4:])
		var result uint16
		if int32(fd) >= 0 {
			switch t.descriptor(fd) {
			case closedFD:
				result = invalid
			case fileFD:
				result = events & (in | out)
			case signalFD, pipeReadFD, pipeWriteFD, socketFD:
				result = t.fileEvents(t.fds[fd].openFile, events)
			default:
				return enosys
			}
		}
		if result != 0 {
			ready++
		}
		binary.LittleEndian.PutUint16(raw[i+6:], result)
	}
	if ready == 0 && waiting {
		return 0
	}
	for i := 6; i < len(raw); i += 8 {
		if err := t.Memory.Write(addr+uint64(i), raw[i:i+2]); err != nil {
			return efault
		}
	}
	return ready
}

type pipe struct {
	inode   uint64       // 两端和重复描述符共享的来宾管道编号
	uid     uint32       // 建立管道的来宾用户，重新打开时校验
	gid     uint32       // 建立管道时的来宾主组
	data    bytes.Buffer // 尚未被读端消费的数据
	readers int          // 仍持有读端的引用数
	writers int          // 仍持有写端的引用数
	reset   bool         // Unix 流的对端丢弃了未读数据，等待读取 ECONNRESET
	async   bool         // 读端启用异步输入通知
	owner   *signalQueue // F_SETOWN 选定的 SIGIO 接收队列
}

func (p *pipe) notifyInput() {
	if p.async && p.owner != nil && p.readers != 0 {
		p.owner.pending |= 1 << (sigIO - 1)
	}
}

func (p *pipe) ref(kind descriptor, delta int) {
	if kind == pipeReadFD {
		p.readers += delta
	} else {
		p.writers += delta
	}
}

func (t *Task) pipe(addr uint64) int64 {
	return t.pipe2(addr, 0)
}

func (t *Task) pipe2(addr uint64, flags uint32) int64 {
	if flags&^(nonblockFlag|cloexecFlag) != 0 {
		return einval
	}
	t.lastPipe++
	p := &pipe{uid: t.uid, gid: t.gid, inode: uint64(stderrFD) + t.lastPipe}
	return t.installPair(addr, flags&cloexecFlag != 0,
		&openFile{kind: pipeReadFD, pipe: p, flags: flags & nonblockFlag},
		&openFile{kind: pipeWriteFD, flags: 1 | flags&nonblockFlag, pipe: p})
}

// MountPipeDescriptors 只在已有 /dev 且镜像未声明 /dev/fd 时提供来宾管道入口。
func MountPipeDescriptors(files []File) ([]File, error) {
	dev := findNode(files, "dev")
	if dev == 0 || !files[dev-1].Directory || findNode(files, "dev/fd") != 0 {
		return files, nil
	}
	if len(files) >= FileLimit(files) {
		return nil, fmt.Errorf("no guest file slot for /dev/fd")
	}
	return append(files, File{Name: "dev/fd", Directory: true, Owner: &Owner{}, Mode: 0555, pipeDirectory: true}), nil
}

func (t *Task) pipePath(missing string) (string, bool) {
	name, ok := strings.CutPrefix(missing, "dev/fd/")
	if !ok || strings.Contains(name, "/") {
		return "", false
	}
	dir := findNode(t.Files, "dev/fd")
	return name, dir != 0 && t.Files[dir-1].pipeDirectory
}

func (t *Task) pipeReadEnd(name string, flags uint32) (*openFile, int64) {
	n, err := strconv.ParseUint(name, 10, 32)
	if err != nil || strconv.FormatUint(n, 10) != name || t.descriptor(uint32(n)) == closedFD {
		return nil, enoent
	}
	if flags&directoryFlag != 0 {
		return nil, enotdir
	}
	if flags&noFollowFlag != 0 {
		return nil, eloop
	}
	entry := t.fds[n]
	if entry.kind != pipeReadFD || entry.pipe.uid != t.uid || flags&^(cloexecFlag|nonblockFlag|largefileFlag) != 0 {
		return nil, eacces
	}
	return entry.openFile, 0
}

func (t *Task) installPair(addr uint64, cloexec bool, first, second *openFile) int64 {
	r := t.install(0, first, cloexec)
	if r < 0 {
		return r
	}
	w := t.install(uint32(r)+1, second, cloexec)
	if w < 0 {
		t.close(uint32(r))
		return w
	}
	var pair [8]byte
	binary.LittleEndian.PutUint32(pair[:], uint32(r))
	binary.LittleEndian.PutUint32(pair[4:], uint32(w))
	if err := t.Memory.Write(addr, pair[:]); err != nil {
		t.close(uint32(r))
		t.close(uint32(w))
		return efault
	}
	return 0
}

type pipeReadWait struct {
	pipe  *pipe          // 读取端持有的管道
	addr  uint64         // 来宾目标缓冲区地址
	count uint64         // 最多读取的字节数
	regs  *cpu.Registers // 就绪或被信号中断后写回结果
}

type pipeWriteWait struct {
	pipe    *pipe          // 等待腾出空间的管道
	vectors []buffer       // 尚未写入的来宾区间，向量表已在系统调用入口复制
	left    uint64         // 剩余字节数
	written int64          // 信号中断或后续访问出错时应返回的已写字节数
	regs    *cpu.Registers // 写入完成或中断时恢复的寄存器
}

func (t *Task) readPipe(p *pipe, addr, count uint64) (int64, error) {
	if count == 0 {
		return 0, nil
	}
	if p.data.Len() == 0 {
		if p.reset {
			p.reset = false
			return econnreset, nil
		}
		if p.writers != 0 {
			return 0, errors.New("guest pipe read would block")
		}
		return 0, nil
	}
	n := t.Memory.WritablePrefix(addr, int(min(count, uint64(p.data.Len()))))
	if n == 0 {
		return efault, nil
	}
	if err := t.Memory.Write(addr, p.data.Bytes()[:n]); err != nil {
		return 0, err
	}
	p.data.Next(n)
	return int64(n), nil
}

func (t *Task) writePipe(entry *openFile, vectors []buffer) (int64, error) {
	p := entry.pipe
	var size uint64
	for _, v := range vectors {
		size += v.size
	}
	if size == 0 {
		return 0, nil
	}
	if p.readers == 0 {
		return t.brokenPipe(0)
	}
	if free := uint64(pipeCapacity - p.data.Len()); size > free {
		if entry.flags&nonblockFlag == 0 {
			if t.Threaded() || len(t.processes) <= 1 {
				return 0, errors.New("guest pipe write would block")
			}
			w := &pipeWriteWait{pipe: p, vectors: vectors, left: size}
			n, err := t.advancePipeWrite(w)
			if n == eagain {
				t.pipeWrite = w
			}
			return n, err
		}
		// PIPE_BUF 以内的写入必须原子完成，较长请求可短写。
		if size <= 4096 || free == 0 {
			return eagain, nil
		}
		size = free
	}
	return t.copyToPipe(p, vectors, size), nil
}

func (t *Task) brokenPipe(written int64) (int64, error) {
	if t.actions[sigPipe-1].handler != 1 {
		return 0, errors.New("guest pipe write requires SIGPIPE delivery")
	}
	if written != 0 {
		return written, nil
	}
	return epipe, nil
}

// 没有可用空间时以 EAGAIN 通知调度器继续等待，不向阻塞写入的来宾返回该值。
func (t *Task) advancePipeWrite(w *pipeWriteWait) (int64, error) {
	if w.pipe.readers == 0 {
		return t.brokenPipe(w.written)
	}
	free := uint64(pipeCapacity - w.pipe.data.Len())
	if free == 0 || w.written == 0 && w.left <= 4096 && w.left > free {
		return eagain, nil
	}
	n := t.copyToPipe(w.pipe, w.vectors, min(free, w.left))
	if n < 0 {
		if w.written != 0 {
			return w.written, nil
		}
		return n, nil
	}
	w.written += n
	w.left -= uint64(n)
	if w.left == 0 {
		return w.written, nil
	}
	skip := uint64(n)
	for skip >= w.vectors[0].size {
		skip -= w.vectors[0].size
		w.vectors = w.vectors[1:]
	}
	w.vectors[0].addr += skip
	w.vectors[0].size -= skip
	return eagain, nil
}

func (t *Task) copyToPipe(p *pipe, vectors []buffer, size uint64) int64 {
	// 提交前读取全部向量，错误时保留原有队列。
	p.data.Grow(int(size))
	dst := p.data.AvailableBuffer()[:size]
	offset := uint64(0)
	for _, v := range vectors {
		n := min(v.size, size-offset)
		if n == 0 {
			continue
		}
		if err := t.Memory.Read(v.addr, dst[offset:offset+n]); err != nil {
			return efault
		}
		offset += n
		if offset == size {
			break
		}
	}
	p.data.Write(dst)
	return int64(size)
}
