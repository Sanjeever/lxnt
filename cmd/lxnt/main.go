package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/Sanjeever/lxnt/internal/oci"
	"github.com/Sanjeever/lxnt/internal/runner"
	"github.com/Sanjeever/lxnt/internal/service"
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
	usage, failure := "Usage: lxnt exec [--instructions count] [--listen port | --publish host_port:guest_port] [--interpreter path] [--file path]... [--executable path]... <elf> [args...]\n       lxnt run [--image-user] [--state dir [--log-limit bytes]] [--bind path [--bind-target guest_path]] [--volume dir] [--instructions count] [--publish host_port:guest_port] --digest sha256:<hash> <layout>\n       lxnt inspect|logs|stop|rm <state-dir>", "execution failed"
	if strings.HasPrefix(strings.ToLower(os.Getenv("LANG")), "zh") {
		usage, failure = "用法 lxnt exec [--instructions 条数] [--listen 端口 | --publish 宿主端口:来宾端口] [--interpreter 路径] [--file 路径]... [--executable 路径]... <elf> [参数...]\n     lxnt run [--image-user] [--state 目录 [--log-limit 字节数]] [--bind 路径 [--bind-target 来宾路径]] [--volume 目录] [--instructions 条数] [--publish 宿主端口:来宾端口] --digest sha256:<摘要> <镜像目录>\n     lxnt inspect|logs|stop|rm <状态目录>", "执行失败"
		usage += "\n     lxnt signal HUP|QUIT <状态目录>\n     lxnt api (--listen 端口 | --pipe) [--state 目录]\n     lxnt api --pipe --image 名称@sha256:<摘要> <镜像目录>"
		usage += "\n     lxnt api --pipe [--instructions 条数] [--forks 次数] [--threads 线程数] [--dynamic-mib MiB] [--writable-mib MiB] [--cpu-vendor intel] [--cpu-level x86-64-v2] [--large-images] [--allow-image-search] [--allow-env 变量名]... [--forward 镜像引用 宿主端口:来宾端口] [--volume-root 目录 [--volume-count 卷数] [--volume-entries 条目数]] [--allow-bind 文件 来宾路径] --allow-pull 名称@sha256:<摘要>..."
	} else {
		usage += "\n       lxnt signal HUP|QUIT <state-dir>\n       lxnt api (--listen port | --pipe) [--state dir]\n       lxnt api --pipe --image name@sha256:<hash> <layout>"
		usage += "\n       lxnt api --pipe [--instructions count] [--forks count] [--threads count] [--dynamic-mib MiB] [--writable-mib MiB] [--cpu-vendor intel] [--cpu-level x86-64-v2] [--large-images] [--allow-image-search] [--allow-env name]... [--forward image_ref host_port:guest_port] [--volume-root dir [--volume-count count] [--volume-entries count]] [--allow-bind file guest_path] --allow-pull name@sha256:<hash>..."
	}
	if len(args) > 0 && args[0] == "api" {
		options, ok := parseAPI(args[1:])
		if !ok {
			fmt.Fprintln(diag, usage)
			return 125
		}
		if err := serveAPI(options, os.Stdout); err != nil {
			fmt.Fprintf(diag, "lxnt: %s: %v\n", failure, err)
			return 125
		}
		return 0
	}
	if len(args) == 3 && args[0] == "signal" && (args[1] == "HUP" || args[1] == "QUIT") {
		if err := service.Signal(args[2], args[1]); err != nil {
			fmt.Fprintf(diag, "lxnt: %s: %v\n", failure, err)
			return 125
		}
		return 0
	}
	if len(args) == 2 && args[0] != "run" && args[0] != "exec" {
		var err error
		switch args[0] {
		case "inspect":
			var s service.State
			s, err = service.Inspect(args[1])
			if err == nil {
				err = json.NewEncoder(os.Stdout).Encode(s)
			}
		case "logs":
			err = service.Logs(args[1], os.Stdout, os.Stderr)
		case "stop":
			err = service.Stop(args[1])
		case "rm":
			err = service.Remove(args[1])
		default:
			fmt.Fprintln(diag, usage)
			return 125
		}
		if err != nil {
			fmt.Fprintf(diag, "lxnt: %s: %v\n", failure, err)
			return 125
		}
		return 0
	}
	if len(args) < 2 || args[0] != "exec" && args[0] != "run" {
		fmt.Fprintln(diag, usage)
		return 125
	}
	image := args[0] == "run"
	var digest, state, bind, bindTarget, volume string
	var logLimit uint64
	args = args[1:]
	var program runner.Program
	var imageOptions oci.Options
	port := -1
