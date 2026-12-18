package runner

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func dockerClient(t *testing.T, cli, state string) func(...string) *exec.Cmd {
	return apiClient(t, cli, "tcp://127.0.0.1:", "--listen", "0", "--state", state)
}

func apiClient(t *testing.T, cli, prefix string, args ...string) func(...string) *exec.Cmd {
	t.Helper()
	docker := os.Getenv("LXNT_DOCKER")
	if docker == "" {
		t.Fatal("LXNT_DOCKER is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	server := exec.CommandContext(ctx, cli, append([]string{"api"}, args...)...)
	server.Env = append(os.Environ(), "LXNT_DIAGNOSTICS=")
	var diag bytes.Buffer
	server.Stderr = &diag
	stdout, err := server.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	var endpoint string
	t.Cleanup(func() {
		cancel()
		server.Wait()
		if diag.Len() != 0 {
			t.Errorf("API diagnostics: %s", diag.String())
		}
		if strings.HasPrefix(endpoint, "tcp://127.0.0.1:") {
			ln, err := net.Listen("tcp4", strings.TrimPrefix(endpoint, "tcp://"))
			if err != nil {
				t.Fatal(err)
			}
			ln.Close()
		}
	})
	line, err := bufio.NewReader(stdout).ReadString('\n')
	endpoint = strings.TrimSpace(line)
	if err != nil || !strings.HasPrefix(endpoint, prefix) {
		t.Fatalf("API address %q: %v", line, err)
	}
	config := t.TempDir()
	compose := os.Getenv("LXNT_COMPOSE")
	if compose == "" {
		t.Fatal("LXNT_COMPOSE is required")
	}
	data, err := json.Marshal(map[string][]string{"cliPluginsExtraDirs": {filepath.Dir(compose)}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "config.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	command := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, docker, append([]string{"--config", config}, args...)...)
		cmd.Env = append(os.Environ(), "DOCKER_CONFIG="+config, "DOCKER_HOST=", "DOCKER_CONTEXT=", "DOCKER_API_VERSION=", "DOCKER_TLS_VERIFY=", "DOCKER_TLS=", "DOCKER_CERT_PATH=")
		return cmd
	}
	client := func(args ...string) (string, error) {
		b, err := command(args...).CombinedOutput()
		return strings.TrimSpace(string(b)), err
	}
	if out, err := client("context", "create", "lxnt", "--docker", "host="+endpoint); err != nil {
		t.Fatalf("create: %s %v", out, err)
	}
	if out, err := client("context", "use", "lxnt"); err != nil {
		t.Fatalf("use: %s %v", out, err)
	}
	if out, err := client("context", "show"); err != nil || out != "lxnt" {
		t.Fatalf("show: %s %v", out, err)
	}
	return command
}

func checkDocker(t *testing.T, cli string) {
	state := filepath.Join(t.TempDir(), "demo")
	dir, layout := os.Getenv("LXNT_REFERENCE"), t.TempDir()
	pin := testLayout(t, layout, dir, []string{"hello"}, nil)
	start := func() serviceInfo {
		out, errout, status, log := runCLI(t, cli, input("hello"), "run", "--state", state, "--digest", pin, layout)
		checkOutput(t, dir, "hello", out, errout, status)
		if len(log) != 0 {
			t.Fatalf("guest diagnostics: %s", log)
		}
		return inspectCLI(t, cli, state)
	}
	s := start()
	t.Run("session", func(t *testing.T) {
		root, digest := redisLayout(t, os.Getenv("LXNT_GUESTS"))
		ref := "lxnt/redis@" + digest
		stdout, stderr, code, diag := runCLI(t, cli, bytes.NewReader(nil), "api", "--pipe", "--image", ref, layout)
		if code != 125 || len(stdout)+len(stderr) != 0 || !bytes.Contains(diag, []byte("not found in OCI index")) {
			t.Fatalf("mismatched manifest: %d %q %q %s", code, stdout, stderr, diag)
		}
		command := apiClient(t, cli, "npipe:////./pipe/lxnt-", "--pipe", "--image", ref, root)
		const imageID = "sha256:37de567c7633eaedcaad09a72c566d3b33212cdadafa85441c41118b921f2e30"
		images := func(count string) {
			t.Helper()
			out, err := command("image", "ls", "--no-trunc", "--digests", "--filter", "dangling=false",
				"--format", "{{.ID}} {{.Repository}}@{{.Digest}} {{.Containers}}").CombinedOutput()
			if err != nil || strings.TrimSpace(string(out)) != imageID+" "+ref+" "+count {
				t.Fatalf("image list: %s %v", out, err)
			}
		}
		images("0")
		for _, key := range []string{ref, imageID} {
			format := "{{.Id}} {{index .RepoDigests 0}} {{.Os}}/{{.Architecture}} {{index .Config.Entrypoint 0}} {{.Size}}"
			out, err := command("image", "inspect", "--format", format, key).CombinedOutput()
			if err != nil || strings.TrimSpace(string(out)) != imageID+" "+ref+" linux/amd64 ./ld-musl-x86_64.so.1 9082880" {
				t.Fatalf("image inspect: %s %v", out, err)
			}
		}
		if out, err := command("image", "inspect", "other@"+digest).CombinedOutput(); err == nil {
			t.Fatalf("exposed image through another name: %s", out)
		}
		project := filepath.Join("..", "..", "test", "compose.yaml")
		out, err := command("compose", "-f", project, "create", "--no-build", "--pull", "never").CombinedOutput()
		if err != nil {
			t.Fatalf("Compose create: %s %v", out, err)
		}
		images("2")
		out, err = command("compose", "-f", project, "ps", "--all", "--services").CombinedOutput()
		names := strings.Fields(string(out))
		slices.Sort(names)
		if err != nil || !slices.Equal(names, []string{"cache", "queue"}) {
			t.Fatalf("Compose services: %s %v", out, err)
		}
		for _, name := range []string{"cache", "queue"} {
			format := "{{.State.Status}} {{.Image}} {{index .Config.Labels \"com.docker.compose.service\"}}"
			out, err = command("container", "inspect", "--format", format, "lxnt-demo-"+name+"-1").CombinedOutput()
			if err != nil || strings.TrimSpace(string(out)) != "created "+imageID+" "+name {
				t.Fatalf("created container: %s %v", out, err)
			}
		}
		out, err = command("network", "ls", "--filter", "label=com.docker.compose.project=lxnt-demo", "--format", "{{.Name}} {{.Driver}}").CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != "lxnt-demo_default lxnt" {
			t.Fatalf("project network: %s %v", out, err)
		}
		out, err = command("compose", "-f", project, "up", "--no-build", "--pull", "never", "--detach").CombinedOutput()
		if err != nil {
			t.Fatalf("Compose up: %s %v", out, err)
		}
		deadline := time.Now().Add(15 * time.Second)
		address := make(map[string]string)
		for _, name := range []string{"cache", "queue"} {
			for {
				out, err = command("compose", "-f", project, "logs", "--no-color", name).CombinedOutput()
				if err != nil || time.Now().After(deadline) {
					t.Fatalf("Compose logs %s: %s %v", name, out, err)
				}
				if bytes.Contains(out, []byte("Ready to accept connections")) {
					break
				}
				time.Sleep(250 * time.Millisecond)
			}
			out, err = command("compose", "-f", project, "port", name, "16379").CombinedOutput()
			addr := strings.TrimSpace(string(out))
			if err != nil || !strings.HasPrefix(addr, "127.0.0.1:") {
				t.Fatalf("Compose port %s: %s %v", name, out, err)
			}
			address[name] = addr
			redisExchange(t, addr, "SET lxnt-key "+name, "+OK\r\n")
		}
		if address["cache"] == address["queue"] {
			t.Fatalf("shared Redis endpoint: %v", address)
		}
		for name, addr := range address {
			redisExchange(t, addr, "GET lxnt-key", "$5\r\n"+name+"\r\n")
		}
		out, err = command("compose", "-f", project, "ps", "--services").CombinedOutput()
		names = strings.Fields(string(out))
		slices.Sort(names)
		if err != nil || !slices.Equal(names, []string{"cache", "queue"}) {
			t.Fatalf("running services: %s %v", out, err)
		}
		out, err = command("info", "--format", "{{.Containers}} {{.ContainersRunning}} {{.ContainersStopped}} {{.Images}}").CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != "2 2 0 1" {
			t.Fatalf("session info: %s %v", out, err)
		}
		if out, err := command("rm", "lxnt-demo-cache-1").CombinedOutput(); err == nil || !bytes.Contains(out, []byte("stop the container")) {
			t.Fatalf("removed a running service: %s %v", out, err)
		}
		wait := command("wait", "lxnt-demo-cache-1", "lxnt-demo-queue-1")
		var statuses, waitErrors bytes.Buffer
		wait.Stdout, wait.Stderr = &statuses, &waitErrors
		if err := wait.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if wait.ProcessState == nil {
				wait.Process.Kill()
				wait.Wait()
			}
		})
		out, err = command("compose", "-f", project, "stop", "cache").CombinedOutput()
		if err != nil {
			t.Fatalf("Compose stop: %s %v", out, err)
		}
		out, err = command("container", "inspect", "--format", "{{.State.Status}} {{.State.ExitCode}}", "lxnt-demo-cache-1").CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != "exited 137" {
			t.Fatalf("stopped container: %s %v", out, err)
		}
		out, err = command("logs", "lxnt-demo-cache-1").CombinedOutput()
		if err != nil || !bytes.Contains(out, []byte("Ready to accept connections")) {
			t.Fatalf("saved logs: %s %v", out, err)
		}
		out, err = command("ps", "--format", "{{.Names}}").CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != "lxnt-demo-queue-1" {
			t.Fatalf("remaining service: %s %v", out, err)
		}
		redisExchange(t, address["queue"], "GET lxnt-key", "$5\r\nqueue\r\n")
		checkFollowLogs(t, command, address["queue"])
		if err := wait.Wait(); err != nil || statuses.String() != "137\n0\n" || waitErrors.Len() != 0 {
			t.Fatalf("Docker wait: stdout %q stderr %q %v", statuses.String(), waitErrors.String(), err)
		}
		out, err = command("compose", "-f", project, "down").CombinedOutput()
		if err != nil {
			t.Fatalf("Compose down: %s %v", out, err)
		}
		checkComposeEvents(t, command, ref, project)
		out, err = command("network", "ls", "-q").CombinedOutput()
		if err != nil || len(out) != 0 {
			t.Fatalf("remaining networks: %s %v", out, err)
		}
		out, err = command("ps", "-aq").CombinedOutput()
		if err != nil || len(out) != 0 {
			t.Fatalf("remaining containers: %s %v", out, err)
		}
		for _, addr := range address {
			ln, err := net.Listen("tcp4", addr)
			if err != nil {
				t.Fatalf("rebind %s: %v", addr, err)
			}
			ln.Close()
		}
	})
	t.Run("mounted", func(t *testing.T) {
		parent := t.TempDir()
		state := filepath.Join(parent, "mounted")
		out, errout, status, log := runCLI(t, cli, input("hello"), "run", "--state", state,
			"--bind", filepath.Join(dir, "sample.bin"),
			"--volume", filepath.Join(parent, "data"), "--digest", pin, layout)
		checkOutput(t, dir, "hello", out, errout, status)
		if len(log) != 0 {
			t.Fatalf("guest diagnostics: %s", log)
		}
		command := apiClient(t, cli, "npipe:////./pipe/lxnt-", "--pipe", "--state", state)
		format := "{{range .Mounts}}{{.Type}}:{{.Source}}:{{.Destination}}:{{.Mode}}:{{.RW}} {{end}}"
		result, err := command("container", "inspect", "--format", format, "mounted").CombinedOutput()
		if err != nil || strings.TrimSpace(string(result)) != "bind::/sample.bin:ro:false volume::/:rw:true" {
			t.Fatalf("mounted inspect: %s %v", result, err)
		}
	})
	t.Run("pipe", func(t *testing.T) {
		command := apiClient(t, cli, "npipe:////./pipe/lxnt-", "--pipe", "--state", state)
		if out, err := command("image", "ls", "-aq", "--filter", "dangling=false").CombinedOutput(); err != nil || len(out) != 0 {
			t.Fatalf("foreground image list: %s %v", out, err)
		}
		out, err := command("container", "inspect", "--format", "{{.Id}} {{json .Mounts}}", s.ID).CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != s.ID+" []" {
			t.Fatalf("pipe inspect: %s %v", out, err)
		}
		out, err = command("info", "--format", "{{.OperatingSystem}} {{.OSType}} {{.Containers}} {{.ContainersStopped}}").CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != "LXNT linux 1 1" {
			t.Fatalf("pipe info: %s %v", out, err)
		}
		out, err = command("compose", "-f", filepath.Join("..", "..", "test", "compose.yaml"), "ps", "--all", "--quiet").CombinedOutput()
		if err != nil || len(out) != 0 {
			t.Fatalf("pipe Compose ps: %s %v", out, err)
		}
	})
	command := dockerClient(t, cli, state)
	client := func(args ...string) (string, error) {
		b, err := command(args...).CombinedOutput()
		return strings.TrimSpace(string(b)), err
	}
	format := "{{.Client.Version}} {{.Server.Platform.Name}} {{.Server.APIVersion}} {{.Server.Os}}/{{.Server.Arch}}"
	if out, err := client("version", "--format", format); err != nil || out != "27.5.1 LXNT 1.47 linux/amd64" {
		t.Fatalf("version: %s %v", out, err)
	}
	if out, err := client("network", "ls", "-q", "--filter", "name=demo_default"); err != nil || out != "" {
		t.Fatalf("named networks: %s %v", out, err)
	}
	if out, err := client("network", "inspect", "demo_default"); err == nil || !strings.Contains(out, "network demo_default not found") {
		t.Fatalf("missing network: %s %v", out, err)
	}
	t.Run("compose", func(t *testing.T) {
		if out, err := client("compose", "version", "--short"); err != nil || out != "2.40.1" {
			t.Fatalf("Compose version: %s %v", out, err)
		}
		project := filepath.Join("..", "..", "test", "compose.yaml")
		var config struct {
			Services map[string]struct{ Image string }
		}
		out, err := client("compose", "-f", project, "config", "--format", "json")
		if err != nil || json.Unmarshal([]byte(out), &config) != nil || len(config.Services) != 2 ||
			config.Services["cache"].Image != "lxnt/redis@"+redisPin || config.Services["queue"].Image != "lxnt/redis@"+redisPin {
			t.Fatalf("Compose project: %s %v", out, err)
		}
		if out, err := client("compose", "-f", project, "ps", "--all", "--quiet"); err != nil || out != "" {
			t.Fatalf("Compose ps: %s %v", out, err)
		}
		out, err = client("compose", "-f", project, "up", "--no-build", "--pull", "never", "--detach")
		if err == nil || !strings.Contains(out, "POST /v1.47/networks/create") {
			t.Fatalf("read-only Compose up: %s %v", out, err)
		}
	})
	if out, err := client("ps", "-q"); err != nil || out != "" {
		t.Fatalf("running services: %s %v", out, err)
	}
	if out, err := client("ps", "-a", "--no-trunc", "--format", "{{.ID}} {{.Names}} {{.State}}"); err != nil || out != s.ID+" demo exited" {
		t.Fatalf("all services: %s %v", out, err)
	}
	if out, err := client("ps", "-aq", "--filter", "label=com.docker.compose.project=other"); err != nil || out != "" {
		t.Fatalf("label filter: %s %v", out, err)
	}
	if out, err := client("ps", "-a", "--filter", "name=demo"); err == nil || !strings.Contains(out, "unsupported container filter") {
		t.Fatalf("unsupported filter: %s %v", out, err)
	}
	if len(s.ID) != 64 || !strings.HasPrefix(s.ImageID, "sha256:") || s.ImageID == pin {
		t.Fatalf("service identities: %+v", s)
	}
	format = "{{.Name}} {{.Config.Image}} {{.Image}} {{.State.Status}} {{.State.Running}} {{.State.ExitCode}}"
	for _, name := range []string{"demo", s.ID} {
		out, err := client("container", "inspect", "--format", format, name)
		if err != nil || out != "/demo "+pin+" "+s.ImageID+" exited false 42" {
			t.Fatalf("inspect %s: %s %v", name, out, err)
		}
	}
	if out, err := client("container", "inspect", "unknown"); err == nil {
		t.Fatalf("inspected an unknown container: %s", out)
	}
	logs := command("logs", "demo")
	var out, errout bytes.Buffer
	logs.Stdout, logs.Stderr = &out, &errout
	if err := logs.Run(); err != nil || out.String() != "LXNT\n" || errout.String() != "ok\n" {
		t.Fatalf("docker logs: stdout %q stderr %q %v", out.Bytes(), errout.Bytes(), err)
	}
	if out, err := client("logs", "--tail", "1", "demo"); err == nil || !strings.Contains(out, "tail=all") {
		t.Fatalf("unsupported tail: %s %v", out, err)
	}
	if out, err := client("logs", "--follow", "demo"); err == nil || !strings.Contains(out, "follow requires an image session") {
		t.Fatalf("follow on a saved service: %s %v", out, err)
	}
	controlCLI(t, cli, "rm", state)
	if next := start(); next.ID == s.ID {
		t.Fatal("reused container identity")
	}
	if out, err := client("container", "inspect", "demo"); err == nil {
		t.Fatalf("exposed replacement container: %s", out)
	}
	if out, err := client("info"); err == nil || !strings.Contains(out, "selected container unavailable") {
		t.Fatalf("replacement info: %s %v", out, err)
	}
	if out, err := client("logs", "demo"); err == nil || strings.Contains(out, "LXNT\n") {
		t.Fatalf("exposed replacement logs: %s", out)
	}
}

func checkFollowLogs(t *testing.T, command func(...string) *exec.Cmd, addr string) {
	t.Helper()
	const name = "lxnt-demo-queue-1"
	cmd := command("logs", "--follow", name)
	var stderr, got bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	lines := bufio.NewScanner(io.TeeReader(stdout, &got))
	until := func(text string) {
		t.Helper()
		for lines.Scan() {
			if strings.Contains(lines.Text(), text) {
				return
			}
		}
		t.Fatalf("missing %q in followed logs %q: %v", text, got.Bytes(), lines.Err())
	}
	until("Ready to accept connections")
	// 会话没有持久卷，SAVE 的同步失败会在退出前写入日志。
	redisExchange(t, addr, "SAVE", "-ERR\r\n")
	until("Write error while saving DB")
	redisExchange(t, addr, "SHUTDOWN NOSAVE", "")
	until("ready to exit, bye bye")
	for lines.Scan() {
	}
	if err := cmd.Wait(); err != nil || lines.Err() != nil || stderr.Len() != 0 {
		t.Fatalf("follow: stdout %q stderr %q %v %v", got.Bytes(), stderr.Bytes(), err, lines.Err())
	}
	saved, err := command("logs", name).Output()
	if err != nil || !bytes.Equal(saved, got.Bytes()) {
		t.Fatalf("saved %q followed %q: %v", saved, got.Bytes(), err)
	}
	if out, err := command("logs", "--follow", "--tail", "0", name).CombinedOutput(); err != nil || len(out) != 0 {
		t.Fatalf("new logs after exit: %q %v", out, err)
	}
}

func checkComposeEvents(t *testing.T, command func(...string) *exec.Cmd, ref, project string) {
	t.Helper()
	now := time.Now()
	until := fmt.Sprintf("%d.%09d", now.Unix(), now.Nanosecond())
	out, err := command("events", "--since", "0", "--until", until, "--format", "{{json .}}",
		"--filter", "type=container", "--filter", "type=network", "--filter", "event=create",
		"--filter", "event=start", "--filter", "event=die", "--filter", "event=destroy").CombinedOutput()
	if err != nil {
		t.Fatalf("Docker events: %s %v", out, err)
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	ids := make(map[string]string)
	actions := make(map[string][]string)
	for {
		var e struct {
			Type, Action string
			Actor        struct {
				ID         string
				Attributes map[string]string
			}
		}
		if err := dec.Decode(&e); err == io.EOF {
			break
		} else if err != nil {
			t.Fatalf("Docker event: %s %v", out, err)
		}
		a := e.Actor.Attributes
		name := a["name"]
		if len(e.Actor.ID) != 64 || ids[name] != "" && ids[name] != e.Actor.ID {
			t.Fatalf("event identity: %+v", e)
		}
		ids[name] = e.Actor.ID
		actions[name] = append(actions[name], e.Action)
		if e.Type == "network" && name == "lxnt-demo_default" {
			continue
		}
		exitCode := "137"
		if name == "lxnt-demo-queue-1" {
			exitCode = "0"
		}
		if e.Type != "container" || a["image"] != ref || a["com.docker.compose.project"] != "lxnt-demo" ||
			name != "lxnt-demo-"+a["com.docker.compose.service"]+"-1" || e.Action == "die" && a["exitCode"] != exitCode {
			t.Fatalf("Compose event: %+v", e)
		}
	}
	want := []string{"create", "start", "die", "destroy"}
	if len(actions) != 3 || !slices.Equal(actions["lxnt-demo_default"], []string{"create", "destroy"}) ||
		!slices.Equal(actions["lxnt-demo-cache-1"], want) || !slices.Equal(actions["lxnt-demo-queue-1"], want) {
		t.Fatalf("Compose lifecycle: %v", actions)
	}
	replay := func(name string) []byte {
		t.Helper()
		cmd := command("compose", "-f", project, "-p", name, "events", "--json", "--since", "0", "--until", until, "queue")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		// Compose 2.40.1 将限定时间的事件流正常结束也作为 EOF 错误返回。
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 || strings.TrimSpace(stderr.String()) != "EOF" {
			t.Fatalf("Compose events %s: stdout %s stderr %s %v", name, out, stderr.String(), err)
		}
		return out
	}
	if out := replay("other"); len(out) != 0 {
		t.Fatalf("events from another project: %s", out)
	}
	dec = json.NewDecoder(bytes.NewReader(replay("lxnt-demo")))
	for _, action := range want {
		var e struct {
			ID, Action, Service string
			Attributes          map[string]string
		}
		if err := dec.Decode(&e); err != nil || e.ID != ids["lxnt-demo-queue-1"] || e.Service != "queue" ||
			e.Action != action || action == "die" && e.Attributes["exitCode"] != "0" {
			t.Fatalf("Compose queue event %s: %+v %v", action, e, err)
		}
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		t.Fatalf("expected end of Compose events, got %v", err)
	}
}
