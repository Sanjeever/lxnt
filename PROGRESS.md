# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Phase 0 · M0.3 · Map the ELF and build the stack.** See the [loader requirements](docs/phase-0.md#2-load-the-fixture).

## Verified

- **M0.1, Linux.** [Run 50030818796](https://github.com/Sanjeever/lxnt/actions/runs/50030818796) built [hello.s](test/fixtures/hello.s) at `88ca20c` with GNU binutils 2.42. Linux produced `LXNT\n` on stdout, `ok\n` on stderr and exit status 42.
- **M0.2, macOS arm64.** [Loader tests](internal/loader/elf_test.go) with Go 1.23.12 accepted the downloaded reference at `0x401000` with three loadable segments and rejected malformed ranges, dynamic images, a wrong machine and non-executable entries. Phase 0 limits files to 16 MiB and loadable memory to 64 MiB.

## Next actions

1. Check the Windows loader job. Map segments with checked access, permissions and zero filling. Test initial stack alignment and terminators.
2. Evaluate the Windows backend before implementing syscalls.

## Pending verification

Windows execution, syscall mediation, differential tests and isolation remain unverified. The backend and its distribution terms remain open.
