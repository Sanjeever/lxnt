package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/Sanjeever/lxnt/internal/runner"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	diag := os.Stderr
	if path := os.Getenv("LXNT_DIAGNOSTICS"); path != "" {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			fmt.Fprintln(os.Stderr, "lxnt: LXNT_DIAGNOSTICS:", err)
			return 125
		}
		defer f.Close()
		diag = f
	}
	usage, failure := "Usage: lxnt exec [--file path]... <elf> [args...]", "execution failed"
	if strings.HasPrefix(strings.ToLower(os.Getenv("LANG")), "zh") {
		usage, failure = "用法 lxnt exec [--file 路径]... <elf> [参数...]", "执行失败"
	}
	if len(args) < 2 || args[0] != "exec" {
		fmt.Fprintln(diag, usage)
		return 125
	}
	args = args[1:]
	var files []string
	for len(args) >= 2 && args[0] == "--file" {
		files = append(files, args[1])
		args = args[2:]
	}
	if len(args) == 0 || args[0] == "--file" {
		fmt.Fprintln(diag, usage)
		return 125
	}
	f, err := os.Open(args[0])
	if err != nil {
		fmt.Fprintf(diag, "lxnt: %s: %v\n", failure, err)
		return 125
	}
	defer f.Close()
	status, err := runner.Exec(args, f, os.Stdin, os.Stdout, os.Stderr, files...)
	if err != nil {
		fmt.Fprintf(diag, "lxnt: %s: %v\n", failure, err)
		return 125
	}
	return int(status)
}
