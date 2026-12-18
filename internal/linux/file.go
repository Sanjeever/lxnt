package linux

import "io"

// 绑定文件由宿主预先打开。多个来宾描述符各自维护偏移，不共享宿主游标。
type ReadOnlyFile interface {
	io.ReaderAt
	Size() (int64, error)
}

const MaxWritten = 16 << 20

func (t *Task) LoadFiles(files []File) {
	t.Files = files
	t.FilesChanged = false
	t.written = 0
	for _, f := range files {
		if f.Created {
			t.written += len(f.Data)
		}
	}
}

func (t *Task) syncFile(fd uint32) int64 {
	switch t.descriptor(fd) {
	case closedFD:
		return ebadf
	case fileFD:
		if !t.Files[t.fds[fd].node-1].Created {
			return enosys
		}
	case rootFD:
	default:
		return einval
	}
	if t.SyncVolume == nil {
		return enosys
	}
	// 卷作为单个归档提交。文件和目录同步都覆盖当前全部可写文件。
	if t.FilesChanged {
		if err := t.SyncVolume(t.Files); err != nil {
			const eio = -5
			return eio
		}
		t.FilesChanged = false
	}
	return 0
}

func (f *File) permissions() uint32 {
	if f.Executable {
		return 0o555
	}
	if !f.Created {
		return 0o444
	}
	return f.Mode
}

func (f *File) readAt(cursor uint32, count uint64, buf []byte) ([]byte, error) {
	if f.Source == nil {
		b := f.Data[min(int(cursor), len(f.Data)):]
		return b[:min(count, uint64(len(b)))], nil
	}
	n, err := f.Source.ReadAt(buf[:min(count, uint64(len(buf)))], int64(cursor))
	if err != nil && err != io.EOF {
		return nil, err
	}
	return buf[:n], nil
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
			space := len(f.Data) + MaxWritten - t.written - at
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
			t.FilesChanged = true
			at += n
			entry.cursor = uint32(at)
			done += int64(n)
			v.addr += uint64(n)
			v.size -= uint64(n)
		}
	}
	return done
}
