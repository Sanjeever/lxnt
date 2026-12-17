# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Phase 0 · M0.4 · Verify the [Go interpreter](docs/execution-backends.md) on Windows.**

## Verified

- **M0.1, Linux.** [Run 50030818796](https://github.com/Sanjeever/lxnt/actions/runs/50030818796) built [hello.s](test/fixtures/hello.s) at `88ca20c` with GNU binutils 2.42. Linux produced `LXNT\n` on stdout, `ok\n` on stderr and exit status 42.
- **M0.2, macOS arm64 and [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50057641918).** [Loader tests](internal/loader/elf_test.go) with Go 1.23.12 and 1.27.5 accepted the downloaded reference at `0x401000` with three loadable segments and rejected malformed ranges, dynamic images, a wrong machine and non-executable entries. Phase 0 limits files to 16 MiB and loadable memory to 64 MiB.
- **M0.3, macOS arm64 and [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50058116331).** [Mapping tests](internal/loader/memory_test.go) cover exact segment bounds, permissions, zero filling and a 1 MiB stack with one argument, empty environment and terminated auxiliary vector.
- **M0.4, macOS arm64.** [CPU tests](internal/cpu/cpu_test.go) cover syscall stops in the reference, injected results, resumption, faults and a bounded loop. The Windows amd64 test binary cross-compiled without cgo.

## Next actions

1. Check the Windows CPU tests.
2. Decode Linux register arguments and deliver syscall results.

## Pending verification

Windows execution, syscall mediation, differential tests and isolation remain unverified.
