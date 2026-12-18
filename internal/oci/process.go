package oci

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Sanjeever/lxnt/internal/linux"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
)

type Process struct {
	v1.ImageConfig
	ImageID    string
	Created    time.Time
	LayerBytes int64
	Argv       []string
	ELF        []byte
	Files      []linux.File
}

func Load(dir, pin string) (*Process, error) {
	img, err := resolve(dir, pin)
	if err != nil {
		return nil, err
	}
	return img.process()
}

func (img *image) process() (*Process, error) {
	c := img.config
	if c.WorkingDir != "" && c.WorkingDir != "/" {
		return nil, fmt.Errorf("unsupported working directory %q", c.WorkingDir)
	}
	if c.User != "" && c.User != "1000" && c.User != "1000:1000" {
		return nil, fmt.Errorf("unsupported image user %q", c.User)
	}
	if len(c.Volumes) != 0 {
		return nil, fmt.Errorf("image volumes are unsupported")
	}
	argv := slices.Concat(c.Entrypoint, c.Cmd)
	if len(argv) == 0 || argv[0] == "" {
		return nil, fmt.Errorf("missing image command")
	}
	if !strings.HasPrefix(argv[0], "/") && !strings.HasPrefix(argv[0], "./") {
		return nil, fmt.Errorf("expected an explicit executable path in the guest root, got %q", argv[0])
	}
	files, err := assemble(img.layers)
	if err != nil {
		return nil, err
	}
	elf, err := linux.Executable(files, argv[0])
	if err != nil {
		return nil, err
	}
	p := &Process{ImageID: img.configID, Created: img.created, ImageConfig: c, Argv: argv, ELF: elf, Files: files}
	for _, layer := range img.layers {
		p.LayerBytes += int64(len(layer))
	}
	return p, nil
}
