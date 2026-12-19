// Package service 管理前台 OCI 运行的本地状态。容器退出后无需常驻进程。
package service

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Sanjeever/lxnt/internal/linux"
	"github.com/Sanjeever/lxnt/internal/oci"
	"github.com/Sanjeever/lxnt/internal/runner"
)

type State struct {
	VolumeName    string    `json:"-"` // 会话分配的卷名，不含宿主目录
	ShmSize       int       `json:"-"` // 管道会话中 /dev/shm 的独立字节预算
	RestartAlways bool      `json:"-"` // 管道会话是否在来宾退出后重启
	Restarting    bool      `json:"-"` // 正在等待下一次启动
	RestartCount  int       `json:"-"` // 已执行的自动重启次数
	StartedAt     time.Time `json:"-"` // 当前或最近一次会话执行的启动时间

	Command      []string          `json:"command"`
	Labels       map[string]string `json:"labels,omitempty"`
	MountKinds   []string          `json:"mount_kinds"`
	VolumeDir    string            `json:"volume_dir,omitempty"` // 镜像声明的来宾卷目录，相对根目录
	BindTargets  []string          `json:"bind_targets,omitempty"`
	ID           string            `json:"id"`
	ImageID      string            `json:"image_id"`
	Created      time.Time         `json:"created"`
	Digest       string            `json:"digest"`
	Instructions uint64            `json:"instructions"`
	LogLimit     uint64            `json:"log_limit"`
	GuestPort    uint16            `json:"guest_port,omitempty"`
	Address      string            `json:"address,omitempty"`
	Status       string            `json:"status"`
	ExitCode     *uint8            `json:"exit_code,omitempty"`
	Error        string            `json:"error,omitempty"`
}

const DefaultLogLimit = 16 << 20

type logStream struct {
	dst       io.Writer
	remaining *uint64
}

func (s logStream) Write(p []byte) (int, error) {
	if uint64(len(p)) > *s.remaining {
		return 0, linux.ErrLogLimit
	}
	n, err := s.dst.Write(p)
	*s.remaining -= uint64(n)
	return n, err
}

func writeState(path string, s State) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

// 每次运行独占一个新目录。先关闭日志并写入最终结果，再释放 owner。
func Run(dir, digest string, p *oci.Process, opts runner.Options, logLimit uint64, stdout, stderr io.Writer) (uint8, error) {
	var id [32]byte
	if _, err := rand.Read(id[:]); err != nil {
		return 0, err
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return 0, err
	}
	owner, err := createOwner(filepath.Join(dir, "owner"))
	if err != nil {
		return 0, err
	}
	defer owner.Close()
	if logLimit == 0 {
		logLimit = DefaultLogLimit
	}
	s := State{
		Command: p.Argv, Labels: p.Labels, MountKinds: []string{},
		ID: hex.EncodeToString(id[:]), ImageID: p.ImageID, Created: time.Now().UTC(),
		Digest: digest, Instructions: opts.Budget(), LogLimit: logLimit, Status: "running",
	}
	for _, file := range p.Files {
		if file.Source != nil {
			s.BindTargets = append(s.BindTargets, "/"+file.Name)
		}
	}
	if len(s.BindTargets) != 0 {
		s.MountKinds = append(s.MountKinds, "bind")
	}
	if opts.Save != nil {
		s.MountKinds = append(s.MountKinds, "volume")
		s.VolumeDir = p.VolumeDir
	}
	if opts.Publish != nil {
		s.GuestPort = opts.Publish.Guest
	}
	if err := writeState(filepath.Join(dir, "lxnt.json"), s); err != nil {
		return 0, err
	}
	code, err := execute(dir, owner, p, opts, logLimit, stdout, stderr)
	code, err = finish(&s, code, err)
	tmp := filepath.Join(dir, "result.tmp")
	if writeErr := writeState(tmp, s); writeErr != nil {
		return code, errors.Join(err, writeErr)
	}
	return code, errors.Join(err, os.Rename(tmp, filepath.Join(dir, "result.json")))
}

func finish(s *State, code uint8, err error) (uint8, error) {
	switch {
	case errors.Is(err, linux.ErrStopped):
		s.Status = "stopped"
		code, err = 137, nil
	case err != nil:
		s.Status, s.Error = "failed", err.Error()
	default:
		s.Status, s.ExitCode = "exited", &code
	}
	return code, err
}

