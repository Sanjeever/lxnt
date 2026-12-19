package linux

import (
	"encoding/binary"
	"slices"
)

// WithGroups 为镜像初始身份建立独立的有序附加组表。
func (user Owner) WithGroups(groups []uint32) Owner {
	list := slices.Clone(groups)
	slices.Sort(list)
	user.groups = &list
	return user
}

func (user Owner) inGroup(id uint32) bool {
	if user.GID == id {
		return true
	}
	if user.groups == nil {
		return false
	}
	_, found := slices.BinarySearch(*user.groups, id)
	return found
}

func (t *Task) getgroups(size int32, addr uint64) int64 {
	if size < 0 {
		return einval
	}
	if t.groups == nil {
		return 0
	}
	list := *t.groups
	if size == 0 {
		return int64(len(list))
	}
	if int(size) < len(list) {
		return einval
	}
	raw := make([]byte, 4*len(list))
	for i, gid := range list {
		binary.LittleEndian.PutUint32(raw[4*i:], gid)
	}
	if t.Memory.Write(addr, raw) != nil {
		return efault
	}
	return int64(len(list))
}

func (t *Task) setgroups(size int32, addr uint64) int64 {
	if t.uid != 0 {
		return eperm
	}
	if size < 0 || size > 65536 {
		return einval
	}
	if size == 0 {
		t.groups = nil
		return 0
	}
	raw := make([]byte, 4*size)
	if t.Memory.Read(addr, raw) != nil {
		return efault
	}
	list := make([]uint32, size)
	for i := range list {
		list[i] = binary.LittleEndian.Uint32(raw[4*i:])
		if list[i] == ^uint32(0) {
			return einval
		}
	}
	slices.Sort(list)
	t.groups = &list
	return 0
}
