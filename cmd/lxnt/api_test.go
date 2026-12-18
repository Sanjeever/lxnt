package main

import "testing"

func TestPipePullOptions(t *testing.T) {
	args := []string{"--pipe", "--instructions", "100000000", "--volume-root", "volumes", "--allow-bind", "page", "/index.html", "--allow-pull", "pin"}
	opt, ok := parseAPI(args)
	if !ok || opt.pull.Instructions != 100000000 || opt.pull.VolumeRoot != "volumes" || opt.pull.BindFile != "page" || opt.pull.BindTarget != "/index.html" || len(opt.pull.Allowed) != 1 {
		t.Fatalf("pipe options: %+v", opt)
	}
	for _, bad := range [][]string{
		{"--pipe", "--instructions", "100000001", "--allow-pull", "pin"},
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
