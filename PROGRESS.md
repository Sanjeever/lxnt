# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Phase 1 · Static BusyBox.** Start with `echo` and compare against Linux before adding file access for `cat` and `ls`.

## Verified

- **Phase 0.** [Windows x64 CLI tests](https://github.com/Sanjeever/lxnt/actions/runs/50060715464) matched both streams and status for the same six [Linux fixtures](test/fixtures). The Go interpreter handles [a limited instruction set](docs/execution-backends.md) and [three syscalls](docs/linux-abi.md). Malformed input returns 125 with a separate diagnostic. See the [startup baseline](docs/performance.md#phase-0-baseline).
- **Limits.** Static x86-64 ET_EXEC, 16 MiB input, 64 MiB of segments, 64 MiB of dynamic pages, a 1 MiB stack and one million instructions. Use [trusted programs](docs/security.md) only.

## Next actions

1. [All fifteen Windows fixtures](https://github.com/Sanjeever/lxnt/actions/runs/50078877698) passed. Check the [BusyBox workflow](.github/workflows/busybox.yml) for plain, empty and UTF-8 echo on Windows.
2. If the outputs and exit status match, exercise `cat` with explicit guest stdin and compare missing-file diagnostics.

## Pending verification

BusyBox applets, guest file access, peak working set, DBT performance and isolation remain unverified.
