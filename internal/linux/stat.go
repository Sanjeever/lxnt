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

func (t *Task) lookup(addr uint64) int64 {
	path, errno := t.pathname(addr)
	if errno != 0 {
		return errno
	}
	// 根目录和工作目录均指向同一个空目录。逐项查找，不能消去不存在的父路径。
	for len(path) > 0 {
		var part []byte
		part, path, _ = bytes.Cut(path, []byte("/"))
		if len(part) > 255 {
			return enametoolong
		}
		switch string(part) {
		case "", ".", "..":
		default:
			return enoent
		}
	}
	return 0
}

func (t *Task) stat(addr, out uint64) int64 {
	if errno := t.lookup(addr); errno != 0 {
		return errno
	}
	// Linux x86-64 struct stat。设备和 inode 编号属于当前来宾。
	var buf [144]byte
	le := binary.LittleEndian
	le.PutUint64(buf[0:], 1)
	le.PutUint64(buf[8:], 1)
	le.PutUint64(buf[16:], 2)
	le.PutUint32(buf[24:], 0o040555)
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
	if id != 0 {
		return einval
	}
	var b [16]byte
	putTimespec(b[:], time.Now())
	if err := t.Memory.Write(addr, b[:]); err != nil {
		return efault
	}
	return 0
}
