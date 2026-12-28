// 使用容器的 /dev 和私有 /dev/shm 挂载运行 Linux 生成的探针。
package main

import (
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/oci"
	"github.com/Sanjeever/lxnt/internal/runner"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("expected a guest device probe")
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	p := &oci.Process{
		ELF: data, Argv: []string{filepath.Base(os.Args[1])}, Identity: linux.DefaultUser(),
		Files: []linux.File{{Name: "dev", Directory: true, Mode: 0755, Owner: &linux.Owner{}}},
	}
	status, err := (runner.Options{ShmSize: 8192}).ExecImage(p, os.Stdin, io.Discard, os.Stderr)
	if err != nil || status != 0 {
		log.Fatalf("%s exited %d, error %v", p.Argv[0], status, err)
	}
}
