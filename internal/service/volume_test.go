package service

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Sanjeever/lxnt/internal/cpu"
	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/loader"
)

func TestVolumeEntryLimit(t *testing.T) {
	for _, limit := range []int{257, 1024} {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			checkVolumeEntryLimit(t, limit)
		})
	}
}

func checkVolumeEntryLimit(t *testing.T, limit int) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "volume")
	v, _, err := openVolume(dir, nil, "", 0, limit)
	if err != nil {
		t.Fatal(err)
	}
	files := make([]linux.File, limit+1)
	for i := range files {
		files[i] = linux.File{Name: fmt.Sprintf("entry-%d", i), Created: true, Mode: 0600}
	}
	if err := v.Save(files[:limit]); err != nil {
		t.Fatal(err)
	}
	if err := v.Save(files); err == nil {
		t.Fatal("saved too many entries")
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := OpenVolume(dir, nil, ""); err == nil {
		t.Fatal("restored too many entries")
	}
	again, restored, err := openVolume(dir, nil, "", 0, limit)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if len(restored) != limit {
		t.Fatalf("last valid volume has %d files", len(restored))
	}
}

func TestVolumeBudget(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "volume")
	v, _, err := openVolume(dir, nil, "", 17, 0)
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, linux.MaxWritten+1)
	data[len(data)-1] = 123
	if err := v.Save([]linux.File{{Name: "data", Created: true, Data: data, Mode: 0600}}); err != nil {
		t.Fatal(err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := OpenVolume(dir, nil, ""); err == nil {
		t.Fatal("reopened volume beyond default budget")
	}
	again, files, err := openVolume(dir, nil, "", 17, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if len(files) != 1 || !bytes.Equal(files[0].Data, data) {
		t.Fatal("did not restore extended volume")
	}
	if err := again.Save([]linux.File{{Name: "data", Created: true, Data: make([]byte, 17<<20+1)}}); err == nil {
		t.Fatal("wrote volume beyond data limit")
	}
}

func TestVolumeLargeFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "volume")
	v, _, err := openVolume(dir, nil, "", 32, 0)
	if err != nil {
		t.Fatal(err)
	}
	files := []linux.File{
		{Name: "first", Created: true, Mode: 0600, Data: make([]byte, 1<<20)},
		{Name: "second", Created: true, Mode: 0640, Data: make([]byte, 3<<20)},
		{Name: "small", Created: true, Mode: 0644, Data: []byte("data")},
	}
	files[0].Data[4096] = 42
	files[1].Data[len(files[1].Data)-1] = 99
	if err := v.Save(files); err != nil {
		t.Fatal(err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "files.zip"))
	if err != nil || info.Size() >= 1<<20 {
		t.Fatalf("zero-filled pages were stored in full: %v %v", info, err)
	}
	if _, _, err := openVolume(dir, nil, "", 4, 0); err == nil {
		t.Fatal("compressed files bypassed the expanded byte budget")
	}
	again, restored, err := openVolume(dir, nil, "", 32, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if len(restored) != len(files) {
		t.Fatalf("restored %d entries", len(restored))
	}
	for i, f := range files {
		if restored[i].Name != f.Name || restored[i].Mode != f.Mode || !bytes.Equal(f.Data, restored[i].Data) {
			t.Fatalf("mismatched file %q", f.Name)
		}
	}
}

func TestGuestVolumeReuse(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "volume")
	v, _, err := openVolume(dir, nil, "", 32, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	files := []linux.File{
		{Name: "log", Created: true, Mode: 0600, Data: make([]byte, 1<<20)},
		{Name: "data", Created: true, Mode: 0640, Data: make([]byte, 2<<20)},
	}
	save := func() {
		t.Helper()
		if err := v.saveGuest(files); err != nil {
			t.Fatal(err)
		}
		restored, err := v.load(nil)
		if err != nil || len(restored) != len(files) {
			t.Fatalf("restore: %d %v", len(restored), err)
		}
		for i, f := range files {
			got := restored[i]
			if got.Name != f.Name || got.Mode != f.Mode || !bytes.Equal(got.Data, f.Data) ||
				f.Owner != nil && (got.Owner == nil || *got.Owner != *f.Owner) ||
				f.Times != nil && (got.Times == nil || *got.Times != *f.Times) {
				t.Fatalf("mismatched entry %q", f.Name)
			}
		}
	}
	save()
	first := v.compressed["data"]
	if first == nil || len(first.data) == 0 {
		t.Fatal("missing compressed data")
	}
	// 同名替换一个文件，另一个条目仍应复用。失败后保留旧归档和旧索引。
	files[0] = linux.File{Name: "log", Created: true, Mode: 0600, Data: make([]byte, 1<<20)}
	files[0].Data[123] = 42
	if err := v.saveGuest(append(files, linux.File{Name: "extra", Created: true})); err == nil {
		t.Fatal("cached entries bypassed the entry limit")
	}
	restored, err := v.load(nil)
	if err != nil || restored[0].Data[123] != 0 || v.compressed["log"].id == files[0].ContentID() {
		t.Fatalf("lost previous commit after failure: %v", err)
	}
	save()
	if v.compressed["data"] != first {
		t.Fatal("recompressed unchanged file")
	}
	files[1].Mode = 0600
	save()
	files[1].Owner = &linux.Owner{UID: 33, GID: 22}
	files[1].Times = &linux.FileTimes{Modify: time.Unix(1700000000, 123).UTC()}
	save()
	files[1].Name = "renamed"
	save()
	// 外部直接修改相同长度的数据，公共 Save 必须完整重写。
	files[1].Data[128] = 77
	if err := v.Save(files); err != nil {
		t.Fatal(err)
	}
	restored, err = v.load(nil)
	if err != nil || restored[1].Data[128] != 77 || len(v.compressed) != 0 {
		t.Fatalf("stale content after direct save: %v", err)
	}
}

func TestGuestVolumeCompressionBoundary(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "volume")
	v, _, err := openVolume(dir, nil, "", 32, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	files := []linux.File{
		{Name: "short", Created: true, Mode: 0600, Data: make([]byte, (8<<10)-1)},
		{Name: "small", Created: true, Mode: 0600, Data: make([]byte, 8<<10)},
		{Name: "subblock", Created: true, Mode: 0600, Data: make([]byte, linux.ContentPartSize-1)},
		{Name: "block", Created: true, Mode: 0600, Data: make([]byte, linux.ContentPartSize)},
		{Name: "partial", Created: true, Mode: 0600, Data: make([]byte, linux.ContentPartSize+1)},
	}
	write := guestWriter(t, files, "partial")
	writeSmall := guestWriter(t, files, "small")
	if err := v.saveGuest(files); err != nil {
		t.Fatal(err)
	}
	write(linux.ContentPartSize, []byte{42})
	writeSmall((8<<10)-1, []byte{17})
	if err := v.saveGuest(files); err != nil {
		t.Fatal(err)
	}
	r, err := zip.OpenReader(filepath.Join(dir, "files.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if len(r.File) != len(files) || r.File[0].Method != zip.Store {
		t.Fatal("expected an uncompressed file below 8 KiB")
	}
	for _, entry := range r.File[1:] {
		if entry.Method != zip.Deflate {
			t.Fatalf("expected compression for %s", entry.Name)
		}
	}
	got, err := v.load(nil)
	if err != nil || len(got) != len(files) {
		t.Fatalf("restore after overwrite: %v", err)
	}
	for i, f := range files {
		if got[i].Name != f.Name || !bytes.Equal(got[i].Data, f.Data) {
			t.Fatalf("lost data for %s after overwrite", f.Name)
		}
	}
}

func TestGuestVolumeOverwrites(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "volume")
	v, _, err := openVolume(dir, nil, "", 32, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	data := make([]byte, (3<<20)+31)
	rng := rand.NewChaCha8([32]byte{})
	rng.Read(data[:384<<10])
	files := []linux.File{{Name: "db", Data: data, Created: true, Mode: 0600}}
	write := guestWriter(t, files, "db")
	save := func() {
		t.Helper()
		if err := v.saveGuest(files); err != nil {
			t.Fatal(err)
		}
		got, err := v.load(nil)
		if err != nil || len(got) != 1 || !bytes.Equal(got[0].Data, data) {
			t.Fatalf("volume data after partial overwrite: %v", err)
		}
	}
	save()
	first := v.compressed["db"]
	write(linux.ContentPartSize-1, []byte("xy"))
	write(len(data)-1, []byte{1})
	if err := v.saveGuest(append(files, linux.File{Name: "extra", Created: true})); err == nil || v.compressed["db"] != first {
		t.Fatal("failed save replaced the old entry")
	}
	write(2*linux.ContentPartSize, []byte{42})
	save()
	second := v.compressed["db"]
	if second == first || second.parts[0].id == first.parts[0].id || second.parts[3].id != first.parts[3].id {
		t.Fatal("lost partial change tracking on retry")
	}
	page := make([]byte, 16<<10)
	rng.Read(page)
	write(17*linux.ContentPartSize+512, page)
	save()
	// 复用含新旧分片的完整条目，再次检查解压和 CRC。
	save()
}

func TestGuestVolumeCacheLimit(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "volume")
	v, _, err := openVolume(dir, nil, "", 32, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	files := []linux.File{
		{Name: "large", Created: true, Mode: 0600, Data: make([]byte, maxCompressedBytes+1)},
		{Name: "small", Created: true, Mode: 0600, Data: make([]byte, 1<<20)},
	}
	if err := v.saveGuest(files[1:]); err != nil {
		t.Fatal(err)
	}
	rand.NewChaCha8([32]byte{}).Read(files[0].Data)
	if err := v.saveGuest(files); err != nil {
		t.Fatal(err)
	}
	var retained int
	for _, e := range v.compressed {
		retained += cap(e.data)
	}
	if retained > maxCompressedBytes {
		t.Fatalf("retained %d bytes", retained)
	}
	restored, err := v.load(nil)
	if err != nil || len(restored) != 2 || !bytes.Equal(restored[0].Data, files[0].Data) || !bytes.Equal(restored[1].Data, files[1].Data) {
		t.Fatalf("lost data on cache overflow: %v", err)
	}
}

func guestWriter(t testing.TB, files []linux.File, name string) func(int, []byte) {
	t.Helper()
	mem := new(loader.Memory)
	addr, ok := mem.MapAnonymous(0, 64<<10, true, true, false)
	if !ok || mem.Write(addr, []byte(name+"\x00")) != nil {
		t.Fatal("map guest write buffer")
	}
	task := linux.NewTask(mem, io.Discard, io.Discard)
	task.LoadFiles(files)
	if err := task.SetWritableMiB(192); err != nil {
		t.Fatal(err)
	}
	r := cpu.Registers{cpu.RAX: 2, cpu.RDI: addr, cpu.RSI: 2}
	if _, _, err := task.Handle(&r); err != nil || r[cpu.RAX] != 3 {
		t.Fatalf("open %q: %d %v", name, int64(r[cpu.RAX]), err)
	}
	return func(offset int, data []byte) {
		t.Helper()
		if err := mem.Write(addr, data); err != nil {
			t.Fatal(err)
		}
		r := cpu.Registers{cpu.RAX: 18, cpu.RDI: 3, cpu.RSI: addr, cpu.RDX: uint64(len(data)), cpu.R10: uint64(offset)}
		if _, _, err := task.Handle(&r); err != nil || int64(r[cpu.RAX]) != int64(len(data)) {
			t.Fatalf("pwrite: %d %v", int64(r[cpu.RAX]), err)
		}
	}
}

// 模拟预分配的数据库文件。每次同步均需原子替换整个归档。
func BenchmarkVolumeSync(b *testing.B) {
	dir := filepath.Join(b.TempDir(), "volume")
	v, _, err := openVolume(dir, nil, "", 192, 0)
	if err != nil {
		b.Fatal(err)
	}
	defer v.Close()
	rng := rand.NewChaCha8([32]byte{})
	var files []linux.File
	for i, size := range []int{64, 64, 32, 12, 1} {
		data := make([]byte, size<<20)
		rng.Read(data[:384<<10])
		files = append(files, linux.File{Name: fmt.Sprint(i), Data: data, Created: true, Mode: 0600})
	}
	for _, tc := range []struct {
		name string
		save func([]linux.File) error
	}{{"direct", v.Save}, {"guest", v.saveGuest}} {
		b.Run(tc.name, func(b *testing.B) {
			if err := tc.save(files); err != nil {
				b.Fatal(err)
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				log := files[4].Data
				log[0]++
				files[4] = linux.File{Name: "4", Data: log, Created: true, Mode: 0600}
				if err := tc.save(files); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	b.Run("overwrite", func(b *testing.B) {
		write := guestWriter(b, files, "3")
		if err := v.saveGuest(files); err != nil {
			b.Fatal(err)
		}
		page := make([]byte, 16<<10)
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			rng.Read(page)
			write(i*len(page)%(6<<20), page)
			write((6<<20)+i*512%(6<<20), page[:512])
			if err := v.saveGuest(files); err != nil {
				b.Fatal(err)
			}
		}
		b.StopTimer()
		info, err := os.Stat(filepath.Join(dir, "files.zip"))
		if err != nil {
			b.Fatal(err)
		}
		b.ReportMetric(float64(info.Size()), "zip-B")
	})
}

func TestVolume(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "volume")
	root := []linux.File{{Name: "app", Executable: true}}
	v, files, err := OpenVolume(dir, root, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { v.Close() })
	if _, _, err := OpenVolume(dir, root, ""); err == nil {
		t.Fatal("second writer acquired volume")
	}
	if _, _, err := OpenVolume(parent, root, ""); err == nil {
		t.Fatal("adopted unrelated directory")
	}
	data := []byte{0, 1, 0xff}
	files = append(files, linux.File{Name: "result", Data: data, Created: true, Mode: 0600})
	// 被替换但仍打开的节点没有目录项，不能随卷恢复。
	files = append(files, linux.File{Created: true, Data: []byte("old")})
	if err := v.Save(files); err != nil {
		t.Fatal(err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := OpenVolume(dir, []linux.File{{Name: "result"}}, ""); err == nil {
		t.Fatal("volume masked image file")
	}
	again, got, err := OpenVolume(dir, root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if len(got) != 2 || !got[0].Executable || !got[1].Created || got[1].Mode != 0600 || !bytes.Equal(got[1].Data, data) {
		t.Fatalf("restored files: %+v", got)
	}
}

func TestVolumeDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "volume")
	root := make([]linux.File, 300)
	root[0] = linux.File{Name: "work", Directory: true}
	v, files, err := OpenVolume(dir, root, "work")
	if err != nil {
		t.Fatal(err)
	}
	owner := linux.Owner{UID: 812, GID: 34}
	files = append(files, linux.File{Name: "work/item", Created: true, Data: []byte("saved"), Mode: 0600, Owner: &owner},
		linux.File{Name: "item", Created: true}, linux.File{Name: "work2/other", Created: true})
	if err := v.Save(files); err != nil {
		t.Fatal(err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	again, got, err := OpenVolume(dir, root, "work")
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if len(got) != len(root)+1 || got[len(root)].Name != "work/item" || string(got[len(root)].Data) != "saved" {
		t.Fatal("volume did not restore exactly its own files")
	}
	if f := got[len(root)]; f.Owner == nil || *f.Owner != owner || f.Mode != 0600 {
		t.Fatalf("volume lost guest ownership or permissions: %+v", f)
	}
}

func TestVolumeRootMetadata(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "volume")
	image := []linux.File{
		{Name: "tool", Executable: true},
		{Name: "store", Directory: true, Mode: 0755, Owner: &linux.Owner{}},
		{Name: "store/content", Directory: true, Mode: 0700, Owner: &linux.Owner{}},
	}
	open := func() (*Volume, []linux.File) {
		t.Helper()
		v, files, err := openVolume(dir, image, "store", 0, 1)
		if err != nil {
			t.Fatal(err)
		}
		return v, files
	}
	v, _ := open()
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	v, files := open()
	if files[1].Created || files[1].Mode != 0755 {
		t.Fatal("legacy archive replaced the image root")
	}
	owner := linux.Owner{UID: 33, GID: 34}
	times := linux.FileTimes{
		Access: time.Unix(-10, 123456789).UTC(),
		Modify: time.Unix(1700000000, 999999999).UTC(),
		Change: time.Now().UTC(),
	}
	files[1] = linux.File{Name: "store", Directory: true, Created: true, Mode: 03750, Owner: &owner, Times: &times}
	if err := v.Save(files); err != nil {
		t.Fatal(err)
	}
	files[1].Mode = 04755
	if err := v.Save(files); err == nil {
		t.Fatal("saved setuid volume root")
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		v, files := open()
		f := files[1]
		if len(files) != 3 || !files[0].Executable || files[2].Name != "store/content" ||
			!f.Directory || !f.Created || f.Name != "store" || f.Mode != 03750 ||
			f.Owner == nil || *f.Owner != owner || f.Times == nil || *f.Times != times {
			t.Fatalf("lost volume root after replacement: %+v", files)
		}
		if image[1].Created || image[1].Mode != 0755 || image[1].Owner.UID != 0 || image[1].Times != nil {
			t.Fatal("modified the original image")
		}
		if i == 0 {
			// 不使用镜像身份的挂载会以私有目录遮住卷根，写子项时须保留原卷根。
			files[1] = linux.File{Name: "store", Directory: true, Mode: 0700, Owner: &linux.Owner{UID: 1000, GID: 1000}}
			files[2].Mode = 0755
			if err := v.Save(files); err != nil {
				t.Fatal(err)
			}
		} else if files[2].Mode != 0755 {
			t.Fatal("lost subdirectory update")
		}
		if err := v.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRejectInvalidVolumeRoot(t *testing.T) {
	const valid = `{"uid":0,"gid":33,"mode":493}`
	for _, tc := range []struct{ target, meta string }{
		{"", valid},
		{"missing", valid},
		{"regular", valid},
		{"store", `{"uid":0,"gid":33}`},
		{"store", `{"mode":493,"gid":33}`},
		{"store", `{"uid":0,"gid":33,"mode":2048}`},
		{"store", `{"uid":0,"gid":33,"mode":493,"times":{"modify":"invalid"}}`},
	} {
		dir := t.TempDir()
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		if err := w.SetComment(volumeRootFormat + tc.meta); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "files.zip"), buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		v := Volume{dir: dir, target: tc.target, limit: linux.MaxWritten, entries: 1}
		if _, err := v.load([]linux.File{{Name: "store", Directory: true}, {Name: "regular"}}); err == nil {
			t.Fatalf("accepted invalid root %q with %s", tc.target, tc.meta)
		}
	}
}

func TestVolumeInitialDirectories(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "volume")
	owner := linux.Owner{UID: 33, GID: 33}
	root := []linux.File{
		{Name: "store", Directory: true, Mode: 0755},
		{Name: "store/content", Directory: true, Owner: &owner, Mode: 01777},
		{Name: "store/content/cache", Directory: true, Owner: &owner, Mode: 02750},
		{Name: "tool", Executable: true},
	}
	if v, _, err := openVolume(dir, root, "store", 0, 1); err == nil {
		v.Close()
		t.Fatal("seeded more directories than the volume allows")
	}
	v, files, err := openVolume(dir, root, "store", 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	if !files[1].Created || !files[2].Created || root[1].Created || root[2].Created {
		t.Fatal("initial directories must belong to the volume without changing the image")
	}

	// 首次启动没有写文件。替换镜像新增的目录不能进入已经初始化的卷。
	next := append(root[:3:3], linux.File{Name: "store/new", Directory: true, Mode: 0755, Owner: &owner}, root[3])
	next[1].Mode = 0700
	again, restored, err := openVolume(dir, next, "store", 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if len(restored) != len(next) || restored[4].Name != "tool" || restored[3].Name != "" ||
		next[1].Mode != 0700 || next[3].Name != "store/new" {
		t.Fatalf("unexpected overlay: %+v", restored)
	}
	for _, i := range []int{1, 2} {
		f := restored[i]
		if f.Name != root[i].Name || !f.Directory || !f.Created || f.Mode != root[i].Mode || f.Owner == nil || *f.Owner != owner {
			t.Fatalf("lost initial directory: %+v", f)
		}
	}
}

func TestVolumeFileTimes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "volume")
	root := []linux.File{{Name: "store", Directory: true}}
	v, files, err := OpenVolume(dir, root, "store")
	if err != nil {
		t.Fatal(err)
	}
	owner := &linux.Owner{UID: 33, GID: 33}
	times := &linux.FileTimes{
		Access: time.Unix(-10, 123456789).UTC(),
		Modify: time.Unix(1700000000, 999999999).UTC(),
		Change: time.Now().UTC(),
	}
	files = append(files,
		linux.File{Name: "store/sub", Created: true, Directory: true, Mode: 0755, Owner: owner, Times: times},
		linux.File{Name: "store/sub/item", Created: true, Mode: 0644, Owner: owner, Times: times},
		linux.File{Name: "store/legacy", Created: true, Mode: 0600, Owner: owner},
	)
	if err := v.Save(files); err != nil {
		t.Fatal(err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	again, restored, err := OpenVolume(dir, root, "store")
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	for _, i := range []int{1, 2} {
		if got := restored[i].Times; got == nil || *got != *times {
			t.Fatalf("%s timestamps: %+v, want %+v", restored[i].Name, got, times)
		}
	}
	if restored[3].Times != nil {
		t.Fatal("invented timestamps for a legacy volume entry")
	}
}

func TestNestedVolume(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "volume")
	root := []linux.File{{Name: "store", Directory: true}}
	v, files, err := OpenVolume(dir, root, "store")
	if err != nil {
		t.Fatal(err)
	}
	owner := &linux.Owner{UID: 999, GID: 21}
	files = append(files,
		linux.File{Name: "store/19", Directory: true, Created: true, Owner: owner, Mode: 02755},
		linux.File{Name: "store/19/data", Directory: true, Created: true, Owner: owner, Mode: 0700},
		linux.File{Name: "store/19/data/item", Created: true, Owner: owner, Mode: 0600, Data: []byte("row")},
		linux.File{Name: "store/empty", Directory: true, Created: true, Owner: owner, Mode: 01777},
	)
	if err := v.Save(files); err != nil {
		t.Fatal(err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	again, got, err := OpenVolume(dir, root, "store")
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if len(got) != len(files) {
		t.Fatalf("restored %d nodes", len(got))
	}
	for i, want := range files[1:] {
		f := got[i+1]
		if !f.Created || f.Directory != want.Directory || f.Name != want.Name || f.Mode != want.Mode ||
			f.Owner == nil || *f.Owner != *owner || !bytes.Equal(f.Data, want.Data) {
			t.Fatalf("restored %+v, want %+v", f, want)
		}
	}
}

func TestRejectInvalidVolumePaths(t *testing.T) {
	for _, name := range []string{"../outside", "/root", "missing/item", "a/../b", "a//b", "./data", "regular/item"} {
		dir := t.TempDir()
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		if err := w.SetComment(volumeFormat); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{"regular", name} {
			h := &zip.FileHeader{Name: path, Method: zip.Store}
			h.SetMode(0600)
			if _, err := w.CreateHeader(h); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "files.zip"), buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		v := Volume{dir: dir, target: "store", limit: linux.MaxWritten, entries: linux.DefaultVolumeEntries}
		if _, err := v.load([]linux.File{{Name: "store", Directory: true}}); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
}

func TestRejectIncompleteVolumeOwner(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "volume")
	v, _, err := OpenVolume(dir, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	if err := w.SetComment(volumeFormat); err != nil {
		t.Fatal(err)
	}
	h := &zip.FileHeader{Name: "entry", Comment: `{"uid":0}`}
	h.SetMode(0600)
	if _, err := w.CreateHeader(h); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "files.zip"), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := v.load(nil); err == nil {
		t.Fatal("accepted partial owner")
	}
}

func TestRejectBrokenVolume(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "volume")
	v, _, err := OpenVolume(dir, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "files.zip"), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := OpenVolume(dir, nil, ""); err == nil {
		t.Fatal("opened corrupt volume")
	}
}
