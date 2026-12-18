package linux

import "encoding/binary"

const maxFDs = 1024

type fileLimits struct {
	soft, hard uint32
}

func (t *Task) prlimit(pid int32, resource uint32, set, get uint64) int64 {
	const rlimitNofile = 7
	if resource >= 16 {
		return einval
	}
	if resource != rlimitNofile || pid != 0 && pid != t.tid && pid != t.pid {
		return enosys
	}
	old := t.nofile
	var raw [16]byte
	if set != 0 {
		if err := t.Memory.Read(set, raw[:]); err != nil {
			return efault
		}
		soft := binary.LittleEndian.Uint64(raw[:])
		hard := binary.LittleEndian.Uint64(raw[8:])
		if soft > hard {
			return einval
		}
		if hard > uint64(old.hard) {
			return eperm
		}
		t.nofile = fileLimits{uint32(soft), uint32(hard)}
	}
	if get != 0 {
		binary.LittleEndian.PutUint64(raw[:], uint64(old.soft))
		binary.LittleEndian.PutUint64(raw[8:], uint64(old.hard))
		if err := t.Memory.Write(get, raw[:]); err != nil {
			return efault
		}
	}
	return 0
}