options:
	for len(args) > 0 {
		switch args[0] {
		case "--image-user":
			if !image || imageOptions.ImageUser {
				fmt.Fprintln(diag, usage)
				return 125
			}
			imageOptions.ImageUser = true
			args = args[1:]
			continue
		case "--instructions", "--publish":
		case "--state", "--digest", "--bind", "--bind-target", "--volume", "--log-limit":
			if !image {
				fmt.Fprintln(diag, usage)
				return 125
			}
		case "--file", "--executable", "--interpreter", "--listen":
			if image {
				fmt.Fprintln(diag, usage)
				return 125
			}
		default:
			break options
		}
		if len(args) < 2 || args[1] == "" {
			fmt.Fprintln(diag, usage)
			return 125
		}
		switch args[0] {
		case "--state":
			if state != "" {
				fmt.Fprintln(diag, usage)
				return 125
			}
			state = args[1]
		case "--log-limit":
			n, err := strconv.ParseUint(args[1], 10, 64)
			if err != nil || n == 0 || logLimit != 0 {
				fmt.Fprintln(diag, usage)
				return 125
			}
			logLimit = n
		case "--bind":
			if bind != "" {
				fmt.Fprintln(diag, usage)
				return 125
			}
			bind = args[1]
		case "--bind-target":
			if bindTarget != "" {
				fmt.Fprintln(diag, usage)
				return 125
			}
			bindTarget = args[1]
		case "--volume":
			if volume != "" {
				fmt.Fprintln(diag, usage)
				return 125
			}
			volume = args[1]
		case "--digest":
			if digest != "" {
				fmt.Fprintln(diag, usage)
				return 125
			}
			digest = args[1]
		case "--instructions":
			n, err := strconv.ParseUint(args[1], 10, 64)
			if err != nil || n == 0 || n > runner.MaxInstructions || program.Instructions != 0 {
				fmt.Fprintln(diag, usage)
				return 125
			}
			program.Instructions = n
		case "--publish":
			host, guest, ok := strings.Cut(args[1], ":")
			h, herr := strconv.ParseUint(host, 10, 16)
			g, gerr := strconv.ParseUint(guest, 10, 16)
			if !ok || herr != nil || gerr != nil || g == 0 || port >= 0 || program.Publish != nil {
				fmt.Fprintln(diag, usage)
				return 125
			}
			program.Publish = &runner.PortMapping{Host: uint16(h), Guest: uint16(g), Ready: diag}
		case "--listen":
			n, err := strconv.ParseUint(args[1], 10, 16)
			if err != nil || port >= 0 || program.Publish != nil {
				fmt.Fprintln(diag, usage)
				return 125
			}
			port = int(n)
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
	if len(args) == 0 || image && (len(args) != 1 || digest == "" || logLimit != 0 && state == "" || bindTarget != "" && bind == "") {
		fmt.Fprintln(diag, usage)
		return 125
	}
	if image {
		if program.Instructions == 0 {
			program.Instructions = 2_000_000
		}
		p, err := imageOptions.Load(args[0], digest)
		if err != nil {
			fmt.Fprintf(diag, "lxnt: %s: %v\n", failure, err)
			return 125
		}
		if bind != "" {
			root, handle, err := runner.BindAt(bind, bindTarget, p.Files)
			if err != nil {
				fmt.Fprintf(diag, "lxnt: %s: %v\n", failure, err)
				return 125
			}
			defer handle.Close()
			p.Files = root
		}
		if volume != "" {
			v, root, err := service.OpenVolume(volume, p.Files, p.VolumeDir)
			if err != nil {
				fmt.Fprintf(diag, "lxnt: %s: %v\n", failure, err)
				return 125
			}
			defer v.Close()
			p.Files, program.Save = root, v.Save
			program.ImageVolumeMetadata = imageOptions.ImageUser
		}
		var status uint8
		if state != "" {
			status, err = service.Run(state, digest, p, program.Options, logLimit, os.Stdout, os.Stderr)
		} else {
			status, err = program.Options.ExecImage(p, os.Stdin, os.Stdout, os.Stderr)
		}
		if err != nil {
			fmt.Fprintf(diag, "lxnt: %s: %v\n", failure, err)
			return 125
		}
		return int(status)
	}
	f, err := os.Open(args[0])
	if err != nil {
		fmt.Fprintf(diag, "lxnt: %s: %v\n", failure, err)
		return 125
	}
	defer f.Close()
	program.ELF = f
	var in io.Reader = os.Stdin
	var out io.Writer = os.Stdout
	if port >= 0 {
		conn, err := acceptLoopback(port, os.Stdout)
		if err != nil {
			fmt.Fprintf(diag, "lxnt: %s: %v\n", failure, err)
			return 125
		}
		defer conn.Close()
		in, out = conn, conn
	}
	status, err := runner.Exec(args, program, in, out, os.Stderr)
	if err != nil {
		fmt.Fprintf(diag, "lxnt: %s: %v\n", failure, err)
		return 125
	}
	return int(status)
}
