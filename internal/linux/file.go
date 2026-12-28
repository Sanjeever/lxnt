package linux

import (
	"bytes"
	"fmt"
	"io"
	"strings"
)

// 绑定文件由宿主预先打开。多个来宾描述符各自维护偏移，不共享宿主游标。
type ReadOnlyFile interface {
	io.ReaderAt
	Size() (int64, error)
}

const MaxWritten = 16 << 20
const MaxWritableMiB = 224
const MaxShmSize = 128 << 20
const MaxFiles = 4096
const MaxLargeFiles = 28672
const DefaultVolumeEntries = 256
const MaxVolumeEntries = 5120

// 只有显式授权的大镜像才能导入超过默认上限的文件表。挂载和来宾创建不能跨越这个边界。
func FileLimit(files []File) int {
	if len(files) > MaxFiles {
		return MaxLargeFiles
	}
	return MaxFiles
}

const (
	nullDevice    = 0x103
	urandomDevice = 0x109
)

func MountNull(files []File) ([]File, error) {
	return mountDevice(files, "dev/null", nullDevice, 0666)
}

func MountURandom(files []File) ([]File, error) {
	return mountDevice(files, "dev/urandom", urandomDevice, 0444)
}

// 仅在镜像已有 /dev 目录且挂载点空缺时提供来宾设备，保留原有节点和链接。
func mountDevice(files []File, name string, rdev uint16, mode uint32) ([]File, error) {
	dev := findNode(files, "dev")
	if dev == 0 || !files[dev-1].Directory || findNode(files, name) != 0 {
		return files, nil
	}
	if len(files) >= FileLimit(files) {
		return nil, fmt.Errorf("no guest file slot for /%s", name)
	}
	return append(files, File{Name: name, Mode: mode, Owner: &Owner{}, rdev: rdev}), nil
}

func (t *Task) canCreate(name string) int64 {
	if dir := parent(name); dir != "" {
		if t.SyncVolume != nil && t.VolumeDir == "" {
			return enosys
		}
		if t.Files[findNode(t.Files, dir)-1].access(t.Identity())&2 == 0 {
			return eacces
		}
	} else if t.uid != t.rootOwner.UID {
		return eacces
	}
	return 0
}

func (t *Task) inVolume(name string) bool {
	if t.SyncVolume == nil || name == "" {
		return false
	}
	if t.VolumeDir == "" {
		return parent(name) == ""
	}
	return strings.HasPrefix(name, t.VolumeDir+"/")
}

func VolumeEntryLimit(n int) (int, error) {
	if n == 0 {
		return DefaultVolumeEntries, nil
	}
	if n < 0 || n > MaxVolumeEntries {
		return 0, fmt.Errorf("invalid volume entry budget: %d", n)
	}
	return n, nil
}

func (t *Task) SetVolumeEntries(n int) error {
	limit, err := VolumeEntryLimit(n)
	if err != nil {
		return err
	}
	t.volumeItems = limit
	return nil
}

func (t *Task) volumeFull(name string) bool {
	if !t.inVolume(name) {
		return false
	}
	count := 0
	for i := range t.Files {
		f := &t.Files[i]
		if f.Created && t.inVolume(f.Name) {
			count++
		}
	}
	return count >= t.volumeItems
}

func (t *Task) freeNode() uint16 {
	t.reapMappedFiles()
	for i, f := range t.Files {
		if f.Name == "" && t.fileRefs[i] == 0 && !t.mappedFiles[uint16(i+1)] {
			return uint16(i + 1)
		}
	}
	if len(t.Files) >= FileLimit(t.Files) {
		return 0
	}
	return uint16(len(t.Files) + 1)
}

func (t *Task) mkdir(addr uint64, mode uint32) int64 {
	return t.mkdirAt(atFDCWD, addr, mode)
}

