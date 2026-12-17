# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Phase 2 · Alpine user space.** Establish the [musl reference](.github/workflows/alpine.yml), then verify dynamic startup before adding shell processes.

## Verified

- **Phase 1.** [Run 50087312491](https://github.com/Sanjeever/lxnt/actions/runs/50087312491) compared the same pinned static BusyBox 1.35.0 on Linux and Windows 10.0.26100 amd64. All nine invocations matched both streams and status across echo, cat and ls, including binary input, missing files and a nonempty directory.
- **Phase 0 and ABI extensions.** [18 Linux fixtures](https://github.com/Sanjeever/lxnt/actions/runs/50086762099) passed the Go runner and Windows CLI checks, including mode 0444, file size and read offsets. Malformed input returned 125 with separate diagnostics. See the [instruction subset](docs/execution-backends.md), [Linux ABI](docs/linux-abi.md) and [startup baseline](docs/performance.md#phase-0-baseline).
- **Limits.** Trusted static x86-64 ET_EXEC only. ELF input and read-only file snapshots each have a 16 MiB limit. Segments and dynamic pages each have a 64 MiB limit. The stack is 1 MiB and the instruction budget is one million. [No sandbox](docs/security.md).

## Next actions

1. Check the [Alpine workflow](.github/workflows/alpine.yml) for dynamic echo and a redirected shell pipeline with status 37.
2. Alpine 3.22.8 BusyBox requests `/lib/ld-musl-x86_64.so.1`. On macOS arm64 the current loader rejects ET_DYN with status 125. Test load bias, interpreter resolution and separate program and interpreter entry points.

## Pending verification

Windows dynamic linking, processes, redirection, signal delivery, peak working set, DBT performance and isolation remain unverified.
