# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Phase 4 · Network services.** Start Redis on an explicitly authorized loopback endpoint.

## Verified

Windows 10.0.26100 x64, Go interpreter. [Full verification](docs/testing.md) covers 27 ELF, ten static BusyBox and nine Alpine cases.

- **Unbound TCP streams.** The runner and CLI matched the [Linux ELF job](https://github.com/Sanjeever/lxnt/actions/runs/50215324140) for descriptor flags, the initial address, ENOTCONN and shared socket options (exit 33).

- **Redis startup.** [Redis 7.2.11](https://github.com/Sanjeever/lxnt/actions/runs/50211639369) reported build `d6aa7105286907c6` and exited 0 for `--version`. The runner and CLI matched Linux for [descriptor limits and monotonic time](https://github.com/Sanjeever/lxnt/actions/runs/50212226710), [epoll pipe events](https://github.com/Sanjeever/lxnt/actions/runs/50213013915), [90 bytes of x87 conversions](https://github.com/Sanjeever/lxnt/actions/runs/50213109469) and [extended arithmetic](https://github.com/Sanjeever/lxnt/actions/runs/50213607327). Redis reaches standalone startup and fails to create its TCP listener.
- **Linux service baseline.** [Redis on Ubuntu x86-64](https://github.com/Sanjeever/lxnt/actions/runs/50213013915) completed SET, GET and SHUTDOWN NOSAVE and released port 16379. The trace shows epoll_create1, pipe and socket registration and three thread clones.
- **Loopback HTTP.** [BusyBox 1.35.0](https://github.com/Sanjeever/lxnt/actions/runs/50209188161) served a GET via `httpd -i` using a single host-provided connection. HTTP 200, body `second\n`, status 0 and successful port reuse.
- **Phase 3.** The [two-layer OCI example](README.md#run-the-local-oci-example) verified its manifest, config, layers and whiteout. It [printed OK and exited 28](https://github.com/Sanjeever/lxnt/actions/runs/50208078622) twice from one loaded image and twice via the CLI.
- **Phase 2.** [Alpine 3.22.8 musl and BusyBox](https://github.com/Sanjeever/lxnt/actions/runs/50206743696) ran an external cat pipeline, wrote `LXNT\n` to `result.bin` and exited 37. A separate PIE called `./libadd.so` and exited 27.
- **Phases 0–1.** [ELF fixtures](https://github.com/Sanjeever/lxnt/actions/runs/50086762099) and [static BusyBox](https://github.com/Sanjeever/lxnt/actions/runs/50087312491) matched Linux. See the [instruction subset](docs/execution-backends.md), [Linux ABI](docs/linux-abi.md) and [startup baseline](docs/performance.md#phase-0-baseline).

## Next actions

1. In the [version command](docs/testing.md#alpine-user-space), replace `--version` with `--bind 127.0.0.1 --port 16379 --save '' --appendonly no`. Redis reduces maxclients to 992, reports `bind: Function not implemented` and exits 1. Implement bind and listen with opt-in host ingress. The existing `--listen` attaches a connection to standard streams.
2. Verify socket readiness, thread creation, SET, GET, shutdown and port cleanup on Windows. Test persistence separately.

## Pending CI

The BusyBox origin timed out twice in [main CI at 16191e5](https://github.com/Sanjeever/lxnt/actions/runs/50214556892), skipping the hosted Windows job. Local comparison passed with that run's ELF and Alpine artifacts and the unchanged BusyBox inputs from [bbba69f](https://github.com/Sanjeever/lxnt/actions/runs/50213013915). Confirm fresh full CI before Phase 4 acceptance.

## Limits

Trusted x86-64 programs only. [No sandbox](docs/security.md). The [flat OCI root](docs/architecture.md#local-oci-images) holds 256 files with 16 MiB each for imports and writes. PID 1 can fork 16 sequential children. All share one million instructions by default. Redis tests use 20 million. Blocking pipe operations stop execution. Registry pulls, general-purpose root filesystems, signal delivery, concurrent processes, peak working set, DBT performance and isolation remain unverified.