func (t *Task) mkdirAt(dirfd int32, addr uint64, mode uint32) int64 {
	raw, errno := t.pathname(addr)
	if errno != 0 {
		return errno
	}
	path := bytes.TrimRight(raw, "/")
	if len(path) == 0 {
		return eexist
	}
	_, name, errno := t.resolveAt(dirfd, path, false)
	if errno == 0 {
		return eexist
	}
	if name == "" {
		return errno
	}
	if err := t.canCreate(name); err != 0 {
		return err
	}
	dir := parent(name)
	if t.SyncVolume != nil && t.VolumeDir == "" {
		return enosys
	}
	node := t.freeNode()
	if node == 0 || t.volumeFull(name) {
		return enospc
	}
	f := File{Name: name, Directory: true, Created: true, shm: t.inShm(name), Mode: mode & 0o1755, Owner: &Owner{UID: t.uid, GID: t.gid}}
	if parentNode := findNode(t.Files, dir); parentNode != 0 {
		d := t.Files[parentNode-1]
		if d.Mode&0o2000 != 0 && d.Owner != nil {
			f.Owner.GID = d.Owner.GID
			f.Mode |= 0o2000
		}
	}
	if int(node) > len(t.Files) {
		t.Files = append(t.Files, File{})
	}
	t.Files[node-1] = f
	t.FilesChanged = t.FilesChanged || t.inVolume(name)
	return 0
}

const atSymlinkNoFollow = 0x100
const atEmptyPath = 0x1000

func (t *Task) metadataAt(dirfd int32, path uint64, flags uint32) (uint16, int64) {
	if flags & ^uint32(atSymlinkNoFollow|atEmptyPath) != 0 {
		return 0, einval
	}
	name, errno := t.pathname(path)
	if errno == enoent && flags&atEmptyPath != 0 {
		if dirfd == atFDCWD {
			return t.CWD.node, 0
		}
		return t.metadataFD(dirfd)
	}
	if errno != 0 {
		return 0, errno
	}
	node, _, errno := t.resolveAt(dirfd, name, flags&atSymlinkNoFollow == 0)
	return node, errno
}

func (t *Task) metadataFD(fd int32) (uint16, int64) {
	switch t.descriptor(uint32(fd)) {
	case fileFD, rootFD:
		return t.fds[fd].node, 0
	case closedFD:
		return 0, ebadf
	default:
		return 0, enosys
	}
}

func (t *Task) chmod(addr uint64, mode uint32) int64 {
	node, _, errno := t.lookup(addr)
	if errno != 0 {
		return errno
	}
	return t.chmodNode(node, mode)
}

func (t *Task) mutableMetadata(node uint16) bool {
	return node != 0 && (t.Files[node-1].volumeRoot || t.Files[node-1].Created)
}

func (t *Task) metadataChanged(node uint16) {
	f := &t.Files[node-1]
	if f.volumeRoot {
		// 首次成功修改后才保存卷根，未修改时继续继承镜像元数据。
		f.Created = true
		t.FilesChanged = true
	} else if t.inVolume(f.Name) {
		t.FilesChanged = true
	}
}

func (t *Task) chmodNode(node uint16, mode uint32) int64 {
	if !t.mutableMetadata(node) || mode&04000 != 0 {
		return enosys
	}
	f := &t.Files[node-1]
	// 普通文件的权限范围与卷归档一致。执行授权仍取决于导入时的元数据。
	if !f.Directory && f.socket == nil && mode&03022 != 0 {
		return enosys
	}
	if t.uid != 0 {
		if t.uid != f.Owner.UID {
			return eperm
		}
		if !t.Identity().inGroup(f.Owner.GID) {
			mode &^= 02000
		}
	}
	f.Mode = mode & 03777
	t.metadataChanged(node)
	return 0
}

func (t *Task) chown(addr uint64, uid, gid uint32) int64 {
	node, _, errno := t.lookup(addr)
	if errno != 0 {
		return errno
	}
	return t.chownNode(node, uid, gid)
}

