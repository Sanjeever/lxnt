# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Phase 0 · M0.9 · Measure [interpreter startup](internal/runner/benchmark_test.go).**

## Verified

- **M0.1, Linux.** [Run 50030818796](https://github.com/Sanjeever/lxnt/actions/runs/50030818796) built [hello.s](test/fixtures/hello.s) at `88ca20c` with GNU binutils 2.42. Linux produced `LXNT\n` on stdout, `ok\n` on stderr and exit status 42.
- **M0.2, macOS arm64 and [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50057641918).** [Loader tests](internal/loader/elf_test.go) with Go 1.23.12 and 1.27.5 accepted the downloaded reference at `0x401000` with three loadable segments and rejected malformed ranges, dynamic images, a wrong machine and non-executable entries. Phase 0 limits files to 16 MiB and loadable memory to 64 MiB.
- **M0.3, macOS arm64 and [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50058116331).** [Mapping tests](internal/loader/memory_test.go) cover exact segment bounds, permissions, zero filling and a 1 MiB stack with one argument, empty environment and terminated auxiliary vector.
- **M0.4, macOS arm64 and [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50058894477).** [CPU tests](internal/cpu/cpu_test.go) cover syscall stops, resumption, faults and a bounded loop. The Windows amd64 test binary cross-compiled without cgo.
- **M0.5, macOS arm64 and [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50059277603).** [ABI tests](internal/linux/registers_test.go) check all six arguments and signed result delivery, including resumption of the reference program.
- **M0.6, macOS arm64 and [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50060124146).** [Runner tests](internal/runner/exec_test.go) matched both streams and status for all six [Linux artifacts](https://github.com/Sanjeever/lxnt/actions/runs/50059674363). The interpreter limits each run to one million instructions.
- **M0.7–8, macOS arm64 and [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50060715464).** [CLI tests](internal/runner/exec_test.go) matched all six Linux programs and reported malformed input separately with status 125.

## Next actions

1. Recheck Windows with QueryPerformanceCounter. [Run 50061103258](https://github.com/Sanjeever/lxnt/actions/runs/50061103258) reported a zero median for the first write with the original timer.
2. Measure interpreter costs and document gaps before the static BusyBox experiment.

## Pending verification

Peak working set, DBT performance and isolation remain unverified.
