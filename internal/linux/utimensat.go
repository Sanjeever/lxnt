package linux

import (
	"encoding/binary"
	"time"
)

// 同一个节点的路径和已打开的描述符共用这些时间戳。
type FileTimes struct {
	Access time.Time `json:"access"` // 上次访问时间
	Modify time.Time `json:"modify"` // 上次修改内容的时间
	Change time.Time `json:"change"` // 上次修改节点状态的时间
}

func (t *Task) utimensat(dirfd int32, path, times uint64, flags uint32) int64 {
	const now, omit = 0x3fffffff, 0x3ffffffe
	var seconds [2]int64
	nanos := [2]int64{now, now}
	if times != 0 {
		var raw [32]byte
		if t.Memory.Read(times, raw[:]) != nil {
			return efault
		}
		for i := range nanos {
			seconds[i] = int64(binary.LittleEndian.Uint64(raw[i*16:]))
			nanos[i] = int64(binary.LittleEndian.Uint64(raw[i*16+8:]))
		}
		// 两个时间均为 UTIME_OMIT 时，Linux 不查路径或描述符。
		if nanos[0] == omit && nanos[1] == omit {
			return 0
		}
	}
	node, errno := t.timeTarget(dirfd, path, flags)
	if errno != 0 {
		return errno
	}
	for _, ns := range nanos {
		if ns != now && ns != omit && (ns < 0 || ns >= 1e9) {
			return einval
		}
	}
	if node == 0 || !t.Files[node-1].Created {
		return enosys
	}
	f := &t.Files[node-1]
	if t.uid != 0 && f.Owner.UID != t.uid {
		if nanos[0] != now || nanos[1] != now {
			return eperm
		}
		if f.access(t.Identity())&2 == 0 {
			return eacces
		}
	}
	updated := FileTimes{Access: t.rootCreated.UTC(), Modify: t.rootCreated.UTC()}
	if f.Times != nil {
		updated = *f.Times
	}
	updated.Change = time.Now().UTC()
	for i, dst := range []*time.Time{&updated.Access, &updated.Modify} {
		switch nanos[i] {
		case now:
			*dst = updated.Change
		case omit:
			continue
		default:
			*dst = time.Unix(seconds[i], nanos[i]).UTC()
		}
	}
	f.Times = &updated
	t.FilesChanged = t.FilesChanged || t.inVolume(f.Name)
	return 0
}

func (t *Task) timeTarget(dirfd int32, path uint64, flags uint32) (uint16, int64) {
	const noFollow, emptyPath = 0x100, 0x1000
	if flags & ^uint32(noFollow|emptyPath) != 0 || path == 0 && dirfd != atFDCWD && flags != 0 {
		return 0, einval
	}
	if path != 0 {
		name, errno := t.pathname(path)
		if errno == 0 {
			node, _, errno := t.resolveAt(dirfd, name, flags&noFollow == 0)
			return node, errno
		}
		if errno != enoent || flags&emptyPath == 0 {
			return 0, errno
		}
	} else if dirfd == atFDCWD {
		return 0, efault
	}
	if dirfd == atFDCWD {
		return t.CWD.node, 0
	}
	switch t.descriptor(uint32(dirfd)) {
	case fileFD, rootFD:
		return t.fds[dirfd].node, 0
	case closedFD:
		return 0, ebadf
	default:
		return 0, enosys
	}
}
