package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/Sanjeever/lxnt/internal/oci"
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
	usage, failure := "Usage: lxnt exec [--interpreter path] [--file path]... [--executable path]... <elf> [args...]\n       lxnt run --digest sha256:<hash> <layout>", "execution failed"
	if strings.HasPrefix(strings.ToLower(os.Getenv("LANG")), "zh") {
		usage, failure = "用法 lxnt exec [--interpreter 路径] [--file 路径]... [--executable 路径]... <elf> [参数...]\n     lxnt run --digest sha256:<摘要> <镜像目录>", "执行失败"
	}
	if len(args) == 4 && args[0] == "run" && args[1] == "--digest" {
		p, err := oci.Load(args[3], args[2])
		if err != nil {
			fmt.Fprintf(diag, "lxnt: %s: %v\n", failure, err)
			return 125
		}
		status, err := runner.ExecRoot(p.ELF, p.Argv, p.Env, p.Files, os.Stdin, os.Stdout, os.Stderr)
		if err != nil {
			fmt.Fprintf(diag, "lxnt: %s: %v\n", failure, err)
			return 125
		}
		return int(status)
	}
	if len(args) < 2 || args[0] != "exec" {
		fmt.Fprintln(diag, usage)
		return 125
	}
	args = args[1:]
	var program runner.Program
	for len(args) > 0 && (args[0] == "--file" || args[0] == "--executable" || args[0] == "--interpreter") {
		if len(args) < 2 {
			fmt.Fprintln(diag, usage)
			return 125
		}
		switch args[0] {
		case "--file":
			program.Files = append(program.Files, args[1])
		case "--executable":
			program.Executables = append(program.Executables, args[1])
		case "--interpreter":
			if program.Interpreter != nil {
				fmt.Fprintln(diag, usage)
				return 125
			}
			ld, err := os.Open(args[1])
			if err != nil {
				fmt.Fprintf(diag, "lxnt: %s: %v\n", failure, err)
				return 125
			}
			defer ld.Close()
			program.Interpreter = ld
		}
		args = args[2:]
	}
	if len(args) == 0 {
		fmt.Fprintln(diag, usage)
		return 125
	}
	f, err := os.Open(args[0])
	if err != nil {
		fmt.Fprintf(diag, "lxnt: %s: %v\n", failure, err)
		return 125
	}
	defer f.Close()
	program.ELF = f
	status, err := runner.Exec(args, program, os.Stdin, os.Stdout, os.Stderr)
	if err != nil {
		fmt.Fprintf(diag, "lxnt: %s: %v\n", failure, err)
		return 125
	}
	return int(status)
}