func (t *Task) chownNode(node uint16, uid, gid uint32) int64 {
	if !t.mutableMetadata(node) {
		return enosys
	}
	f := &t.Files[node-1]
	owner := *f.Owner
	if uid != ^uint32(0) {
		owner.UID = uid
	}
	if gid != ^uint32(0) {
		owner.GID = gid
	}
	if t.uid != 0 && (f.Owner.UID != t.uid || owner.UID != t.uid || owner.GID != f.Owner.GID && !t.Identity().inGroup(owner.GID)) {
		return eperm
	}
	f.Owner = &owner
	t.metadataChanged(node)
	return 0
}

func (t *Task) LoadFiles(files []File) {
	t.Files = files
	t.FilesChanged = false
	t.written = 0
	for i, f := range files {
		if f.shm {
			// 重启时丢弃临时挂载内的节点，保持其他目录和工作目录的编号。
			files[i] = File{}
			continue
		}
		if f.Created {
			files[i].contentID = nil
			if f.socket != nil {
				// 重启保留路径，不能沿用上一次执行的监听器。
				files[i].socket = new(unixSocket)
			}
			if f.Owner == nil {
				owner := Owner{UID: t.uid, GID: t.gid}
				files[i].Owner = &owner
			}
			t.written += len(f.Data)
		}
	}
}

// MountSharedMemory 在来宾文件表挂载空目录，按写入量分配内存。不能遮盖已有文件。
func (t *Task) MountSharedMemory(size int) error {
	if size <= 0 || size > MaxShmSize || size%4096 != 0 {
		return fmt.Errorf("invalid shared memory size %d", size)
	}
	if dev := findNode(t.Files, "dev"); dev == 0 || !t.Files[dev-1].Directory {
		return fmt.Errorf("expected a guest /dev directory")
	}
	for _, f := range t.Files {
		if strings.HasPrefix(f.Name, "dev/shm/") {
			return fmt.Errorf("nonempty guest /dev/shm")
		}
	}
	node := findNode(t.Files, "dev/shm")
	if node != 0 && !t.Files[node-1].Directory {
		return fmt.Errorf("invalid guest /dev/shm")
	}
	if node == 0 {
		node = t.freeNode()
		if node == 0 {
			return fmt.Errorf("no guest file slot for /dev/shm")
		}
		if int(node) > len(t.Files) {
			t.Files = append(t.Files, File{})
		}
	}
	t.Files[node-1] = File{Name: "dev/shm", Directory: true, Owner: &Owner{}, Mode: 01777}
	t.shmSize = size
	return nil
}

func (t *Task) inShm(name string) bool {
	return t.shmSize != 0 && strings.HasPrefix(name, "dev/shm/")
}

// WritableBytes 让卷恢复和运行时写入使用同一上限。零沿用默认预算。
func WritableBytes(mib int) (int, error) {
	if mib == 0 {
		return MaxWritten, nil
	}
	if mib < 0 || mib > MaxWritableMiB {
		return 0, fmt.Errorf("invalid writable file budget: %d MiB", mib)
	}
	return mib << 20, nil
}

func (t *Task) SetWritableMiB(mib int) error {
	limit, err := WritableBytes(mib)
	if err != nil {
		return err
	}
	if t.written > limit {
		return fmt.Errorf("guest files exceed writable budget of %d bytes", limit)
	}
	t.writeLimit = limit
	return nil
}

func (t *Task) quota(f *File) (int, *int) {
	if f.shm {
		return t.shmSize, &t.shmWritten
	}
	return t.writeLimit, &t.written
}

func (f *File) charge() int {
	if f.shm {
		return (len(f.Data) + 4095) &^ 4095
	}
	return len(f.Data)
}

// Docker 和 --image-user 保留镜像挂载点的目录元数据，默认私有卷由启动用户独占。
func (t *Task) MountVolume(target string, save func([]File) error, imageMetadata bool) error {
	if target != "" && save != nil {
		node := findNode(t.Files, target)
		if node == 0 || !t.Files[node-1].Directory {
			return fmt.Errorf("missing guest volume directory %q", target)
		}
		if !imageMetadata {
			t.Files[node-1] = File{Name: target, Directory: true, Mode: 0700, Owner: &Owner{UID: t.uid, GID: t.gid}}
		} else if t.Files[node-1].Owner != nil {
			t.Files[node-1].volumeRoot = true
		}
	}
	t.VolumeDir, t.SyncVolume = target, save
	return nil
}

