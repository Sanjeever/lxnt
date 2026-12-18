# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Current milestone · [Official Alpine image](docs/roadmap.md#official-images) on Windows x64.** Run the default shell from an unchanged `linux/amd64` image and compare its output, exit status and filesystem lifetime with Linux.

| Official image | Load | Original startup | Application check | Cleanup |
| --- | --- | --- | --- | --- |
| `alpine` | Unverified | Unverified | Shell pipeline pending | Fresh root pending |
| `redis:alpine` | Unverified | Unverified | SET/GET pending | Restart with volume pending |
| `nginx:alpine` | Unverified | Unverified | HTTP and reload pending | Graceful stop pending |

## Resume here

The [Alpine tests](test/reference/guests.json) use a minirootfs archive. The [Redis layout](internal/runner/image_test.go) packages four selected ELF files. Neither establishes an official image result. No official manifest is pinned yet. No official-image CI run is pending.

1. On the Linux reference runner, start with `docker buildx imagetools inspect docker.io/library/alpine:3.22`. Record the version and `linux/amd64` **manifest** digest. Capture the [shell check](docs/roadmap.md#official-images) by digest and prepare the unchanged image as an OCI layout for Windows.
2. Build with `.\verify.ps1`. With the layout at `.tmp/alpine-oci` and its manifest digest in `$digest`, run `.\.tmp\lxnt.exe run --digest $digest .tmp/alpine-oci` with the same shell input. Save the first exact diagnostic and add a regression test. Fix the underlying behavior and retry this image.

**Known from inspection.** [Command resolution](internal/oci/process.go) rejects paths such as `/bin/sh`. [Layer assembly](internal/oci/layer.go) rejects directories and links. The first observed failure is still pending.

## Verified

Windows 10.0.26100 x64, Go interpreter. [Main CI at 3a6a1cd](https://github.com/Sanjeever/lxnt/actions/runs/50274338294) passed all six jobs, including 30 ELF fixtures, ten static BusyBox cases, fourteen Alpine cases, Docker CLI, Compose, BuildKit and portable installation.

- **Session reuse.** [Five and eight Compose cycles](docs/performance.md#repeated-compose-sessions) passed locally in two API processes. Container IDs changed, keys started empty, queue logs ended at EOF and both ports could be rebound. In the longer session the handle count stabilized at 207 over the final five cycles and 35 seconds idle.
- **Redis memory and load.** In [five local runs per build](docs/performance.md#idle-redis-memory), median incremental private memory per idle instance fell from 34.97 to 8.29 MiB. [Dynamic mappings](internal/loader/heap_test.go) retain the 64 MiB guest budget. With [two SET/GET clients](docs/performance.md#redis-set-and-get), median peak working set fell from 104.48 to 50.66 MiB at similar median throughput. All ten trials verified distinct values, exit 0 and reuse of both ports.
- **Live logs.** [Docker CLI 27.5.1](docs/testing.md#following-logs) followed the queue over a private pipe. The saved ready message, live SAVE error and shutdown bytes matched the final snapshot. Locally the [Python SDK](docs/testing.md#python-client) reconnected and skipped replay with `tail=0`. Compose followed queue to exit 0. Both streams, disconnect and idle delivery passed HTTP tests. Three local race detection runs passed for `dockerapi` and `service`.
- **Container waits.** [Docker CLI](docs/testing.md#waiting-for-containers) returned 137 and 0 for the Redis pair. The local [Python SDK](docs/testing.md#python-client) waited for queue exit and removal and selected all four events by service label.
- **Session events.** [Container Tools 2.5.3](docs/testing.md#ide-client-library) refreshed both Redis entries on create, start, exit and removal without manual refresh. Docker CLI replayed all ten events. [Stream tests](internal/dockerapi/events_test.go) cover disconnect, idle and slow readers. Locally, [Compose 2.40.1](docs/testing.md#session-events) selected four queue events including Redis exit 0, then reported EOF and exited 1 on bounded replay.
- **Redis snapshots.** The pinned [Windows CLI test](internal/runner/redis_test.go) matched [Linux](https://github.com/Sanjeever/lxnt/actions/runs/50259747539/job/155015171699). After two SAVE calls, an unsaved write and SHUTDOWN NOSAVE, a new process recovered `saved`. A blocked archive replacement returned `-ERR`. The previous snapshot survived host cancellation (137) and service removal. A [local interruption probe](docs/testing.md#interrupted-redis-save) also recovered the previous value after file sync but before rename.
- **Vectored reads.** The [readv fixture](https://github.com/Sanjeever/lxnt/actions/runs/50261277979/job/155020278415) matched Linux for short reads, EOF and errors (exit 36).
- **Editor.** [VS Code 1.151.0 and Container Tools 2.5.3](docs/testing.md#ide-client-library) inspected the two-layer service and pinned Redis image over private pipes. IDs, exit 28, read-only bind and writable volume matched locally.
- **Portable CLI and SDK.** On a [fresh Windows Server 2025 runner](https://github.com/Sanjeever/lxnt/actions/runs/50272363924/job/155059014240) without checkout, Docker CLI read the installed service's IDs, exit 28 and logs over a private pipe with empty PATH. Service removal and uninstall passed. The [standalone executable](docs/testing.md#single-executable) also passed locally. [Python SDK 7.1.0](docs/testing.md#python-client) discovered the Redis pair, network and pinned image.
- **Phase 7.** [Main CI at 8042982](https://github.com/Sanjeever/lxnt/actions/runs/50253103110) and local Windows verification ran both [scratch Dockerfile](test/buildkit/Dockerfile) exports. An [external Linux worker](docs/architecture.md#external-image-builds) used Buildx 0.39.1 and BuildKit 0.35.2. Cold and cached COPY produced the same pinned manifest `6cca8f78…`. Both CLI runs matched hello (exit 42). No native Windows image builder.
- **Phase 6.** [Main CI at cce01ed](https://github.com/Sanjeever/lxnt/actions/runs/50252207673) ran [Compose 2.40.1](test/compose.yaml) over a [private Windows pipe](cmd/lxnt/pipe_windows_test.go). Docker CLI 27.5.1 negotiated API 1.47. The [test](internal/runner/docker_test.go) discovered two Redis endpoints by service name with `compose port`, checked independent values, logs, stop and teardown, and rebound both ports. Starting directly with `up` also passed locally. Redis reduced maxclients to 992 under the 1024-descriptor limit. Discovery is host-side. Guest DNS and cross-container connections remain unsupported.

- **Phase 5.** [Main CI at a34986f](https://github.com/Sanjeever/lxnt/actions/runs/50244618307/attempts/2) verified the foreground service workflow, read-only mounts, volumes, log and instruction limits and cleanup. The [CLI checks](internal/runner/exec_test.go) verified a shared stdout/stderr budget (7 bytes fails, 8 passes) and port reuse after the `connect` guest exhausted 40 instructions.
- **Volumes.** [Main CI at 3864f80](https://github.com/Sanjeever/lxnt/actions/runs/50243945384) preserved the Linux pipeline output across service removal and a subsequent instruction-limit failure. [Volume tests](internal/service/volume_test.go) check exclusive ownership, name conflicts and corrupt input.

- **Read-only mounts.** The OCI [CLI test](internal/runner/exec_test.go) runs the Linux `file` ELF with `sample.bin` mounted individually and through a flat directory. Unit tests cover in-place edits, read offsets, write denial and the shared import quota.
- **Service lifecycle.** [Main CI at a6a1e2a](https://github.com/Sanjeever/lxnt/actions/runs/50243022279) verified [foreground service management](README.md#manage-a-foreground-service), live and saved Redis logs, refusal to remove a running service, host cancellation, removal and port reuse. No idle daemon. The two-layer image distinguishes exit 28 from instruction exhaustion.

- **Phase 4.** [Main CI at 1254713](https://github.com/Sanjeever/lxnt/actions/runs/50221001972) verified Redis 7.2.11 via both `lxnt exec` and `lxnt run` with the [pinned local OCI layout](README.md#run-the-local-oci-example). The [Windows CLI test](internal/runner/redis_test.go) used three separate loopback connections for SET, GET and SHUTDOWN NOSAVE. It read back `LXNT`, observed EOF and status 0, then rebound the host port. Persistence was disabled.

- **Threads.** The [thread fixture](test/fixtures/thread.s) matched [Linux](https://github.com/Sanjeever/lxnt/actions/runs/50218545459) for shared descriptors and memory, TLS, distinct TIDs, futex wake and joining on clear_child_tid (exit 35).

- **Guest TCP streams.** [Main CI](https://github.com/Sanjeever/lxnt/actions/runs/50216776798) verified guest binding, duplicate lifetime and port reuse. The [loopback fixture](test/fixtures/connect.s) matched the [Linux ELF job](https://github.com/Sanjeever/lxnt/actions/runs/50216930116) for listen, connect, poll, accept4, EAGAIN, bidirectional transfers and EOF after SHUT_WR (exit 34). Guest connections stay private to the invocation.

- **Redis startup.** [Redis 7.2.11](https://github.com/Sanjeever/lxnt/actions/runs/50211639369) reported build `d6aa7105286907c6` and exited 0 for `--version`. The runner and CLI matched Linux for [descriptor limits and monotonic time](https://github.com/Sanjeever/lxnt/actions/runs/50212226710), [epoll pipe events](https://github.com/Sanjeever/lxnt/actions/runs/50213013915), [90 bytes of x87 conversions](https://github.com/Sanjeever/lxnt/actions/runs/50213109469) and [extended arithmetic](https://github.com/Sanjeever/lxnt/actions/runs/50213607327).
- **Linux service baseline.** [Redis on Ubuntu x86-64](https://github.com/Sanjeever/lxnt/actions/runs/50213013915) completed SET, GET and SHUTDOWN NOSAVE and released port 16379. The trace shows epoll_create1, pipe and socket registration and three thread clones.
- **Loopback HTTP.** [BusyBox 1.35.0](https://github.com/Sanjeever/lxnt/actions/runs/50209188161) served a GET via `httpd -i` using a single host-provided connection. HTTP 200, body `second\n`, status 0 and successful port reuse.
- **Phase 3.** The [two-layer OCI example](README.md#run-the-local-oci-example) verified its manifest, config, layers and whiteout. It [printed OK and exited 28](https://github.com/Sanjeever/lxnt/actions/runs/50208078622) twice from one loaded image and twice via the CLI.
- **Phase 2.** [Alpine 3.22.8 musl and BusyBox](https://github.com/Sanjeever/lxnt/actions/runs/50206743696) ran an external cat pipeline, wrote `LXNT\n` to `result.bin` and exited 37. A separate PIE called `./libadd.so` and exited 27.
- **Phases 0–1.** [ELF fixtures](https://github.com/Sanjeever/lxnt/actions/runs/50086762099) and [static BusyBox](https://github.com/Sanjeever/lxnt/actions/runs/50087312491) matched Linux. See the [instruction subset](docs/execution-backends.md), [Linux ABI](docs/linux-abi.md) and [startup baseline](docs/performance.md#phase-0-baseline).

## Deferred

Phase 8 is paused. The Container Tools log viewer, clean consumer Windows installation and [desktop integration](docs/architecture.md#desktop-and-ide-integration) remain open. Positive log tail counts and timestamps are unsupported. Redis automatic snapshots, AOF and power-loss recovery remain unverified.

## Limits

Trusted x86-64 programs only. [No sandbox](docs/security.md). The [flat OCI root](docs/architecture.md#local-oci-images) holds 256 files with 16 MiB each for imports and writes. PID 1 can fork 16 sequential children. All share one million instructions by default. Redis tests use 20 million. Blocking pipe operations stop execution. Registry pulls, general-purpose root filesystems, signal delivery, concurrent processes, DBT performance and isolation remain unverified.
