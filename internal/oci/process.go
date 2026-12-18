package oci

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Sanjeever/lxnt/internal/linux"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
)

type Process struct {
	v1.ImageConfig                 // 原始 OCI 镜像配置
	ImageID        string          // 镜像配置摘要
	Created        time.Time       // 镜像创建时间
	LayerBytes     int64           // 各层展开后的总字节数
	Argv           []string        // 解析入口脚本后的来宾参数
	ELF            []byte          // 入口程序或脚本解释器的可执行文件
	Files          []linux.File    // 合并镜像层后的文件表
	CWD            linux.Directory // 已解析的初始工作目录
	Identity       linux.Owner     // 启动和权限检查使用的来宾身份
	VolumeDir      string          // 镜像声明的持久卷目标目录
}

func Load(dir, pin string) (*Process, error) {
	return Options{}.Load(dir, pin)
}

type Options struct {
	ImageUser bool // 按镜像选择来宾身份，空用户对应 0:0
}

func (opts Options) Load(dir, pin string) (*Process, error) {
	img, err := resolve(dir, pin)
	if err != nil {
		return nil, err
	}
	return img.processWith(opts)
}

func (img *image) process() (*Process, error) {
	return img.processWith(Options{})
}

func (img *image) processWith(opts Options) (*Process, error) {
	c := img.config
	user := linux.DefaultUser()
	switch {
	case opts.ImageUser && (c.User == "" || c.User == "0" || c.User == "0:0"):
		user = linux.Owner{}
	case c.User == "" || c.User == "1000" || c.User == "1000:1000":
	default:
		return nil, fmt.Errorf("unsupported image user %q", c.User)
	}
	if len(c.Volumes) > 1 {
		return nil, fmt.Errorf("multiple image volumes are unsupported")
	}
	argv := slices.Concat(c.Entrypoint, c.Cmd)
	if len(argv) == 0 || argv[0] == "" {
		return nil, fmt.Errorf("missing image command")
	}
	files, err := assemble(img.layers)
	if err != nil {
		return nil, err
	}
	cwd, err := user.WorkingDirectory(files, c.WorkingDir)
	if err != nil {
		return nil, err
	}
	path, elf, err := findCommand(user, cwd, files, c.Env, argv[0])
	if err != nil {
		return nil, err
	}
	if bytes.HasPrefix(elf, []byte("#!")) {
		argv, err = scriptArgs(elf, path, argv[1:])
		if err != nil {
			return nil, err
		}
		elf, err = user.Executable(cwd, files, argv[0])
		if err != nil {
			return nil, err
		}
	}
	p := &Process{ImageID: img.configID, Created: img.created, ImageConfig: c, Argv: argv, ELF: elf, Files: files, CWD: cwd, Identity: user}
	for target := range c.Volumes {
		name, absolute := strings.CutPrefix(target, "/")
		if !absolute || !validName(name) {
			return nil, fmt.Errorf("invalid image volume %q", target)
		}
		for _, f := range files {
			if f.Name == name && f.Directory {
				p.VolumeDir = name
			}
			if strings.HasPrefix(f.Name, name+"/") {
				return nil, fmt.Errorf("nonempty image volume %q is unsupported", target)
			}
		}
		if p.VolumeDir == "" {
			return nil, fmt.Errorf("expected existing image volume directory %q", target)
		}
	}
	for _, layer := range img.layers {
		p.LayerBytes += int64(len(layer))
	}
	return p, nil
}

func findCommand(user linux.Owner, cwd linux.Directory, files []linux.File, env []string, name string) (string, []byte, error) {
	if strings.Contains(name, "/") {
		if !strings.HasPrefix(name, "/") && !strings.HasPrefix(name, "./") {
			return "", nil, fmt.Errorf("unsupported image command path %q", name)
		}
		data, err := user.Executable(cwd, files, name)
		return name, data, err
	}
	for _, entry := range env {
		path, ok := strings.CutPrefix(entry, "PATH=")
		if !ok {
			continue
		}
		for _, dir := range strings.Split(path, ":") {
			candidate := name
			if dir != "" {
				candidate = strings.TrimSuffix(dir, "/") + "/" + name
			}
			if data, err := user.Executable(cwd, files, candidate); err == nil {
				return candidate, data, nil
			}
		}
		break
	}
	return "", nil, fmt.Errorf("no executable %q on image PATH", name)
}

// Linux 将解释器后的内容作为一个参数，再传入脚本路径和原命令的其余参数。
func scriptArgs(data []byte, path string, args []string) ([]string, error) {
	line, _, newline := bytes.Cut(data[2:min(len(data), 256)], []byte{'\n'})
	if !newline && len(data) >= 256 {
		return nil, fmt.Errorf("script header too long in %q", path)
	}
	name := strings.Trim(string(line), " \t")
	if name == "" || strings.IndexByte(name, 0) >= 0 {
		return nil, fmt.Errorf("invalid script interpreter in %q", path)
	}
	var argv []string
	if i := strings.IndexAny(name, " \t"); i >= 0 {
		argv = []string{name[:i], strings.TrimLeft(name[i:], " \t")}
	} else {
		argv = []string{name}
	}
	return append(append(argv, path), args...), nil
}