func (t *Task) unlink(addr uint64) int64 {
	return t.unlinkAt(atFDCWD, addr, 0)
}

func (t *Task) unlinkAt(dirfd int32, addr uint64, flags uint32) int64 {
	const atRemoveDir = 0x200
	if flags == atRemoveDir {
		return enosys
	}
	if flags != 0 {
		return einval
	}
	path, errno := t.pathname(addr)
	if errno != 0 {
		return errno
	}
	node, _, errno := t.resolveAt(dirfd, path, false)
	if errno != 0 {
		return errno
	}
	if node == 0 || t.Files[node-1].Directory {
		return eisdir
	}
	f := &t.Files[node-1]
	if !f.Created {
		return eacces
	}
	if errno := t.canCreate(f.Name); errno != 0 {
		return errno
	}
	if dir := findNode(t.Files, parent(f.Name)); dir != 0 {
		d := &t.Files[dir-1]
		if d.Mode&01000 != 0 && t.uid != 0 && t.uid != f.Owner.UID && d.Owner != nil && t.uid != d.Owner.UID {
			return eperm
		}
	}
	f.Name = ""
	t.releaseUnlinked(node)
	t.FilesChanged = true
	return 0
}

func (t *Task) rename(from, to uint64) int64 {
	const ebusy = -16
	src, _, errno := t.lookupPath(from, false)
	if errno != 0 {
		return errno
	}
	dst, name, errno := t.lookupPath(to, false)
	if errno != 0 && name == "" {
		return errno
	}
	if src == 0 || dst == 0 && name == "" {
		return ebusy
	}
	if !t.Files[src-1].Created || t.Files[src-1].Directory || dst != 0 && (!t.Files[dst-1].Created || t.Files[dst-1].Directory) {
		return eacces
	}
	if dst != 0 {
		name = t.Files[dst-1].Name
	}
	if t.Files[src-1].shm != t.inShm(name) || t.inVolume(t.Files[src-1].Name) != t.inVolume(name) {
		const exdev = -18
		return exdev
	}
	if src == dst {
		return 0
	}
	// 移走源目录项和替换已有目标都要求父目录可写，能搜索路径并不够。
	if errno := t.canCreate(t.Files[src-1].Name); errno != 0 {
		return errno
	}
	if errno := t.canCreate(name); errno != 0 {
		return errno
	}
	if dst != 0 {
		t.Files[dst-1].Name = ""
		t.releaseUnlinked(dst)
	}
	t.Files[src-1].Name = name
	t.FilesChanged = true
	return 0
}

// 替换后旧节点仍可通过已打开的描述符访问，最后一次关闭时才归还配额。
func (t *Task) releaseUnlinked(node uint16) {
	f := &t.Files[node-1]
	if f.Name == "" && t.fileRefs[node-1] == 0 && !t.fileMapped(node) {
		_, used := t.quota(f)
		*used -= f.charge()
		*f = File{}
	}
}

