# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Phase 1 · Static BusyBox.** Start with `echo` and compare against Linux before adding file access for `cat` and `ls`.

## Verified

- **Phase 0.** [Windows x64 CLI tests](https://github.com/Sanjeever/lxnt/actions/runs/50060715464) matched both streams and status for the same six [Linux fixtures](test/fixtures). The Go interpreter handles [a limited instruction set](docs/execution-backends.md) and [three syscalls](docs/linux-abi.md). Malformed input returns 125 with a separate diagnostic. See the [startup baseline](docs/performance.md#phase-0-baseline).
- **Limits.** Static x86-64 ET_EXEC, 16 MiB input, 64 MiB of segments, a 1 MiB stack and one million instructions. Use [trusted programs](docs/security.md) only.

## Next actions

1. The [upstream BusyBox 1.35.0 musl build](https://busybox.net/downloads/binaries/1.35.0-x86_64-linux-musl/busybox) now reaches `0x4bec49: INC RAX` on macOS arm64. [Seven fixtures](https://github.com/Sanjeever/lxnt/actions/runs/50063542730) passed on Windows, including spaces, an empty argument and UTF-8. [Stack arithmetic](https://github.com/Sanjeever/lxnt/actions/runs/50064008454) passed. Check the repeated stores in [argv.s](test/fixtures/argv.s).
2. Support the environment scan with INC and TEST. Compare `busybox echo LXNT` with Linux on the same binary.

## Pending verification

BusyBox applets, guest file access, peak working set, DBT performance and isolation remain unverified.
