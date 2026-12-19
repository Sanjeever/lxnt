// 使用与容器相同的私有 /dev/shm 挂载运行 Linux 生成的探针。
package main

import (
	"io"
	"log"
	"os"

	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/oci"
	"github.com/Sanjeever/lxnt/internal/runner"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("expected a shared file probe")
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	p := &oci.Process{
		ELF: data, Argv: []string{"shared-file"}, Identity: linux.DefaultUser(),
		Files: []linux.File{{Name: "dev", Directory: true, Mode: 0755, Owner: &linux.Owner{}}},
	}
	status, err := (runner.Options{ShmSize: 8192}).ExecImage(p, os.Stdin, io.Discard, os.Stderr)
	if err != nil || status != 0 {
		log.Fatalf("shared file probe exited %d, error %v", status, err)
	}
}
