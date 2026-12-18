package linux

import (
	"bytes"
	"encoding/binary"
	"errors"
)

const pipeCapacity = 64 << 10

const (
	in      = 0x001 | 0x040
	out     = 0x004 | 0x100
	pollErr = 0x008
	hup     = 0x010
	invalid = 0x020
)

func (f *openFile) events(events uint16) uint16 {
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
			case pipeReadFD, pipeWriteFD, socketFD:
				result = t.fds[fd].events(events)
			default:
				return enosys
			}
		}
		if result != 0 {
			ready++
		}
		binary.LittleEndian.PutUint16(raw[i+6:], result)
	}
	if ready == 0 && timeout != 0 {
		return enosys
	}
	for i := 6; i < len(raw); i += 8 {
		if err := t.Memory.Write(addr+uint64(i), raw[i:i+2]); err != nil {
			return efault
		}
	}
	return ready
}

type pipe struct {
	data             bytes.Buffer
	readers, writers int
}

func (p *pipe) ref(kind descriptor, delta int) {
	if kind == pipeReadFD {
		p.readers += delta
	} else {
		p.writers += delta
	}
}

func (t *Task) pipe(addr uint64) int64 {
	p := new(pipe)
	r := t.install(0, &openFile{kind: pipeReadFD, pipe: p}, false)
	if r < 0 {
		return r
	}
	w := t.install(uint32(r)+1, &openFile{kind: pipeWriteFD, flags: 1, pipe: p}, false)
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

func (t *Task) readPipe(p *pipe, addr, count uint64) (int64, error) {
	if count == 0 {
		return 0, nil
	}
	if p.data.Len() == 0 {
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

func (t *Task) writePipe(p *pipe, vectors []buffer) (int64, error) {
	var size uint64
	for _, v := range vectors {
		size += v.size
	}
	if size == 0 {
		return 0, nil
	}
	if p.readers == 0 {
		return 0, errors.New("guest pipe write requires SIGPIPE delivery")
	}
	if size > uint64(pipeCapacity-p.data.Len()) {
		return 0, errors.New("guest pipe write would block")
	}
	// 提交前读取全部向量，错误时保留原有队列。
	p.data.Grow(int(size))
	dst := p.data.AvailableBuffer()[:size]
	offset := uint64(0)
	for _, v := range vectors {
		if err := t.Memory.Read(v.addr, dst[offset:offset+v.size]); err != nil {
			return efault, nil
		}
		offset += v.size
	}
	p.data.Write(dst)
	return int64(size), nil
}
