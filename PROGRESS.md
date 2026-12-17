# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Phase 1 · Static BusyBox.** Verify `cat` against Linux, then exercise `ls` under a controlled root.

## Verified

- **BusyBox echo.** [Run 50079370211](https://github.com/Sanjeever/lxnt/actions/runs/50079370211) compared the same SHA-256-pinned BusyBox 1.35.0 x86-64 musl build on Linux and Windows 10.0.26100 amd64. The Go interpreter matched both streams and exit 0 for `echo LXNT`, no arguments and `-n` with UTF-8. See the [workflow](.github/workflows/busybox.yml).
- **Phase 0 and ABI extensions.** [Fifteen Linux fixtures](https://github.com/Sanjeever/lxnt/actions/runs/50078877698) passed the runner and Windows CLI checks. Malformed input returned 125 with separate diagnostics. See the [instruction subset](docs/execution-backends.md), [Linux ABI](docs/linux-abi.md) and [Phase 0 baseline](docs/performance.md#phase-0-baseline).
- **Limits.** Static x86-64 ET_EXEC, 16 MiB input, 64 MiB of segments, 64 MiB of dynamic pages, a 1 MiB stack and one million instructions. Use [trusted programs](docs/security.md) only.

## Next actions

1. [Windows fixture results](https://github.com/Sanjeever/lxnt/actions/runs/50080163559). Check the [stdin fixture](test/fixtures/input.s) on Windows. On macOS arm64, BusyBox cat passed binary pipe, EOF and 200,000-byte checks.
2. Match the [Linux missing-file error](https://github.com/Sanjeever/lxnt/actions/runs/50080509732), then compare all cat cases on Windows. ls stops on REP STOSB.

## Pending verification

Regular guest files, directory listing, signal delivery, peak working set, DBT performance and isolation remain unverified.
