package oci

import (
	"slices"
	"testing"

	v1 "github.com/opencontainers/image-spec/specs-go/v1"
)

func TestImageCommand(t *testing.T) {
	img := image{layers: [][]byte{layer(t, entry{"app", "elf", 0555}, entry{"data", "file", 0444})}}
	for _, cfg := range []v1.ImageConfig{
		{Cmd: []string{"/app", "arg"}}, {Entrypoint: []string{"/app"}, Cmd: []string{"arg"}},
	} {
		img.config = cfg
		p, err := img.process()
		if err != nil || !slices.Equal(p.Argv, []string{"/app", "arg"}) || string(p.ELF) != "elf" ||
			p.LayerBytes != int64(len(img.layers[0])) || !p.Created.IsZero() {
			t.Fatalf("%+v: %v", p, err)
		}
	}
	for _, cfg := range []v1.ImageConfig{
		{}, {Cmd: []string{"app"}}, {Cmd: []string{"./data"}}, {Cmd: []string{"/absent"}},
		{Cmd: []string{"../app"}}, {Cmd: []string{"/app"}, User: "0"},
		{Cmd: []string{"/app"}, WorkingDir: "/var"}, {Cmd: []string{"/app"}, Volumes: map[string]struct{}{"/data": {}}},
	} {
		img.config = cfg
		if _, err := img.process(); err == nil {
			t.Errorf("accepted %+v", cfg)
		}
	}
}
