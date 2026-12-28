# LXNT

[简体中文](README.zh-CN.md)

LXNT (Linux on Windows NT) aims to make Windows a first-class platform for Linux containers. The long-term goal is a Windows-native alternative to Docker Desktop that runs existing Linux workloads without WSL, a VM or a Linux kernel.

**Verified on Windows x64** · [Docker CLI 27.5.1](https://github.com/Sanjeever/lxnt/actions/runs/50363693009) pulled and ran pinned official Alpine, Redis and nginx images through LXNT. Compose 2.40.1 started both services on a private network where Alpine reached them by name. See [progress](PROGRESS.md) for the workloads and limits.

In Docker's [PostgreSQL and Adminer Compose project](docs/roadmap.md#existing-projects), the [Windows check](https://github.com/Sanjeever/lxnt/actions/runs/52256593708/job/161600329617) committed a row through Adminer and read it in a new session after `docker compose restart db`. This used explicit resource limits and verified an orderly restart of the same container.

[Linux and Windows CI](https://github.com/Sanjeever/lxnt/actions/runs/50274338294) verified [two Redis services](#run-the-two-service-compose-example) using a project-built image with Docker CLI 27.5.1 and Compose 2.40.1, cold and warm [external BuildKit exports](docs/testing.md#buildkit) and the [portable CLI](docs/testing.md#portable-cli). Use trusted programs only. LXNT has [no sandbox](docs/security.md).

## Run the reference

On Windows x64 with Git and Go 1.23.12 or later, run the [local checks](docs/testing.md) in PowerShell. The repository includes the Linux fixtures. Use `-Quick` for unit tests or `-Full` to include BusyBox, Alpine, Docker CLI and Compose. Add `-Portable` to produce `.tmp/lxnt-windows-amd64.zip`. Extract it to a new directory, run `lxnt.exe` directly and remove the directory after use.

```powershell
.\verify.ps1
Expand-Archive test/reference/elf.zip .tmp/example -Force
.\.tmp\lxnt.exe exec .tmp/example/hello
$LASTEXITCODE
```

The experimental `--interpreter <path>` option supplies an interpreter for a position-independent executable with PT_INTERP. See [progress](PROGRESS.md) for verified cases.

Use `--file <path>` before the ELF path to copy a regular file into the empty guest root under its basename. Snapshots are read-only and limited to 256 imports and 16 MiB total. The guest can create another 16 MiB of files in memory. Up to 4096 names fit in the root, including imports. Child processes share these files. They disappear when the invocation ends.

Arguments following the ELF path are passed to the guest in order. Expect `LXNT` on stdout, `ok` on stderr and exit status 42. Host failures return 125 with a diagnostic on stderr. Set `LXNT_DIAGNOSTICS` to a new file path to keep diagnostics separate, including when a guest exits with 125.

The [Phase 0 plan](docs/phase-0.md) defines the fixture and acceptance criteria.

Use `--executable <path>` to import a trusted program for guest `execve` under its basename. It shares the snapshot limits with `--file`. Guest paths never trigger host file lookup.

The process tree shares a default budget of one million instructions for `exec` and two million for `run`. Both commands accept `--instructions <count>` from 1 through 100,000,000 for a trusted workload.

## Serve one loopback connection

After `.\verify.ps1 -Full`, run the pinned BusyBox HTTP server in inetd mode. The CLI prints a loopback address. Open `http://<address>/README.md` within 30 seconds. One connection uses guest stdin and stdout. Any local process can connect first, so serve public data only.

```powershell
.\.tmp\lxnt.exe exec --listen 0 --file README.md .tmp/guests/busybox httpd -i -h .
```

## Publish a guest listener

Use `exec --publish 0:16379` to map guest port 16379 to a free host port on 127.0.0.1. The CLI reports the address on the diagnostic stream when the guest listens. Use a controlled host and disposable data. Other local clients can connect. The [Redis check](docs/testing.md#alpine-user-space) verifies a write, read, shutdown and port reuse.

## Run the local OCI example

`run` defaults to guest 1000:1000. Use `--image-user` to follow the image user for trusted layouts. An empty user, `0` or `0:0` selects guest 0:0. Both `1000` and `1000:1000` select 1000:1000. For a bare username, LXNT resolves the UID, primary GID and supplementary groups from the merged image's `/etc/passwd` and `/etc/group`. Both must be regular files of at most 1 MiB each. This affects guest permission checks. Host privileges and read-only snapshots stay unchanged.

After extracting the reference above, run this trusted two-layer Linux amd64 image. Each invocation prints `OK` and exits 28. See [layout limits](docs/architecture.md#local-oci-images).

```powershell
.\.tmp\lxnt.exe run --digest sha256:d68a82180f2cba5d3c92c67a16555defb24a863cca4e54450855f44f6c5676b1 .tmp/example/image
$LASTEXITCODE
```

Full verification creates a pinned Redis 7.2.11 OCI layout locally. The following command publishes one loopback port and disables persistence. Use the address printed on the diagnostic stream with a local Redis client. End the session with `SHUTDOWN NOSAVE`.

```powershell
.\.tmp\lxnt.exe run --instructions 20000000 --publish 0:16379 --digest sha256:3803408132f8826fc04620c149ce6c42fb228f6a35f50d4c203278adba84ce89 .tmp/guests/redis-oci
```

Use `run --bind <path>` for a trusted regular file or a flat directory of regular files. By default LXNT exposes their basenames read-only in the guest root, rejects duplicate names and shares a combined limit of 16 MiB and 256 names with the image.

Add `--bind-target /absolute/guest/path` to cover an existing non-executable image file with one read-only host file up to 16 MiB. The image keeps its own limits. Both modes reflect in-place edits and reject links, execution and memory mapping of mounted files.

Add `--volume .tmp/data` to persist files and subdirectories in the image's declared volume directory, or direct files in the guest root if none is declared. Use a new directory on first use and reuse the same path on subsequent runs. Each volume allows one writer and holds up to 256 entries with 16 MiB of file data. Guest exits, including nonzero exits, save changes. A successful guest `fsync` or `fdatasync` saves the entire volume. Host cancellation and execution faults discard changes since the last save. Removing a service leaves its [volume](docs/architecture.md#local-oci-images) intact.

To keep a Redis snapshot, add `--volume .tmp/redis-data` after `run` in the Redis example. Send `SET lxnt-key saved`, `SAVE` and `SHUTDOWN NOSAVE`. Run the same command with the same volume, reconnect to the newly printed address and send `GET lxnt-key`. The [restart test](docs/testing.md#alpine-user-space) checks that the last explicit save wins. Automatic snapshots and AOF are disabled.

## Manage a foreground service

Add `--state .tmp/redis` immediately after `run` in the Redis example. Choose a new directory under a trusted, private parent. Keep that terminal open. In a second terminal at the repository root, run the following commands.

```powershell
.\.tmp\lxnt.exe inspect .tmp/redis
.\.tmp\lxnt.exe logs .tmp/redis
.\.tmp\lxnt.exe stop .tmp/redis
.\.tmp\lxnt.exe inspect .tmp/redis
.\.tmp\lxnt.exe rm .tmp/redis
```

The foreground process owns the guest and the port. Guest stdin is empty. Logs retain stdout and stderr separately on disk until removal. `stop` cancels execution and waits for cleanup. The foreground CLI returns 137 with state `stopped`. For an application shutdown use `SHUTDOWN NOSAVE` instead. A normal guest exit records `exited` and its exit code. No daemon remains.

For a service with a guest signal handler, `lxnt signal HUP <state-dir>` or `lxnt signal QUIT <state-dir>` queues a request for guest PID 1. Check the service logs and exit status for the application result.

Saved stdout and stderr share a 16 MiB budget. Set `--log-limit <bytes>` with `--state` to choose a positive limit. A write chunk that would exceed the budget stops execution with status 125. Earlier chunks remain available through `logs`. Use `inspect` to see both the instruction and log budgets and any execution error.

## Check a Docker context

To start from an empty store, run `lxnt api --pipe --allow-pull docker.io/library/<name>@sha256:<digest> ...` with trusted linux/amd64 manifests. Point Docker CLI at the printed endpoint and use the same references with `docker pull` and `docker run`. The session keeps verified images in memory until exit. The [official image check](docs/testing.md#docker-cli) includes Redis recovery, nginx reload, a read-only page and Compose teardown.

On Windows, run `.\.tmp\lxnt.exe api --pipe` for a random named pipe restricted to your account. Use the printed `npipe:////./pipe/lxnt-...` address as the context host. Add `--state .tmp/redis` to select a service. Close the context when the foreground process exits.

To make a verified local image available for inspection, run `lxnt api --pipe --image <name>@sha256:<hash> <layout>`. List it with `docker --context lxnt image ls --digests`. Use the same reference or the config digest with `docker --context lxnt image inspect`. The API loads the local layout before printing the endpoint. The name is a session alias. No registry is contacted.

Start `.\.tmp\lxnt.exe api --listen 0` in the foreground. Pass the printed `tcp://127.0.0.1:<port>` address to `docker context create lxnt --docker host=<address>` in another terminal. Run `docker --context lxnt version`. Press Ctrl+C in the first terminal to close the endpoint and use `docker context rm lxnt` to remove the test context.

Use `api --listen 0 --state .tmp/redis` to expose one service to `docker --context lxnt ps -a`, `docker --context lxnt container inspect redis` and `docker --context lxnt logs redis`. The name is the state directory's basename. The endpoint stays bound to the selected container ID even if the directory is reused. The [verified subset](docs/testing.md#docker-cli) covers ping, version, listing, label filters, selected inspect fields and snapshot logs with Docker CLI 27.5.1. Other API requests fail. The loopback endpoint has no authentication. Use a controlled host and non-sensitive data.

## Run the two-service Compose example

After `.\verify.ps1 -Full`, start a session from the repository root.

```powershell
$ref = 'lxnt/redis@sha256:3803408132f8826fc04620c149ce6c42fb228f6a35f50d4c203278adba84ce89'
.\.tmp\lxnt.exe api --pipe --image $ref .tmp/guests/redis-oci
```

In another terminal with Docker CLI 27.5.1 and Compose 2.40.1, replace `<endpoint>` with the printed pipe address.

```powershell
docker context create lxnt --docker 'host=<endpoint>'
docker --context lxnt compose -f test/compose.yaml up --no-build --pull never --detach
docker --context lxnt compose -f test/compose.yaml logs
docker --context lxnt compose -f test/compose.yaml port cache 16379
docker --context lxnt compose -f test/compose.yaml port queue 16379
docker --context lxnt compose -f test/compose.yaml down
docker context rm lxnt
```

Wait for both ready messages before querying ports. Each service gets a separate loopback port. Other local processes can access these unauthenticated Redis instances. This preloaded example uses host-side discovery. The [official Compose project](test/official-compose.yaml) uses private connections and a snapshot of service names in each guest's `/etc/hosts`. Stop the API with Ctrl+C. See [session limits](docs/security.md#local-docker-api).

## Coding agent prompts

**Daily development for authorized maintainers**

Open the repository root on Windows x64 or macOS and start one Codex session with this goal. The lead agent [coordinates parallel work](docs/development.md#parallel-work), selects the [local checks](docs/testing.md) and follows the Windows and Linux jobs. On macOS, configure Git push access and authenticate `gh` for Actions once.

```text
/goal Follow AGENTS.md to independently verify and pursue the first unmet LXNT roadmap check. Delegate independent work to subagents when useful, isolate parallel edits in Git worktrees and verify the integrated result. Commit verified changes, push to main and follow CI.
```

**Independent review · read only**

```text
Read AGENTS.md, the vision and roadmap. Independently identify the first
unmet check from recent diffs, test inputs, assertions and run logs.
Cross-check PROGRESS.md. Flag drift, weakened checks and unsupported
claims. Cite evidence, distinguish hypotheses and give the next concrete
action and why. Do not edit, commit or push.
```

**Contribute one change**

```text
Follow AGENTS.md. Pick one necessary change for the first unmet roadmap
check. Work on a contribution branch, add a focused test,
implement the change and verify it. Summarize the diff, evidence and
remaining gaps for a pull request. Leave publishing to me.
```

<details>
<summary>Review and fix the implementation or investigate a performance blocker</summary>

**Review and fix**

```text
Review the current milestone against its acceptance criteria and the
Linux ABI. Look for counterexamples in error handling, memory bounds
and resource lifetime. Reproduce confirmed defects, fix them and add
regression tests. Report the evidence and any untested paths.
```

**Performance investigation**

```text
Verify that performance blocks the current roadmap check. If it does,
measure a baseline using docs/performance.md and test one improvement.
Compare under the same conditions and rerun correctness checks. Keep
only a demonstrated improvement. Report the results and tradeoffs.
```

</details>

## Project guide

| Question | Document |
| --- | --- |
| Which workloads should LXNT support? | [Vision](docs/vision.md) |
| How does a Linux request reach Windows? | [Architecture](docs/architecture.md) |
| How will guest instructions execute? | [Execution backends](docs/execution-backends.md) |
| What must a syscall preserve? | [Linux ABI](docs/linux-abi.md) |
| How will we check compatibility? | [Testing](docs/testing.md) · [Compatibility](docs/compatibility.md) |
| What will we measure? | [Performance](docs/performance.md) |
| What can we trust? | [Security](docs/security.md) |
| Which workloads come next? | [Roadmap](docs/roadmap.md) |

For work in this repository, read [AGENTS.md](AGENTS.md).

## Acknowledgments

Thank you to the teams who explored different ways to run Linux programs and shared their work.

- [Foreign Linux](https://github.com/wishstudio/flinux) demonstrated how dynamic binary translation and syscall emulation can run Linux binaries in Windows user space.
- [gVisor](https://github.com/google/gvisor) inspired the separation between a Go implementation of Linux semantics and the platform that executes guest code.
- The [WSL 1 team](https://learn.microsoft.com/en-us/previous-versions/windows/desktop/cmdline/wsl-architectural-overview) documented how Windows NT handles Linux system calls, including the challenges of implementing `fork`.
- [Go x86asm](https://pkg.go.dev/golang.org/x/arch/x86/x86asm) decodes instructions for the first interpreter.

## License

[MIT](LICENSE)
