# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Phase 1 · Static BusyBox.** Compare read-only regular files and metadata.

## Verified

- **BusyBox ls.** [Run 50085676661](https://github.com/Sanjeever/lxnt/actions/runs/50085676661) matched `ls -a .` in an empty directory and all six echo and cat cases on Windows x64.
- **BusyBox cat.** [Run 50082125872](https://github.com/Sanjeever/lxnt/actions/runs/50082125872) matched binary pipes, EOF and a missing file on Linux and Windows, including stderr and exit 1 for the error.
- **BusyBox echo.** [Run 50079370211](https://github.com/Sanjeever/lxnt/actions/runs/50079370211) compared the same SHA-256-pinned BusyBox 1.35.0 x86-64 musl build on Linux and Windows 10.0.26100 amd64. The Go interpreter matched both streams and exit 0 for `echo LXNT`, no arguments and `-n` with UTF-8. See the [workflow](.github/workflows/busybox.yml).
- **Phase 0 and ABI extensions.** [Seventeen Linux fixtures](https://github.com/Sanjeever/lxnt/actions/runs/50085346860) passed the runner and Windows CLI checks. Malformed input returned 125 with separate diagnostics. See the [instruction subset](docs/execution-backends.md), [Linux ABI](docs/linux-abi.md) and [Phase 0 baseline](docs/performance.md#phase-0-baseline).
- **Limits.** Static x86-64 ET_EXEC, 16 MiB input, 64 MiB of segments, 64 MiB of dynamic pages, a 1 MiB stack and one million instructions. Use [trusted programs](docs/security.md) only.

## Next actions

1. [Run 50086762099](https://github.com/Sanjeever/lxnt/actions/runs/50086762099) matched all 18 Linux fixtures on Windows, including regular file metadata and bytes. Verify the two-file BusyBox cat and ls comparisons.
2. Once the applets pass, establish the first dynamically linked Alpine reference for Phase 2.

## Pending verification

Nonempty guest directories on Windows, signal delivery, peak working set, DBT performance and isolation remain unverified.
