package linux

func (t *Task) mapSharedFile(node uint16, offset, size, prot uint64) int64 {
	f := &t.Files[node-1]
	n := uint64(len(f.Data))
	if offset >= n || size > n-offset {
		return enosys
	}
	// 文件长度保持不变，末页不足整页的部分也由所有映射共享。
	if cap(f.Data) < f.charge() {
		data := make([]byte, n, f.charge())
		copy(data, f.Data)
		f.Data = data
	}
	end := (offset + size + 4095) &^ 4095
	addr, ok := t.Memory.MapSharedFile(node, f.Data[offset:end], prot != 0, prot&2 != 0)
	if !ok {
		return enomem
	}
	if t.mappedFiles == nil {
		t.mappedFiles = make(map[uint16]bool)
	}
	t.mappedFiles[node] = true
	return int64(addr)
}

func (t *Task) fileMapped(node uint16) bool {
	if !t.mappedFiles[node] {
		return false
	}
	if t.Memory.HasSharedFile(node) {
		return true
	}
	for _, p := range t.processes {
		if p != t && p.Memory.HasSharedFile(node) {
			return true
		}
	}
	delete(t.mappedFiles, node)
	return false
}

// 进程退出、exec 和固定映射也可移除最后一页。分配前回收已无引用的节点。
func (t *Task) reapMappedFiles() {
	for node := range t.mappedFiles {
		t.releaseUnlinked(node)
	}
}

// 当前支持同一来宾用户使用的单页 System V 共享段。ID 和键不传给宿主。
type sharedSegment struct {
	key     int32      // 来宾进程使用的 IPC 键，零表示 IPC_PRIVATE
	uid     uint32     // 创建者和所有者的来宾 UID
	size    uint64     // 请求的字节数，映射按整页取整
	page    [4096]byte // 多个进程共同读写的存储
	removed bool       // 已从键空间删除，最后一个映射解除后释放
}

// 从实际页表判断引用，覆盖 fork、exec、退出、munmap 和固定地址重映射。
func (t *Task) attached(seg *sharedSegment) bool {
	if t.Memory.HasPage(seg.page[:]) {
		return true
	}
	for _, p := range t.processes {
		if p != t && p.Memory.HasPage(seg.page[:]) {
			return true
		}
	}
	return false
}

func (t *Task) shmget(key int32, size uint64, flags uint32) int64 {
	const create, exclusive = 01000, 02000
	if flags&^(create|exclusive|0777) != 0 {
		return enosys
	}
	for id, seg := range t.segments {
		if seg.removed {
			if !t.attached(seg) {
				delete(t.segments, id)
			}
			continue
		}
		if key == 0 || seg.key != key {
			continue
		}
		if flags&(create|exclusive) == create|exclusive {
			return eexist
		}
		if size > seg.size {
			return einval
		}
		if t.uid != seg.uid || flags&0111 != 0 {
			return eacces
		}
		return int64(id)
	}
	if key != 0 && flags&create == 0 {
		return enoent
	}
	if size == 0 || size > 4096 {
		return einval
	}
	if flags&0777 != 0600 {
		return enosys
	}
	if len(t.segments) >= 16 {
		return enospc
	}
	if t.segments == nil {
		t.segments = make(map[int32]*sharedSegment)
	}
	t.lastSegment++
	t.segments[t.lastSegment] = &sharedSegment{key: key, uid: t.uid, size: size}
	return int64(t.lastSegment)
}

func (t *Task) shmSegment(id int32) *sharedSegment {
	seg := t.segments[id]
	if seg != nil && seg.removed && !t.attached(seg) {
		delete(t.segments, id)
		return nil
	}
	return seg
}

func (t *Task) shmat(id int32, addr uint64, flags uint32) int64 {
	if addr != 0 || flags != 0 {
		return enosys
	}
	seg := t.shmSegment(id)
	if seg == nil {
		return einval
	}
	if seg.uid != t.uid {
		return eacces
	}
	base, ok := t.Memory.AttachPage(seg.page[:])
	if !ok {
		return enomem
	}
	return int64(base)
}

func (t *Task) shmctl(id int32, cmd uint32) int64 {
	if cmd != 0 {
		return enosys
	} // IPC_RMID
	seg := t.shmSegment(id)
	if seg == nil {
		return einval
	}
	if seg.uid != t.uid {
		return eperm
	}
	seg.removed = true
	return 0
}