func (t *Task) syncFile(fd uint32) int64 {
	switch t.descriptor(fd) {
	case closedFD:
		return ebadf
	case fileFD:
		f := &t.Files[t.fds[fd].node-1]
		if !f.Created {
			return enosys
		}
		if !t.inVolume(f.Name) {
			// 私有共享内存和挂载卷之外的临时文件直接写入内存，无需提交卷归档。
			if f.shm || t.SyncVolume != nil && t.VolumeDir != "" && f.Name != "" {
				return 0
			}
			return enosys
		}
	case rootFD:
		node := t.fds[fd].node
		if node == 0 && t.VolumeDir != "" || node != 0 && t.Files[node-1].Name != t.VolumeDir && !t.inVolume(t.Files[node-1].Name) {
			return enosys
		}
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
	if f.Owner != nil {
		return f.Mode
	}
	if f.Executable {
		return 0o555
	}
	if !f.Created {
		return 0o444
	}
	return f.Mode
}

// 只根据来宾身份选取权限位，镜像和挂载的只读限制单独检查。
func (f *File) access(user Owner) uint32 {
	mode := f.permissions()
	// 来宾 root 可初始化显式挂载的卷根，即使 tar 已将该目录移交给服务账户。
	if user.UID == 0 && f.volumeRoot {
		return 7
	}
	// 列出和搜索目录不改变写权限，也不改变目录内文件的权限。
	if user.UID == 0 && f.Directory && (f.Created || f.RootSearch) {
		mode |= 0555
	}
	if f.Owner == nil || f.Owner.UID == user.UID {
		return mode >> 6 & 7
	}
	if user.inGroup(f.Owner.GID) {
		return mode >> 3 & 7
	}
	return mode & 7
}

func (f *File) canExecute(user Owner) bool {
	return f.Executable && f.access(user)&1 != 0
}

// 镜像中的 set-ID 文件即使禁止执行，也不能用挂载替换。
func (f *File) CanMountOver() bool {
	return !f.Directory && f.rdev == 0 && f.Link == "" && f.HardLink == nil && !f.Executable && f.Text == nil && f.Mode&0o6000 == 0 && f.Source == nil && !f.Created
}

const espipe = -29

func (t *Task) seek(fd uint32, offset int64, whence uint32) int64 {
	switch t.descriptor(fd) {
	case closedFD:
		return ebadf
	case fileFD:
	case rootFD:
		return enosys
	default:
		return espipe
	}
	entry := t.fds[fd]
	f := &t.Files[entry.node-1]
	if f.rdev != 0 {
		return 0
	}
	var base int64
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		base = int64(entry.cursor)
	case io.SeekEnd:
		base = int64(len(f.Data))
		if f.Source != nil {
			size, err := f.Source.Size()
			if err != nil {
				const eio = -5
				return eio
			}
			base = size
		}
	case 3, 4:
		return enosys // SEEK_DATA、SEEK_HOLE
	default:
		return einval
	}
	// 非负基址加有符号偏移，正向溢出也落在负数区间。
	pos := base + offset
	if pos < 0 {
		return einval
	}
	entry.cursor = uint64(pos)
	return pos
}

func (t *Task) positionedFile(fd uint32, offset uint64) (*openFile, int64) {
	kind := t.descriptor(fd)
	if kind == closedFD {
		return nil, ebadf
	}
	if int64(offset) < 0 {
		return nil, einval
	}
	switch kind {
	case fileFD, rootFD:
		return t.fds[fd].openFile, 0
	case pipeReadFD, pipeWriteFD, socketFD, stdinFD, stdoutFD, stderrFD:
		return nil, espipe
	default:
		return nil, enosys
	}
}

func (t *Task) ftruncate(fd uint32, length int64) int64 {
	if length < 0 {
		return einval
	}
	switch t.descriptor(fd) {
	case closedFD:
		return ebadf
	case fileFD:
	default:
		return einval
	}
	entry := t.fds[fd]
	if entry.flags&3 == 0 || !t.Files[entry.node-1].Created {
		return einval
	}
	return t.resizeFile(entry.node, length)
}

func (t *Task) fallocate(fd, mode uint32, offset, length int64) int64 {
	if t.descriptor(fd) == closedFD {
		return ebadf
	}
	if offset < 0 || length <= 0 {
		return einval
	}
	if mode != 0 {
		return -95 // EOPNOTSUPP
	}
	entry := t.fds[fd]
	if entry.kind != fileFD {
		return enosys
	}
	if entry.flags&3 == 0 {
		return ebadf
	}
	f := &t.Files[entry.node-1]
	if !f.Created || f.Directory {
		return enosys
	}
	end := offset + length
	if end < 0 {
		return -27 // EFBIG
	}
	return t.resizeFile(entry.node, max(end, int64(len(f.Data))))
}

