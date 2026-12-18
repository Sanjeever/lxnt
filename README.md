# LXNT

[简体中文](README.zh-CN.md)

LXNT (Linux on Windows NT) aims to run unmodified Linux x86-64 binaries and OCI container images on Windows without WSL, a virtual machine, or a Linux kernel. Go will implement the Linux ABI and most of the runtime.

The long-term goal is a Windows-native alternative to Docker Desktop that can run existing Docker CLI and Compose workflows.

**Phase 8 in progress.** [Linux and Windows CI](https://github.com/Sanjeever/lxnt/actions/runs/50254931883) verified [two Redis services](#run-the-two-service-compose-example) with Docker CLI 27.5.1 and Compose 2.40.1, cold and warm [external BuildKit exports](docs/testing.md#buildkit) and the [portable CLI](docs/testing.md#portable-cli). Use trusted programs only. LXNT has [no sandbox](docs/security.md). See [progress](PROGRESS.md).

## Run the reference

On Windows x64 with Git and Go 1.23.12 or later, run the [local checks](docs/testing.md) in PowerShell. The repository includes the Linux fixtures. Use `-Quick` for unit tests or `-Full` to include BusyBox, Alpine, Docker CLI and Compose. Add `-Portable` to produce `.tmp/lxnt-windows-amd64.zip`. Extract it to a new directory, run `lxnt.exe` directly and remove the directory after use.

```powershell
.\verify.ps1
Expand-Archive test/reference/elf.zip .tmp/example -Force
.\.tmp\lxnt.exe exec .tmp/example/hello
$LASTEXITCODE
```

The experimental `--interpreter <path>` option supplies an interpreter for a position-independent executable with PT_INTERP. See [progress](PROGRESS.md) for verified cases.

Use `--file <path>` before the ELF path to copy a regular file into the empty guest root under its basename. Snapshots are read-only and limited to 16 MiB total. The guest can create another 16 MiB of files in memory. Up to 256 names fit in the root, including imports. Child processes share these files. They disappear when the invocation ends.

Arguments following the ELF path are passed to the guest in order. Expect `LXNT` on stdout, `ok` on stderr and exit status 42. Host failures return 125 with a diagnostic on stderr. Set `LXNT_DIAGNOSTICS` to a new file path to keep diagnostics separate, including when a guest exits with 125.

The [Phase 0 plan](docs/phase-0.md) defines the fixture and acceptance criteria.

Use `--executable <path>` to import a trusted program for guest `execve` under its basename. It shares the snapshot limits with `--file`. Guest paths never trigger host file lookup.

The process tree shares a default budget of one million instructions. Set `exec --instructions <count>` to choose a budget from 1 through 100,000,000 for a trusted workload.

## Serve one loopback connection

After `.\verify.ps1 -Full`, run the pinned BusyBox HTTP server in inetd mode. The CLI prints a loopback address. Open `http://<address>/README.md` within 30 seconds. One connection uses guest stdin and stdout. Any local process can connect first, so serve public data only.

```powershell
.\.tmp\lxnt.exe exec --listen 0 --file README.md .tmp/guests/busybox httpd -i -h .
```

## Publish a guest listener

Use `exec --publish 0:16379` to map guest port 16379 to a free host port on 127.0.0.1. The CLI reports the address on the diagnostic stream when the guest listens. Use a controlled host and disposable data. Other local clients can connect. The [Redis check](docs/testing.md#alpine-user-space) verifies a write, read, shutdown and port reuse.

## Run the local OCI example

After extracting the reference above, run this trusted two-layer Linux amd64 image. Each invocation prints `OK` and exits 28. See [layout limits](docs/architecture.md#local-oci-images).

```powershell
.\.tmp\lxnt.exe run --digest sha256:d68a82180f2cba5d3c92c67a16555defb24a863cca4e54450855f44f6c5676b1 .tmp/example/image
$LASTEXITCODE
```

Full verification creates a pinned Redis 7.2.11 OCI layout locally. The following command publishes one loopback port and disables persistence. Use the address printed on the diagnostic stream with a local Redis client. End the session with `SHUTDOWN NOSAVE`.

```powershell
.\.tmp\lxnt.exe run --instructions 20000000 --publish 0:16379 --digest sha256:3803408132f8826fc04620c149ce6c42fb228f6a35f50d4c203278adba84ce89 .tmp/guests/redis-oci
```

Use `run --bind <path>` for a trusted regular file or a flat directory of regular files. LXNT opens the files at startup and exposes their basenames read-only in the guest root. In-place edits are visible. Restart to pick up new names. The mount shares the image's 16 MiB and 256-name limits. Duplicate names, links, subdirectories, execution and memory mapping of mounted files are unsupported.

Add `--volume .tmp/data` to persist files created in the guest root across runs. Use a new directory on first use and reuse the same path on subsequent runs. Each volume allows one writer and holds up to 16 MiB. Guest exits, including nonzero exits, save changes. A successful guest `fsync` or `fdatasync` saves the entire volume. Host cancellation and execution faults discard changes since the last save. Removing a service leaves its [volume](docs/architecture.md#local-oci-images) intact.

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

Saved stdout and stderr share a 16 MiB budget. Set `--log-limit <bytes>` with `--state` to choose a positive limit. A write chunk that would exceed the budget stops execution with status 125. Earlier chunks remain available through `logs`. Use `inspect` to see both the instruction and log budgets and any execution error.

## Check a Docker context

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

Wait for both ready messages before querying ports. Each service gets a separate loopback port. Other local processes can access these unauthenticated Redis instances. Guest DNS and cross-container traffic are unsupported. Stop the API with Ctrl+C. See [session limits](docs/security.md#local-docker-api).

## Coding agent prompts

Open the repository root in your coding agent and copy a prompt below. The [development guide](docs/development.md) explains how to resume from a fresh session.

**Contribute one change**

```text
Read AGENTS.md and PROGRESS.md. Pick one unblocked behavior from the
current milestone. Work on a contribution branch, add a focused test,
implement the change and verify it. Summarize the diff, evidence and
remaining gaps for a pull request. Leave publishing to me.
```

**Continue across phases · authorized maintainers**

```text
Continue LXNT autonomously. Read AGENTS.md and PROGRESS.md, reconcile
them with the code and CI, then follow the roadmap. Verify each change
locally, review it and commit. Update progress, push batches to
Sanjeever/lxnt main and track CI asynchronously. Prioritize failures.
Advance when phase criteria pass. If blocked,
continue independent work and report any decision still needed.
```

For subsequent sessions in Codex clients with Goals, use this shortcut.

```text
/goal Continue LXNT under AGENTS.md from PROGRESS.md. Verify locally, commit each change, push batches to main and track CI asynchronously.
```

<details>
<summary>Check progress, review the implementation or optimize performance</summary>

**Progress check**

```text
Read PROGRESS.md, recent commits and the relevant CI runs. Without
editing files, tell me what works on Windows, what has only run on
Linux, and which missing behavior most limits the next workload.
```

**Review and fix**

```text
Review the current milestone against its acceptance criteria and the
Linux ABI. Look for counterexamples in error handling, memory bounds
and resource lifetime. Reproduce confirmed defects, fix them and add
regression tests. Report the evidence and any untested paths.
```

**Performance investigation**

```text
Choose a working workload from PROGRESS.md. Measure a baseline using
docs/performance.md, locate the main cost and test one improvement.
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
| What comes after the first ELF? | [Roadmap](docs/roadmap.md) |

For work in this repository, read [AGENTS.md](AGENTS.md).

## Acknowledgments

Thank you to the teams who explored different ways to run Linux programs and shared their work.

- [Foreign Linux](https://github.com/wishstudio/flinux) demonstrated how dynamic binary translation and syscall emulation can run Linux binaries in Windows user space.
- [gVisor](https://github.com/google/gvisor) inspired the separation between a Go implementation of Linux semantics and the platform that executes guest code.
- The [WSL 1 team](https://learn.microsoft.com/en-us/previous-versions/windows/desktop/cmdline/wsl-architectural-overview) documented how Windows NT handles Linux system calls, including the challenges of implementing `fork`.
- [Go x86asm](https://pkg.go.dev/golang.org/x/arch/x86/x86asm) decodes instructions for the first interpreter.

## License

[MIT](LICENSE)
