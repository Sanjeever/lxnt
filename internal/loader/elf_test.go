package loader

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxReference(t *testing.T) {
	dir := os.Getenv("LXNT_REFERENCE")
	if dir == "" {
		t.Skip("set LXNT_REFERENCE to the Linux artifact directory")
	}
	f, err := os.Open(filepath.Join(dir, "hello"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := Read(f)
	if err != nil {
		t.Fatal(err)
	}
	if img.Entry != 0x401000 || len(img.segments) != 3 {
		t.Fatalf("entry %#x, %d segments", img.Entry, len(img.segments))
	}
	for i, flags := range []elf.ProgFlag{elf.PF_R, elf.PF_R | elf.PF_X, elf.PF_R} {
		s := img.segments[i]
		if s.Flags != flags || s.Vaddr != 0x400000+uint64(i)*4096 || s.Filesz != s.Memsz {
			t.Fatalf("segment %d: %+v", i, s.ProgHeader)
		}
	}
	if got := string(img.segments[2].data); got != "LXNT\nok\n" {
		t.Fatalf("rodata = %q", got)
	}
}

func fixture(t *testing.T, change func(*elf.Header64, []elf.Prog64)) []byte {
	t.Helper()
	h := elf.Header64{
		Ident: [16]byte{0x7f, 'E', 'L', 'F', 2, 1, 1},
		Type:  uint16(elf.ET_EXEC), Machine: uint16(elf.EM_X86_64), Version: 1,
		Entry: 0x400000, Phoff: 64, Ehsize: 64, Phentsize: 56, Phnum: 2,
	}
	p := []elf.Prog64{
		{Type: uint32(elf.PT_LOAD), Flags: uint32(elf.PF_R | elf.PF_X), Vaddr: h.Entry, Filesz: 176, Memsz: 176, Align: 4096},
		{Type: uint32(elf.PT_LOAD), Flags: uint32(elf.PF_R | elf.PF_W), Vaddr: 0x402000, Memsz: 32, Align: 4096},
	}
	if change != nil {
		change(&h, p)
	}
	var b bytes.Buffer
	for _, v := range []any{h, p} {
		if err := binary.Write(&b, binary.LittleEndian, v); err != nil {
			t.Fatal(err)
		}
	}
	return b.Bytes()
}

func TestRead(t *testing.T) {
	data := fixture(t, nil)
	if _, err := Read(bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{0, 16, 63, 175} {
		if _, err := Read(bytes.NewReader(data[:n])); err == nil {
			t.Errorf("accepted %d-byte file", n)
		}
	}
	for _, tc := range []struct {
		want   string
		change func(*elf.Header64, []elf.Prog64)
	}{
		{"EM_AARCH64", func(h *elf.Header64, _ []elf.Prog64) { h.Machine = uint16(elf.EM_AARCH64) }},
		{"ET_REL", func(h *elf.Header64, _ []elf.Prog64) { h.Type = uint16(elf.ET_REL) }},
		{"PT_INTERP", func(_ *elf.Header64, p []elf.Prog64) { p[1].Type = uint32(elf.PT_INTERP) }},
		{"PT_DYNAMIC", func(_ *elf.Header64, p []elf.Prog64) { p[1].Type = uint32(elf.PT_DYNAMIC) }},
		{"executable stack", func(_ *elf.Header64, p []elf.Prog64) { p[0].Type = uint32(elf.PT_GNU_STACK) }},
		{"outside executable", func(h *elf.Header64, p []elf.Prog64) { h.Entry = p[1].Vaddr }},
		{"outside executable", func(h *elf.Header64, p []elf.Prog64) { h.Entry += p[0].Memsz }},
		{"outside file", func(_ *elf.Header64, p []elf.Prog64) { p[1].Off = 4096; p[1].Filesz = 1 }},
		{"program headers outside", func(_ *elf.Header64, p []elf.Prog64) { p[0].Filesz-- }},
		{"program headers outside", func(_ *elf.Header64, p []elf.Prog64) { p[0].Flags = uint32(elf.PF_X) }},
		{"exceeds memory", func(_ *elf.Header64, p []elf.Prog64) { p[0].Memsz-- }},
		{"outside guest", func(_ *elf.Header64, p []elf.Prog64) { p[1].Memsz = ^uint64(0) }},
		{"alignment", func(_ *elf.Header64, p []elf.Prog64) { p[1].Align = 3 }},
		{"page offsets", func(_ *elf.Header64, p []elf.Prog64) { p[1].Align = 1; p[1].Vaddr++ }},
		{"overlapping", func(_ *elf.Header64, p []elf.Prog64) { p[1].Vaddr = p[0].Vaddr }},
		{"segments exceed", func(_ *elf.Header64, p []elf.Prog64) { p[1].Memsz = maxLoadSize }},
		{"segments exceed", func(_ *elf.Header64, p []elf.Prog64) { p[1].Memsz = maxLoadSize - p[0].Memsz }},
		{"overlapping", func(_ *elf.Header64, p []elf.Prog64) {
			p[0].Flags |= uint32(elf.PF_W)
			p[0].Memsz = pageSize + 1
			p[1].Vaddr, p[1].Off = p[0].Vaddr+pageSize+8, 8
		}},
	} {
		_, err := Read(bytes.NewReader(fixture(t, tc.change)))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("want %q, got %v", tc.want, err)
		}
	}
}

func TestGuestImageSize(t *testing.T) {
	data := make([]byte, 56<<20+1)
	copy(data, fixture(t, nil))
	if _, err := Read(bytes.NewReader(data)); err == nil || !strings.Contains(err.Error(), "16777216") {
		t.Fatalf("unexpected direct file limit: %v", err)
	}
	if _, err := LoadGuest(data[:56<<20], nil); err != nil {
		t.Fatalf("guest ELF at limit: %v", err)
	}
	if _, err := LoadGuest(data, nil); err == nil || !strings.Contains(err.Error(), "58720256") {
		t.Fatalf("guest ELF beyond limit: %v", err)
	}
}

func TestFixedAddressGuestWithInterpreter(t *testing.T) {
	program := fixture(t, func(h *elf.Header64, p []elf.Prog64) {
		p[1] = elf.Prog64{Type: uint32(elf.PT_INTERP), Off: 176, Filesz: 4}
	})
	program = append(program, '/', 'l', 'd', 0)
	interp := fixture(t, func(h *elf.Header64, p []elf.Prog64) { h.Type = uint16(elf.ET_DYN) })
	resolve := func(name string) ([]byte, error) {
		if name != "/ld" {
			t.Fatalf("interpreter %q", name)
		}
		return interp, nil
	}
	if _, err := Read(bytes.NewReader(program)); err == nil {
		t.Fatal("loaded dynamic executable without a guest interpreter")
	}
	missing := fixture(t, func(_ *elf.Header64, p []elf.Prog64) { p[1].Type = uint32(elf.PT_DYNAMIC) })
	if _, err := LoadGuest(missing, resolve); err == nil || !strings.Contains(err.Error(), "PT_DYNAMIC") {
		t.Fatalf("dynamic executable without PT_INTERP: %v", err)
	}
	img, err := LoadGuest(program, resolve)
	if err != nil {
		t.Fatal(err)
	}
	if img.Entry != 0x400000 || img.phdr != 0x400040 || img.Start != interpreterBase+0x400000 || img.interpBase != interpreterBase {
		t.Fatalf("unexpected addresses: entry=%#x phdr=%#x start=%#x base=%#x", img.Entry, img.phdr, img.Start, img.interpBase)
	}
	m, err := img.Map("dynamic")
	if err != nil {
		t.Fatal(err)
	}
	if m.Brk(0) != 0x401000 || m.Brk(0x402000) != 0x402000 {
		t.Fatal("heap must follow the main executable")
	}
	if _, ok := m.MapAnonymous(img.Start, pageSize, true, true, true); ok {
		t.Fatal("fixed mapping replaced the interpreter")
	}
	if m.Unmap(img.Start-pageSize, 2*pageSize) || m.dynamicPages != 1 {
		t.Fatal("unmapping the interpreter changed the dynamic page budget")
	}
	for _, addr := range []uint64{img.Entry, img.Start} {
		var b [4]byte
		if _, err := m.Fetch(addr, b[:]); err != nil || string(b[:]) != "\x7fELF" {
			t.Fatalf("fetch at %#x: %x %v", addr, b, err)
		}
	}
	binary.LittleEndian.PutUint64(program[24:], img.Start)
	binary.LittleEndian.PutUint64(program[64+16:], img.Start)
	if _, err := LoadGuest(program, resolve); err == nil || !strings.Contains(err.Error(), "overlap") {
		t.Fatalf("interpreter collision: %v", err)
	}
}

func TestInterpreterLayout(t *testing.T) {
	program := fixture(t, func(h *elf.Header64, p []elf.Prog64) {
		h.Type = uint16(elf.ET_DYN)
		p[1] = elf.Prog64{Type: uint32(elf.PT_INTERP), Off: 176, Filesz: 3}
	})
	program = append(program, 'l', 'd', 0)
	interp := fixture(t, func(h *elf.Header64, _ []elf.Prog64) { h.Type = uint16(elf.ET_DYN) })
	standalone, err := Read(bytes.NewReader(interp))
	if err != nil || standalone.Start != interpreterBase+0x400000 || standalone.Start != standalone.Entry || standalone.interpBase != 0 {
		t.Fatalf("standalone image: %+v, %v", standalone, err)
	}
	if _, err := Read(bytes.NewReader(program)); err == nil {
		t.Fatal("accepted PT_INTERP without an interpreter")
	}
	resolve := func(name string) ([]byte, error) {
		if name != "ld" {
			t.Fatalf("unexpected interpreter path %q", name)
		}
		return interp, nil
	}
	guest, err := LoadGuest(program, resolve)
	if err != nil || guest.Entry != programBase+0x400000 || guest.Start != interpreterBase+0x400000 {
		t.Fatalf("guest image: %+v, %v", guest, err)
	}
	for _, input := range [][]byte{fixture(t, nil), interp} {
		if _, err := LoadGuest(input, func(string) ([]byte, error) {
			t.Fatal("unexpected lookup for standalone image")
			return nil, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := LoadGuest(program, func(string) ([]byte, error) {
		return nil, os.ErrNotExist
	}); err == nil || !strings.Contains(err.Error(), "interpreter \"ld\"") {
		t.Fatalf("missing interpreter: %v", err)
	}
	if _, err := LoadGuest(program, func(string) ([]byte, error) {
		return program, nil
	}); err == nil {
		t.Fatal("accepted recursive interpreter")
	}
	img, err := Load(bytes.NewReader(program), bytes.NewReader(interp))
	if err != nil {
		t.Fatal(err)
	}
	if img.Entry != programBase+0x400000 || img.Start != interpreterBase+0x400000 || img.phdr != programBase+0x400040 {
		t.Fatalf("entry %#x start %#x phdr %#x", img.Entry, img.Start, img.phdr)
	}
	m, err := img.Map("pie")
	if err != nil {
		t.Fatal(err)
	}
	var b [4]byte
	for _, addr := range []uint64{img.Entry, img.Start} {
		if _, err := m.Fetch(addr, b[:]); err != nil || string(b[:]) != "\x7fELF" {
			t.Fatalf("fetch %#x: %x %v", addr, b, err)
		}
	}
	if m.Brk(0) != programBase+0x401000 {
		t.Fatalf("heap %#x", m.Brk(0))
	}
	overlap := fixture(t, func(h *elf.Header64, p []elf.Prog64) {
		h.Type = uint16(elf.ET_DYN)
		p[1].Vaddr = programBase - interpreterBase + 0x400000
	})
	for _, pair := range [][2][]byte{{program, overlap}, {program, program}, {interp, interp}, {program, fixture(t, nil)}, {program[:178], interp}} {
		if _, err := Load(bytes.NewReader(pair[0]), bytes.NewReader(pair[1])); err == nil {
			t.Error("accepted invalid interpreter pair")
		}
	}
	program[len(program)-1] = 'x'
	if _, err := Load(bytes.NewReader(program), bytes.NewReader(interp)); err == nil {
		t.Fatal("unterminated PT_INTERP")
	}
}
