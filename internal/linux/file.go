package linux

const maxWritten = 16 << 20

func (f *File) permissions() uint32 {
	if f.Executable {
		return 0o555
	}
	if !f.created {
		return 0o444
	}
	return f.mode
}

func (f *File) remaining(cursor uint32) []byte {
	return f.Data[min(int(cursor), len(f.Data)):]
}

func (t *Task) writeFile(entry *openFile, vectors []buffer) int64 {
	if entry.flags&3 == 0 {
		return ebadf
	}
	f := &t.Files[entry.node-1]
	at := int(entry.cursor)
	if entry.flags&appendFlag != 0 {
		at = len(f.Data)
	}
	var done int64
	for _, v := range vectors {
		for v.size != 0 {
			space := len(f.Data) + maxWritten - t.written - at
			if space <= 0 {
				if done != 0 {
					return done
				}
				return enospc
			}
			n := int(min(uint64(space), uint64(len(t.buf)), v.size))
			if err := t.Memory.Read(v.addr, t.buf[:n]); err != nil {
				if done != 0 {
					return done
				}
				return efault
			}
			// 另一描述符截断文件后，原偏移与新写入位置之间的空洞读作零。
			if growth := at + n - len(f.Data); growth > 0 {
				f.Data = append(f.Data, make([]byte, growth)...)
				t.written += growth
			}
			copy(f.Data[at:], t.buf[:n])
			at += n
			entry.cursor = uint32(at)
			done += int64(n)
			v.addr += uint64(n)
			v.size -= uint64(n)
		}
	}
	return done
}
