# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Phase 4 · Network services.** Start Redis on an explicitly authorized loopback endpoint.

## Verified

Windows 10.0.26100 x64, Go interpreter. [Full verification](docs/testing.md) covers 28 ELF, ten static BusyBox and nine Alpine cases.

- **Guest TCP streams.** [Main CI](https://github.com/Sanjeever/lxnt/actions/runs/50216776798) verified guest binding, duplicate lifetime and port reuse. The [loopback fixture](test/fixtures/connect.s) matched the [Linux ELF job](https://github.com/Sanjeever/lxnt/actions/runs/50216930116) for listen, connect, poll, accept4, EAGAIN, bidirectional transfers and EOF after SHUT_WR (exit 34). Guest connections stay private to the invocation.

- **Redis startup.** [Redis 7.2.11](https://github.com/Sanjeever/lxnt/actions/runs/50211639369) reported build `d6aa7105286907c6` and exited 0 for `--version`. The runner and CLI matched Linux for [descriptor limits and monotonic time](https://github.com/Sanjeever/lxnt/actions/runs/50212226710), [epoll pipe events](https://github.com/Sanjeever/lxnt/actions/runs/50213013915), [90 bytes of x87 conversions](https://github.com/Sanjeever/lxnt/actions/runs/50213109469) and [extended arithmetic](https://github.com/Sanjeever/lxnt/actions/runs/50213607327). Redis reaches standalone startup and fails to create its TCP listener.
- **Linux service baseline.** [Redis on Ubuntu x86-64](https://github.com/Sanjeever/lxnt/actions/runs/50213013915) completed SET, GET and SHUTDOWN NOSAVE and released port 16379. The trace shows epoll_create1, pipe and socket registration and three thread clones.
- **Loopback HTTP.** [BusyBox 1.35.0](https://github.com/Sanjeever/lxnt/actions/runs/50209188161) served a GET via `httpd -i` using a single host-provided connection. HTTP 200, body `second\n`, status 0 and successful port reuse.
- **Phase 3.** The [two-layer OCI example](README.md#run-the-local-oci-example) verified its manifest, config, layers and whiteout. It [printed OK and exited 28](https://github.com/Sanjeever/lxnt/actions/runs/50208078622) twice from one loaded image and twice via the CLI.
- **Phase 2.** [Alpine 3.22.8 musl and BusyBox](https://github.com/Sanjeever/lxnt/actions/runs/50206743696) ran an external cat pipeline, wrote `LXNT\n` to `result.bin` and exited 37. A separate PIE called `./libadd.so` and exited 27.
- **Phases 0–1.** [ELF fixtures](https://github.com/Sanjeever/lxnt/actions/runs/50086762099) and [static BusyBox](https://github.com/Sanjeever/lxnt/actions/runs/50087312491) matched Linux. See the [instruction subset](docs/execution-backends.md), [Linux ABI](docs/linux-abi.md) and [startup baseline](docs/performance.md#phase-0-baseline).

## Next actions

1. In the [version command](docs/testing.md#alpine-user-space), replace `--version` with `--bind 127.0.0.1 --port 16379 --save '' --appendonly no`. The Windows trace shows pipe2, listen and F_SETFL succeeding. At the first background thread, musl calls clone (56) with flags `0x7d0f00`. It returns ENOSYS and Redis exits 1. The guest log says “No such file or directory”. Verify shared memory, TLS, TID writes and futex waits before retrying Redis.
2. Verify thread creation and explicitly mapped host ingress, then SET, GET, shutdown and port cleanup on Windows. Test persistence separately.

## Limits

Trusted x86-64 programs only. [No sandbox](docs/security.md). The [flat OCI root](docs/architecture.md#local-oci-images) holds 256 files with 16 MiB each for imports and writes. PID 1 can fork 16 sequential children. All share one million instructions by default. Redis tests use 20 million. Blocking pipe operations stop execution. Registry pulls, general-purpose root filesystems, signal delivery, concurrent processes, peak working set, DBT performance and isolation remain unverified.
