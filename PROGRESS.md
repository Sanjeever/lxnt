# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Phase 1 · Static BusyBox.** Start with `echo` and compare against Linux before adding file access for `cat` and `ls`.

## Verified

- **Phase 0.** [Windows x64 CLI tests](https://github.com/Sanjeever/lxnt/actions/runs/50060715464) matched both streams and status for the same six [Linux fixtures](test/fixtures). The Go interpreter handles [a limited instruction set](docs/execution-backends.md) and [three syscalls](docs/linux-abi.md). Malformed input returns 125 with a separate diagnostic. See the [startup baseline](docs/performance.md#phase-0-baseline).
- **Limits.** Static x86-64 ET_EXEC, 16 MiB input, 64 MiB of segments, a 1 MiB stack and one million instructions. Use [trusted programs](docs/security.md) only.

## Next actions

1. [All ten Windows fixtures](https://github.com/Sanjeever/lxnt/actions/runs/50070625519) passed. Check the [BusyBox Linux trace](.github/workflows/busybox.yml) against the local executable digest.
2. On macOS arm64, `lxnt exec .tmp/busybox echo LXNT` with [BusyBox 1.35.0 musl](https://busybox.net/downloads/binaries/1.35.0-x86_64-linux-musl/busybox) stops at `0x4d86cb: SBB EAX, EAX`. Resolve getuid, stat, getgid and rt_sigprocmask using the Linux evidence.

## Pending verification

BusyBox applets, guest file access, peak working set, DBT performance and isolation remain unverified.
