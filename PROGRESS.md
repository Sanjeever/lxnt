# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Phase 1 · Static BusyBox.** Start with `echo` and compare against Linux before adding file access for `cat` and `ls`.

## Verified

- **Phase 0.** [Windows x64 CLI tests](https://github.com/Sanjeever/lxnt/actions/runs/50060715464) matched both streams and status for the same six [Linux fixtures](test/fixtures). The Go interpreter handles [a limited instruction set](docs/execution-backends.md) and [three syscalls](docs/linux-abi.md). Malformed input returns 125 with a separate diagnostic. See the [startup baseline](docs/performance.md#phase-0-baseline).
- **Limits.** Static x86-64 ET_EXEC, 16 MiB input, 64 MiB of segments, 64 MiB of dynamic pages, a 1 MiB stack and one million instructions. Use [trusted programs](docs/security.md) only.

## Next actions

1. [All fifteen Windows fixtures](https://github.com/Sanjeever/lxnt/actions/runs/50077813938) passed. Check sign-extended pushes in [mapping.s](test/fixtures/mapping.s).
2. On macOS arm64, `lxnt exec .tmp/busybox echo LXNT` with [BusyBox 1.35.0 musl](https://busybox.net/downloads/binaries/1.35.0-x86_64-linux-musl/busybox) stops at `0x4bfa39: BT ESI, R8L`. The guest wrote LXNT plus LF but the CLI failed with 125 during cleanup. Test the complete exit path. See the [Linux trace](https://github.com/Sanjeever/lxnt/actions/runs/50070990677).

## Pending verification

BusyBox applets, guest file access, peak working set, DBT performance and isolation remain unverified.