func execute(dir string, owner *os.File, p *oci.Process, opts runner.Options, logLimit uint64, stdout, stderr io.Writer) (uint8, error) {
	out, err := os.OpenFile(filepath.Join(dir, "stdout"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return 0, err
	}
	defer out.Close()
	errout, err := os.OpenFile(filepath.Join(dir, "stderr"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return 0, err
	}
	defer errout.Close()
	if opts.Publish != nil {
		port := *opts.Publish
		port.Ready = publication(dir)
		if opts.Publish.Ready != nil {
			port.Ready = io.MultiWriter(port.Ready, opts.Publish.Ready)
		}
		opts.Publish = &port
	}
	stop, done := make(chan struct{}), make(chan struct{})
	signals := make(chan int, 2)
	watched := make(chan error, 1)
	go func() {
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		defer close(watched)
		var offset int64
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				var b [1]byte
				_, err := owner.ReadAt(b[:], offset)
				if err == io.EOF {
					continue
				}
				offset++
				if err == nil && (b[0] == 'H' || b[0] == 'Q') {
					sig := 1
					if b[0] == 'Q' {
						sig = 3
					}
					select {
					case signals <- sig:
					case <-done:
						return
					}
					continue
				}
				watched <- err
				close(stop)
				return
			}
		}
	}()
	opts.Stop = stop
	opts.Signals = signals
	code, err := opts.ExecImage(p, bytes.NewReader(nil),
		logStream{io.MultiWriter(out, stdout), &logLimit}, logStream{io.MultiWriter(errout, stderr), &logLimit})
	close(done)
	if watchErr := <-watched; watchErr != nil {
		return 0, watchErr
	}
	return code, err
}

type publication string

func (dir publication) Write(b []byte) (int, error) {
	if err := os.WriteFile(filepath.Join(string(dir), "address"), b, 0600); err != nil {
		return 0, err
	}
	return len(b), nil
}

func Inspect(dir string) (State, error) {
	var s State
	data, err := os.ReadFile(filepath.Join(dir, "lxnt.json"))
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil || s.Status != "running" || s.Digest == "" {
		return s, fmt.Errorf("invalid LXNT state in %q", dir)
	}
	running, err := active(filepath.Join(dir, "owner"))
	if err != nil {
		return s, err
	}
	if !running {
		result, err := os.ReadFile(filepath.Join(dir, "result.json"))
		if errors.Is(err, os.ErrNotExist) {
			s.Status = "interrupted"
		} else if err != nil {
			return s, err
		} else if err := json.Unmarshal(result, &s); err != nil {
			return s, err
		}
	}
	addr, err := os.ReadFile(filepath.Join(dir, "address"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return s, err
	}
	s.Address = strings.TrimSpace(string(addr))
	return s, nil
}

func Logs(dir string, stdout, stderr io.Writer) error {
	s, err := Inspect(dir)
	if err != nil {
		return err
	}
	return s.Logs(dir, stdout, stderr)
}

func (s State) Logs(dir string, stdout, stderr io.Writer) error {
	// 先打开两个文件再核对实例，避免目录被复用时读取新服务的日志。
	out, err := os.Open(filepath.Join(dir, "stdout"))
	if err != nil {
		return err
	}
	defer out.Close()
	errout, err := os.Open(filepath.Join(dir, "stderr"))
	if err != nil {
		return err
	}
	defer errout.Close()
	current, err := Inspect(dir)
	if err != nil {
		return err
	}
	if current.ID != s.ID {
		return errors.New("service identity changed")
	}
	for _, stream := range []struct {
		file *os.File
		dst  io.Writer
	}{{out, stdout}, {errout, stderr}} {
		f, dst := stream.file, stream.dst
		if dst == nil {
			continue
		}
		info, err := f.Stat()
		if err != nil {
			return err
		}
		if _, err := io.CopyN(dst, f, info.Size()); err != nil {
			return err
		}
	}
	return nil
}

func Signal(dir, name string) error {
	switch name {
	case "HUP":
		return request(dir, 'H')
	case "QUIT":
		return request(dir, 'Q')
	default:
		return fmt.Errorf("unsupported guest signal %q", name)
	}
}

func request(dir string, command byte) error {
	s, err := Inspect(dir)
	if err != nil {
		return err
	}
	if s.Status != "running" {
		return fmt.Errorf("service is %s", s.Status)
	}
	path := filepath.Join(dir, "owner")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	_, err = f.Write([]byte{command})
	return errors.Join(err, f.Close())
}

func Stop(dir string) error {
	if err := request(dir, 1); err != nil {
		return err
	}
	path := filepath.Join(dir, "owner")
	deadline := time.Now().Add(35 * time.Second)
	for time.Now().Before(deadline) {
		running, err := active(path)
		if err != nil {
			return err
		}
		if !running {
			s, err := Inspect(dir)
			if err != nil {
				return err
			}
			if s.Status != "stopped" {
				return fmt.Errorf("service ended with status %s", s.Status)
			}
			return nil
		}
		time.Sleep(25 * time.Millisecond)
	}
	return errors.New("service stop timed out")
}

func Remove(dir string) error {
	dir = filepath.Clean(dir)
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("expected a service directory: %q", dir)
	}
	s, err := Inspect(dir)
	if err != nil {
		return err
	}
	if s.Status == "running" {
		return errors.New("service is running")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		switch entry.Name() {
		case "lxnt.json", "owner", "stdout", "stderr", "address", "result.json", "result.tmp":
			if entry.Type().IsRegular() {
				continue
			}
		}
		return fmt.Errorf("unexpected service entry %q", entry.Name())
	}
	for _, name := range []string{"stdout", "stderr", "address", "result.json", "result.tmp", "owner", "lxnt.json"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return os.Remove(dir)
}
