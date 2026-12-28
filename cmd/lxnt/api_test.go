package main

import (
	"slices"
	"testing"
)

func TestPipePullOptions(t *testing.T) {
	pair, valid := parseAPI([]string{"--pipe", "--writable-mib", "224", "--volume-root", "vol", "--volume-count", "2", "--volume-entries", "5120", "--allow-pull", "pin"})
	if !valid || pair.pull.VolumeCount != 2 || pair.pull.VolumeItems != 5120 || pair.pull.WritableMiB != 224 {
		t.Fatal("volume count and entry limits")
	}
	volume, valid := parseAPI([]string{"--pipe", "--volume-root", "vol", "--volume-entries", "1024", "--allow-pull", "pin"})
	if !valid || volume.pull.VolumeItems != 1024 {
		t.Fatal("volume entry budget")
	}
	writable, ok := parseAPI([]string{"--pipe", "--writable-mib", "48", "--allow-pull", "pin"})
	if !ok || writable.pull.WritableMiB != 48 {
		t.Fatal("explicit writable file limit")
	}
	extended, valid := parseAPI([]string{"--pipe", "--instructions", "2400000000", "--forks", "48", "--dynamic-mib", "224", "--allow-pull", "pin"})
	if !valid || extended.pull.Instructions != 2_400_000_000 || extended.pull.DynamicMiB != 224 || extended.pull.Forks != 48 {
		t.Fatal("explicit image limits")
	}
	maximum, valid := parseAPI([]string{"--pipe", "--instructions", "24000000000", "--forks", "112", "--threads", "40", "--dynamic-mib", "528", "--allow-pull", "pin"})
	if !valid || maximum.pull.Instructions != 24_000_000_000 || maximum.pull.Forks != 112 || maximum.pull.Threads != 40 || maximum.pull.DynamicMiB != 528 {
		t.Fatal("maximum image limits")
	}
	args := []string{"--pipe", "--instructions", "100000000", "--volume-root", "volumes", "--allow-bind", "page", "/index.html", "--allow-pull", "pin"}
	opt, ok := parseAPI(args)
	if opt.pull.LargeImages || opt.pull.WritableMiB != 0 || opt.pull.VolumeItems != 0 {
		t.Fatal("large image budget enabled by default")
	}
	memory, okMemory := parseAPI([]string{"--pipe", "--dynamic-mib", "192", "--allow-pull", "pin"})
	if !okMemory || memory.pull.DynamicMiB != 192 || opt.pull.DynamicMiB != 0 {
		t.Fatal("dynamic memory authorization")
	}
	forks, valid := parseAPI([]string{"--pipe", "--forks", "32", "--allow-pull", "pin"})
	if !valid || forks.pull.Forks != 32 || opt.pull.Forks != 0 {
		t.Fatal("fork budget")
	}
	threads, valid := parseAPI([]string{"--pipe", "--forks", "80", "--threads", "32", "--dynamic-mib", "272", "--allow-pull", "pin"})
	if !valid || threads.pull.Threads != 32 || forks.pull.Threads != 0 || threads.pull.Forks != 80 {
		t.Fatal("thread limit")
	}
	intel, valid := parseAPI([]string{"--pipe", "--cpu-vendor", "intel", "--allow-pull", "pin"})
	if !valid || !intel.pull.IntelVendor || intel.pull.X86V2 || opt.pull.IntelVendor || opt.pull.X86V2 {
		t.Fatal("virtual CPU vendor and v2 features must be opt-in")
	}
	v2, valid := parseAPI([]string{"--pipe", "--cpu-vendor", "intel", "--cpu-level", "x86-64-v2", "--large-images", "--allow-pull", "pin"})
	if !valid || !v2.pull.X86V2 || !v2.pull.IntelVendor || !v2.pull.LargeImages || v2.pull.ImageSearch {
		t.Fatal("missing v2 CPU features for large images")
	}
	search, valid := parseAPI([]string{"--pipe", "--large-images", "--allow-image-search", "--allow-env", "DB", "--allow-pull", "pin"})
	if !valid || !search.pull.ImageSearch || !search.pull.LargeImages || !slices.Equal(search.pull.AllowEnv, []string{"DB"}) {
		t.Fatal("image directory search authorization")
	}
	if !ok || opt.pull.Instructions != 100000000 || opt.pull.VolumeRoot != "volumes" || opt.pull.BindFile != "page" || opt.pull.BindTarget != "/index.html" || len(opt.pull.Allowed) != 1 {
		t.Fatalf("pipe options: %+v", opt)
	}
	if large, ok := parseAPI([]string{"--pipe", "--large-images", "--allow-pull", "pin"}); !ok || !large.pull.LargeImages {
		t.Fatal("missing large image budget")
	}
	if env, ok := parseAPI([]string{"--pipe", "--allow-env", "VALUE", "--allow-pull", "pin"}); !ok || !slices.Equal(env.pull.AllowEnv, []string{"VALUE"}) {
		t.Fatal("missing guest environment authorization")
	}
	env, ok := parseAPI([]string{"--pipe", "--allow-env", "USER_NAME", "--allow-env", "DB_NAME", "--forward", "pin", "8080:80", "--allow-pull", "pin"})
	if !ok || !slices.Equal(env.pull.AllowEnv, []string{"USER_NAME", "DB_NAME"}) || env.pull.Forward.Host != 8080 {
		t.Fatal("rejected repeated guest environment authorizations")
	}
	forward, ok := parseAPI([]string{"--pipe", "--forward", "pin", "18080:80", "--allow-pull", "pin"})
	if !ok || forward.pull.Forward.Image != "pin" || forward.pull.Forward.Host != 18080 || forward.pull.Forward.Guest != 80 {
		t.Fatal("missing port authorization")
	}
	for _, bad := range [][]string{
		{"--pipe", "--dynamic-mib", "0", "--allow-pull", "pin"},
		{"--pipe", "--writable-mib", "0", "--allow-pull", "pin"},
		{"--pipe", "--writable-mib", "225", "--allow-pull", "pin"},
		{"--pipe", "--writable-mib", "32"},
		{"--pipe", "--volume-entries", "512", "--allow-pull", "pin"},
		{"--pipe", "--volume-count", "2", "--allow-pull", "pin"},
		{"--pipe", "--volume-root", "vol", "--volume-count", "0", "--allow-pull", "pin"},
		{"--pipe", "--volume-root", "vol", "--volume-count", "3", "--allow-pull", "pin"},
		{"--pipe", "--volume-root", "vol", "--volume-entries", "0", "--allow-pull", "pin"},
		{"--pipe", "--volume-root", "vol", "--volume-entries", "5121", "--allow-pull", "pin"},
		{"--pipe", "--dynamic-mib", "529", "--allow-pull", "pin"},
		{"--pipe", "--dynamic-mib", "192"},
		{"--pipe", "--forks", "113", "--allow-pull", "pin"},
		{"--pipe", "--forks", "0", "--allow-pull", "pin"},
		{"--pipe", "--forks", "32"},
		{"--pipe", "--threads", "0", "--allow-pull", "pin"},
		{"--pipe", "--threads", "41", "--allow-pull", "pin"},
		{"--pipe", "--threads", "32"},
		{"--listen", "0", "--threads", "32", "--allow-pull", "pin"},
		{"--pipe", "--cpu-vendor", "host", "--allow-pull", "pin"},
		{"--pipe", "--cpu-vendor", "intel"},
		{"--pipe", "--cpu-level", "host", "--allow-pull", "pin"},
		{"--pipe", "--cpu-level", "x86-64-v2"},
		{"--listen", "0", "--cpu-level", "x86-64-v2", "--allow-pull", "pin"},
		{"--pipe", "--forward", "pin", "0:80", "--allow-pull", "pin"},
		{"--pipe", "--forward", "pin", "18080:65536", "--allow-pull", "pin"},
		{"--pipe", "--forward", "pin", "18080:80"},
		{"--listen", "0", "--forward", "pin", "18080:80", "--allow-pull", "pin"},
		{"--pipe", "--allow-env", "VALUE"},
		{"--pipe", "--allow-env", "VALUE", "--allow-env", "", "--allow-pull", "pin"},
		{"--listen", "0", "--allow-env", "VALUE", "--allow-pull", "pin"},
		{"--pipe", "--large-images"},
		{"--pipe", "--allow-image-search"},
		{"--listen", "0", "--allow-image-search", "--allow-pull", "pin"},
		{"--listen", "0", "--large-images", "--allow-pull", "pin"},
		{"--pipe", "--instructions", "24000000001", "--allow-pull", "pin"},
		{"--pipe", "--instructions", "0", "--allow-pull", "pin"},
		{"--listen", "0", "--allow-bind", "page", "/index.html", "--allow-pull", "pin"},
		{"--pipe", "--allow-bind", "page", "/index.html"},
		{"--pipe", "--allow-bind", "page", "/index.html", "--state", "dir"},
	} {
		if _, ok := parseAPI(bad); ok {
			t.Fatalf("accepted %q", bad)
		}
	}
}
