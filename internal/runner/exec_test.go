package runner

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestLinuxFixtures(t *testing.T) {
	dir := os.Getenv("LXNT_REFERENCE")
	if dir == "" {
		t.Skip("set LXNT_REFERENCE to the complete Linux artifact directory")
	}
	for _, name := range []string{"hello", "bad-fd", "bad-address", "unknown", "exit-group", "binary"} {
		t.Run(name, func(t *testing.T) {
			f, err := os.Open(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			var stdout, stderr bytes.Buffer
			status, err := Exec(name, f, &stdout, &stderr)
			if err != nil {
				t.Fatal(err)
			}
			prefix := name + "."
			if name == "hello" {
				prefix = ""
			}
			for file, got := range map[string][]byte{
				"stdout.bin": stdout.Bytes(), "stderr.bin": stderr.Bytes(), "exit.txt": []byte(fmt.Sprintf("%d\n", status)),
			} {
				want, err := os.ReadFile(filepath.Join(dir, prefix+file))
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, want) {
					t.Errorf("%s: got %q, Linux %q", file, got, want)
				}
			}
		})
	}
}
