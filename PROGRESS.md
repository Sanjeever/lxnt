# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Phase 4 · Network services.** Start the pinned Redis server.

## Verified

- **Epoll.** The [pipe fixture](test/fixtures/epoll.s) matched [Linux](https://github.com/Sanjeever/lxnt/actions/runs/50212413928) on Windows 10.0.26100 x64 with the Go interpreter. Full verification covers 24 ELF, ten BusyBox and nine Alpine cases. On Linux Redis completed SET, GET and SHUTDOWN NOSAVE and released port 16379. The trace shows epoll_create1, pipe and socket registration, and three thread clones.

- **Monotonic time and descriptor limits.** The Go runner and CLI on Windows x64 matched the [Linux fixture](https://github.com/Sanjeever/lxnt/actions/runs/50211763090) with NOFILE 1024:1024. Lowering the soft limit stopped allocation. Restoring it succeeded and raising the hard limit failed with EPERM. Redis now initializes its monotonic clock. Full verification covers 23 ELF, ten BusyBox and nine Alpine cases.

- **Redis version.** Windows 10.0.26100 x64 matched [Linux](https://github.com/Sanjeever/lxnt/actions/runs/50210044716) for [Redis 7.2.11](docs/testing.md#alpine-user-space) with the Go interpreter and 20 million instructions. Build `d6aa7105286907c6`, status 0, empty stderr and diagnostics. Full verification covers 22 ELF, ten static BusyBox and nine Alpine cases.

- **Loopback HTTP.** On Windows 10.0.26100 x64 the Go interpreter ran static BusyBox 1.35.0 `httpd -i` over one host-provided TCP connection. GET returned 200 and `second\n`, status 0, with empty stderr and diagnostics. The response matched [Linux](https://github.com/Sanjeever/lxnt/actions/runs/50208575539) with separate timestamp and ETag checks. The port could be rebound after exit. Full verification covers 22 ELF, ten static BusyBox and eight Alpine cases.

- **Phase 3.** [CI at 540e5fa](https://github.com/Sanjeever/lxnt/actions/runs/50208078622) confirmed the pinned layout and whiteout behavior. Windows 10.0.26100 x64 matched the native ELF with the Go interpreter. The [two-layer example](README.md#run-the-local-oci-example) printed `OK` and exited 28 twice from one image and twice via the CLI. Standard verification checks 22 ELF fixtures.

- **Phase 2.** The Go interpreter on Windows 10.0.26100 x64 matched [Linux and Windows CI](https://github.com/Sanjeever/lxnt/actions/runs/50206743696) at `13f9b0c`. Alpine 3.22.8 musl loaded BusyBox `cat` in a shell child. The pipeline wrote `LXNT\n` to `result.bin` and exited 37. A separate PIE called `./libadd.so` and exited 27. Both had empty streams and diagnostics. [Full verification](docs/testing.md) covers 21 ELF, nine static BusyBox and eight Alpine cases including RELRO, redirection and image replacement.
- **Phase 1.** [Static BusyBox 1.35.0](https://github.com/Sanjeever/lxnt/actions/runs/50087312491) matched Linux for echo, cat and ls, including binary input, missing files and a nonempty directory.
- **Phase 0.** [ELF fixtures](https://github.com/Sanjeever/lxnt/actions/runs/50086762099) passed the Go runner and CLI checks. Malformed input returned 125 with separate diagnostics. See the [instruction subset](docs/execution-backends.md), [Linux ABI](docs/linux-abi.md) and [startup baseline](docs/performance.md#phase-0-baseline).
- **Limits.** Trusted x86-64 ET_EXEC, standalone ET_DYN or an explicit interpreter pair. ELF input, imported snapshots and writable guest data each have a 16 MiB limit. Segments and dynamic pages each have a 64 MiB limit. Each stack is 1 MiB. PID 1 can fork up to 16 sequential children. All share one million instructions. Pipes buffer 64 KiB. Blocking pipe I/O stops execution. [No sandbox](docs/security.md).

## Next actions

1. Replace `--version` in the [test command](docs/testing.md#alpine-user-space) with `--bind 127.0.0.1 --port 16379 --save '' --appendonly no`. On Windows Redis passes event loop creation. The interpreter stops at musl `0x400000062fc5`, FLD m64fp followed by FSTP m80fp. Verify x87 conversions against Linux.
2. Verify SET, GET, shutdown and port cleanup separately from persistence.

## Pending verification

Redis, guest socket syscalls, registry pulls, general-purpose root filesystems, concurrent processes, signal delivery, peak working set, DBT performance and isolation remain unverified.
