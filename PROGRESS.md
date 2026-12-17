# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Phase 0 · M0.6 · Implement [write, exit and exit_group](docs/linux-abi.md).**

## Verified

- **M0.1, Linux.** [Run 50030818796](https://github.com/Sanjeever/lxnt/actions/runs/50030818796) built [hello.s](test/fixtures/hello.s) at `88ca20c` with GNU binutils 2.42. Linux produced `LXNT\n` on stdout, `ok\n` on stderr and exit status 42.
- **M0.2, macOS arm64 and [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50057641918).** [Loader tests](internal/loader/elf_test.go) with Go 1.23.12 and 1.27.5 accepted the downloaded reference at `0x401000` with three loadable segments and rejected malformed ranges, dynamic images, a wrong machine and non-executable entries. Phase 0 limits files to 16 MiB and loadable memory to 64 MiB.
- **M0.3, macOS arm64 and [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50058116331).** [Mapping tests](internal/loader/memory_test.go) cover exact segment bounds, permissions, zero filling and a 1 MiB stack with one argument, empty environment and terminated auxiliary vector.
- **M0.4, macOS arm64 and [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50058894477).** [CPU tests](internal/cpu/cpu_test.go) cover syscall stops, resumption, faults and a bounded loop. The Windows amd64 test binary cross-compiled without cgo.
- **M0.5, macOS arm64 and [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50059277603).** [ABI tests](internal/linux/registers_test.go) check all six arguments and signed result delivery, including resumption of the reference program.

## Next actions

1. Verify the five new [fixtures](test/fixtures) in Actions and download the complete artifact. All five assembled locally with Clang 21.
2. Compare the same ELF files through the interpreter and Linux syscall layer.

## Pending verification

Real guest output, exit status, differential tests and isolation remain unverified.
