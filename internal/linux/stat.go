package linux

import (
	"bytes"
	"encoding/binary"
	"time"
)

// 路径可能在映射末尾终止，不能要求终止符后的字节也可读。
func (t *Task) pathname(addr uint64) ([]byte, int64) {
	path := t.buf[:4096]
	for i := range path {
		if err := t.Memory.Read(addr+uint64(i), path[i:i+1]); err != nil {
			return nil, efault
		}
		if path[i] == 0 {
			if i == 0 {
				return nil, enoent
			}
			return path[:i], 0
		}
	}
	return nil, enametoolong
}

// 节点 0 表示根目录，普通文件从 1 开始编号。
func (t *Task) lookup(addr uint64) (uint16, string, int64) {
	path, errno := t.pathname(addr)
	if errno != 0 {
		return 0, "", errno
	}
	// 逐项查找，不能消去不存在的父路径。
	for len(path) > 0 {
		var part []byte
		var slash bool
		part, path, slash = bytes.Cut(path, []byte("/"))
		if len(part) > 255 {
			return 0, "", enametoolong
		}
		switch string(part) {
		case "", ".", "..":
		default:
			for i, f := range t.Files {
				if f.Name == string(part) {
					if slash {
						return 0, "", enotdir
					}
					return uint16(i + 1), "", 0
				}
			}
			if !slash {
				return 0, string(part), enoent
			}
			return 0, "", enoent
		}
	}
	return 0, "", 0
}

// 当前来宾只有根目录，所有有效目录路径均指向它。
func (t *Task) chdir(addr uint64) int64 {
	node, _, errno := t.lookup(addr)
	if errno != 0 {
		return errno
	}
	if node != 0 {
		return enotdir
	}
	return 0
}

func (t *Task) getcwd(addr, size uint64) int64 {
	const cwd = "/\x00"
	if size < uint64(len(cwd)) {
		return erange
	}
	if err := t.Memory.Write(addr, []byte(cwd)); err != nil {
		return efault
	}
	return int64(len(cwd))
}

func (t *Task) stat(addr, out uint64) int64 {
	node, _, errno := t.lookup(addr)
	if errno != 0 {
		return errno
	}
	return t.statNode(node, out)
}

func (t *Task) statNode(node uint16, out uint64) int64 {
	// Linux x86-64 struct stat。设备和 inode 编号属于当前来宾。
	var buf [144]byte
	le := binary.LittleEndian
	le.PutUint64(buf[0:], 1)
	le.PutUint64(buf[8:], uint64(node)+1)
	if node == 0 {
		le.PutUint64(buf[16:], 2)
		le.PutUint32(buf[24:], 0o040755)
	} else {
		file := &t.Files[node-1]
		size := int64(len(file.Data))
		if file.Source != nil {
			var err error
			size, err = file.Source.Size()
			if err != nil {
				const eio = -5
				return eio
			}
		}
		if file.Name != "" {
			le.PutUint64(buf[16:], 1)
		}
		le.PutUint32(buf[24:], 0o100000|t.Files[node-1].permissions())
		le.PutUint64(buf[48:], uint64(size))
		le.PutUint64(buf[64:], uint64(size+511)/512)
	}
	le.PutUint32(buf[28:], t.uid)
	le.PutUint32(buf[32:], t.gid)
	le.PutUint64(buf[56:], 4096)
	for _, off := range []int{72, 88, 104} {
		putTimespec(buf[off:], t.rootCreated)
	}
	if err := t.Memory.Write(out, buf[:]); err != nil {
		return efault
	}
	return 0
}

func putTimespec(dst []byte, value time.Time) {
	binary.LittleEndian.PutUint64(dst, uint64(value.Unix()))
	binary.LittleEndian.PutUint64(dst[8:], uint64(value.Nanosecond()))
}

func (t *Task) clockGettime(id int32, addr uint64) int64 {
	var b [16]byte
	switch id {
	case 0:
		putTimespec(b[:], time.Now())
	case 1:
		// 以本次执行为时间原点，父子进程共享同一单调时钟。
		elapsed := time.Since(t.rootCreated)
		binary.LittleEndian.PutUint64(b[:], uint64(elapsed/time.Second))
		binary.LittleEndian.PutUint64(b[8:], uint64(elapsed%time.Second))
	default:
		return einval
	}
	if err := t.Memory.Write(addr, b[:]); err != nil {
		return efault
	}
	return 0
}
