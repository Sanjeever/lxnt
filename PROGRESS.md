# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Phase 4 · Network services.** Serve a local HTTP request using a trusted guest.

## Verified

- **Phase 3.** [CI at 540e5fa](https://github.com/Sanjeever/lxnt/actions/runs/50208078622) confirmed the pinned layout and whiteout behavior. Windows 10.0.26100 x64 matched the native ELF with the Go interpreter. The [two-layer example](README.md#run-the-local-oci-example) printed `OK` and exited 28 twice from one image and twice via the CLI. Standard verification checks 22 ELF fixtures.

- **Phase 2.** The Go interpreter on Windows 10.0.26100 x64 matched [Linux and Windows CI](https://github.com/Sanjeever/lxnt/actions/runs/50206743696) at `13f9b0c`. Alpine 3.22.8 musl loaded BusyBox `cat` in a shell child. The pipeline wrote `LXNT\n` to `result.bin` and exited 37. A separate PIE called `./libadd.so` and exited 27. Both had empty streams and diagnostics. [Full verification](docs/testing.md) covers 21 ELF, nine static BusyBox and eight Alpine cases including RELRO, redirection and image replacement.
- **Phase 1.** [Static BusyBox 1.35.0](https://github.com/Sanjeever/lxnt/actions/runs/50087312491) matched Linux for echo, cat and ls, including binary input, missing files and a nonempty directory.
- **Phase 0.** [ELF fixtures](https://github.com/Sanjeever/lxnt/actions/runs/50086762099) passed the Go runner and CLI checks. Malformed input returned 125 with separate diagnostics. See the [instruction subset](docs/execution-backends.md), [Linux ABI](docs/linux-abi.md) and [startup baseline](docs/performance.md#phase-0-baseline).
- **Limits.** Trusted x86-64 ET_EXEC, standalone ET_DYN or an explicit interpreter pair. ELF input, imported snapshots and writable guest data each have a 16 MiB limit. Segments and dynamic pages each have a 64 MiB limit. Each stack is 1 MiB. PID 1 can fork up to 16 sequential children. All share one million instructions. Pipes buffer 64 KiB. Blocking pipe I/O stops execution. [No sandbox](docs/security.md).

## Next actions

1. Compare BusyBox `httpd -i -h .` with Linux, including HTTP headers and response body. Exercise it over loopback and verify port cleanup.
2. Trace a pinned Redis workload and identify the first unsupported behavior.

## Pending verification

Registry pulls, general-purpose root filesystems, networking, concurrent processes, signal delivery, peak working set, DBT performance and isolation remain unverified.