func (t *Task) resizeFile(node uint16, end int64) int64 {
	f := &t.Files[node-1]
	if end == int64(len(f.Data)) {
		return 0
	}
	// 来宾文件没有稀疏区间，已有数据都已计入配额。
	if f.shm {
		t.reapMappedFiles()
	}
	limit, used := t.quota(f)
	before := f.charge()
	if end > int64(before+limit-*used) {
		return enospc
	}
	if t.fileMapped(node) {
		return enosys
	}
	if growth := int(end) - len(f.Data); growth > 0 {
		f.Data = append(f.Data, make([]byte, growth)...)
	} else {
		// 释放截掉的存储，避免共享映射读到新文件末尾之后的旧字节。
		f.Data = append([]byte(nil), f.Data[:end]...)
	}
	*used += f.charge() - before
	f.contentID = nil
	t.FilesChanged = t.FilesChanged || f.Name != ""
	return 0
}

func (t *Task) pwrite(fd uint32, addr, count, offset uint64) int64 {
	entry, errno := t.positionedFile(fd, offset)
	if errno != 0 {
		return errno
	}
	return t.positionedWrite(entry, offset, []buffer{{addr, count}})
}

func (t *Task) pwritev(fd uint32, addr, count, offset uint64) int64 {
	entry, errno := t.positionedFile(fd, offset)
	if errno != 0 {
		return errno
	}
	vectors, errno := t.iovecs(addr, count)
	if errno != 0 {
		return errno
	}
	return t.positionedWrite(entry, offset, vectors)
}

func (t *Task) positionedWrite(entry *openFile, offset uint64, vectors []buffer) int64 {
	if entry.flags&3 == 0 {
		return ebadf
	}
	for len(vectors) > 0 && vectors[0].size == 0 {
		vectors = vectors[1:]
	}
	if len(vectors) == 0 {
		return 0
	}
	if t.Files[entry.node-1].rdev != 0 {
		return enosys
	}
	// Linux 的 O_APPEND 仍强制追加。局部游标保留所有重复描述符的当前位置。
	limit, _ := t.quota(&t.Files[entry.node-1])
	if offset >= uint64(limit) && entry.flags&appendFlag == 0 {
		return enospc
	}
	local := openFile{node: entry.node, flags: entry.flags, cursor: offset}
	return t.writeFile(&local, vectors)
}

func (t *Task) pread(fd uint32, addr, count, offset uint64) (int64, error) {
	entry, errno := t.positionedFile(fd, offset)
	if errno != 0 {
		return errno, nil
	}
	if entry.kind == rootFD {
		return eisdir, nil
	}
	if entry.flags&3 == 1 {
		return ebadf, nil
	}
	f := &t.Files[entry.node-1]
	if f.rdev == urandomDevice {
		return t.randomBytes(addr, count)
	}
	data, err := f.readAt(offset, count, t.buf[:])
	if err != nil || len(data) == 0 {
		return 0, err
	}
	n := t.Memory.WritablePrefix(addr, len(data))
	if n == 0 {
		return efault, nil
	}
	if err := t.Memory.Write(addr, data[:n]); err != nil {
		return 0, err
	}
	return int64(n), nil
}

func (f *File) readAt(cursor, count uint64, buf []byte) ([]byte, error) {
	if f.Source == nil {
		b := f.Data[min(cursor, uint64(len(f.Data))):]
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
	if f.shm {
		t.reapMappedFiles()
	}
	limit, used := t.quota(f)
	at := int(entry.cursor)
	if entry.flags&appendFlag != 0 {
		at = len(f.Data)
	}
	var done int64
	for _, v := range vectors {
		for v.size != 0 {
			space := f.charge() + limit - *used - at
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
				if t.fileMapped(entry.node) {
					if done != 0 {
						return done
					}
					return enosys
				}
				before := f.charge()
				f.Data = append(f.Data, make([]byte, growth)...)
				*used += f.charge() - before
				f.contentID = nil
			}
			f.invalidateWrite(at, n)
			copy(f.Data[at:], t.buf[:n])
			t.FilesChanged = t.FilesChanged || f.Name != ""
			at += n
			entry.cursor = uint64(at)
			done += int64(n)
			v.addr += uint64(n)
			v.size -= uint64(n)
		}
	}
	return done
}
