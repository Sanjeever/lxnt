# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Phase 0 · M0.2 · Load the first ELF.** Start with the [loader requirements](docs/phase-0.md#2-load-the-fixture). There is no Windows runner yet.

## Verified

- **M0.1, Linux only.** [Actions run 50030818796](https://github.com/Sanjeever/lxnt/actions/runs/50030818796) built [hello.s](test/fixtures/hello.s) at `88ca20c` with GNU binutils 2.42. The x86-64 ELF64 executable had entry point `0x401000`, three loadable segments and no interpreter. Linux produced `LXNT\n` on stdout, `ok\n` on stderr and exit status 42.

## Next actions

1. Retrieve the [reference artifact](docs/testing.md#linux-reference-on-github-actions). Initialize the Go module with the first loader tests. Check the entry point and segment bounds without executing guest code.
2. Cover truncated input, wrong architecture and a non-executable entry point. Then map the segments and test zero filling, permissions and stack alignment.
3. Evaluate a Windows execution backend before implementing the first syscalls.

## Pending verification

Windows execution, syscall mediation, differential tests and isolation are unverified. The backend and its distribution terms remain open. No current blocker prevents loader work.
