# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Phase 2 · Alpine user space.** Confirm the external pipeline and shared object on main CI.

## Verified

- **External pipeline and shared object.** Windows 10.0.26100 x64 with the Go interpreter matched the [Linux artifacts](https://github.com/Sanjeever/lxnt/actions/runs/50205367459). Alpine musl loaded external BusyBox `cat`, which wrote `LXNT\n` to `result.bin` (shell status 37). A separate PIE called `./libadd.so` and exited 27. Both had empty streams and diagnostics. Full verification covers 21 ELF, nine static BusyBox and eight Alpine cases.

- **Image replacement.** Windows 10.0.26100 x64 matched the [Linux exec fixture](https://github.com/Sanjeever/lxnt/actions/runs/50205367459) in both the Go runner and CLI. A failed exec preserved FD_CLOEXEC. A successful exec closed the descriptor and received the new argv and envp (exit 26).

- **File redirection.** Windows 10.0.26100 x64 matched the [Linux artifacts](https://github.com/Sanjeever/lxnt/actions/runs/50203029095) for Alpine shell file creation, child truncation, parent append and readback (`LXNT!\n`, status 37, empty stderr and diagnostics). `./verify.ps1 -Full` covers 20 ELF, nine static BusyBox and six Alpine cases.
- **Builtin pipeline.** The Go interpreter on Windows x64 matched the [Linux observations](https://github.com/Sanjeever/lxnt/actions/runs/50202331804) for two Alpine shell children. `printf` sent `LXNT\n` through a pipe to `read`. Redirection sent the line to stderr, then restored stdout for `done\n`. Status was 37. The [process fixture](test/fixtures/process.s) verified private memory, descriptor lifetime, EOF and wait status.
- **Shell and RELRO.** Windows 10.0.26100 x64 matched the [Linux artifacts](https://github.com/Sanjeever/lxnt/actions/runs/50200979398) for Alpine `sh -c 'printf "LXNT\n" && exit 37'` with the Go interpreter. Stdout was `LXNT\n`, status 37, stderr and diagnostics empty. `./verify.ps1 -Full` checks both musl read-only ranges (4 KiB and 16 KiB) and ELF cases including mprotect, F_GETFL, getcwd and getppid.
- **Dynamic echo.** [Run 50196719926](https://github.com/Sanjeever/lxnt/actions/runs/50196719926) matched Linux on Windows x64 for plain, empty and UTF-8 echo with Alpine 3.22.8 BusyBox and musl. All three exited 0 with empty stderr and diagnostics. Reproduce with `./verify.ps1 -Full`.
- **Interpreter handoff.** [Run 50196228798](https://github.com/Sanjeever/lxnt/actions/runs/50196228798) passed all 19 ELF cases on Windows, including XMM packing, memory PUSH and XCHG, and writable BSS page padding. The interpreter checked AT_BASE and jumped to AT_ENTRY. The program checked AT_PHDR and exited 24.
- **Phase 2, Linux.** [Run 50088001550](https://github.com/Sanjeever/lxnt/actions/runs/50088001550) explicitly invoked Alpine 3.22.8 musl on Ubuntu x86-64. Dynamic echo exited 0. A shell pipeline forked children, redirected `LXNT\n` into `result.bin` and exited 37.
- **Phase 1.** [Run 50087312491](https://github.com/Sanjeever/lxnt/actions/runs/50087312491) compared the same pinned static BusyBox 1.35.0 on Linux and Windows 10.0.26100 amd64. All nine invocations matched both streams and status across echo, cat and ls, including binary input, missing files and a nonempty directory.
- **Phase 0 and ABI extensions.** [18 Linux fixtures](https://github.com/Sanjeever/lxnt/actions/runs/50086762099) passed the Go runner and Windows CLI checks, including mode 0444, file size and read offsets. Malformed input returned 125 with separate diagnostics. See the [instruction subset](docs/execution-backends.md), [Linux ABI](docs/linux-abi.md) and [startup baseline](docs/performance.md#phase-0-baseline).
- **Limits.** Trusted x86-64 ET_EXEC or an experimental ET_DYN pair. ELF input, imported snapshots and writable guest data each have a 16 MiB limit. Segments and dynamic pages each have a 64 MiB limit. Each stack is 1 MiB. PID 1 can fork up to 16 sequential children. All share one million instructions. Pipes buffer 64 KiB. Blocking pipe I/O stops execution. [No sandbox](docs/security.md).

## Next actions

1. Check main CI against fresh Linux observations before accepting Phase 2.
2. Start Phase 3 with a digest-pinned local OCI image layout.

## Pending verification

Concurrent processes, signal delivery, peak working set, DBT performance and isolation remain unverified.
