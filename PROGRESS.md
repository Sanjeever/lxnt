# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Phase 2 · Alpine user space.** Compare dynamic BusyBox with Linux and bring up the shell.

## Verified

- **Dynamic echo.** On Windows 10.0.26100 amd64 the Go interpreter ran Alpine 3.22.8 BusyBox with musl. Plain, empty and UTF-8 echo produced the expected bytes and exited 0 with empty stderr and diagnostics. Reproduce with `lxnt exec --interpreter .tmp/alpine/lib/ld-musl-x86_64.so.1 .tmp/alpine/bin/busybox echo LXNT`.
- **Interpreter handoff.** [Run 50196228798](https://github.com/Sanjeever/lxnt/actions/runs/50196228798) passed all 19 ELF cases on Windows, including XMM packing, memory PUSH and XCHG, and writable BSS page padding. The interpreter checked AT_BASE and jumped to AT_ENTRY. The program checked AT_PHDR and exited 24.
- **Phase 2, Linux.** [Run 50088001550](https://github.com/Sanjeever/lxnt/actions/runs/50088001550) explicitly invoked Alpine 3.22.8 musl on Ubuntu x86-64. Dynamic echo exited 0. A shell pipeline forked children, redirected `LXNT\n` into `result.bin` and exited 37.
- **Phase 1.** [Run 50087312491](https://github.com/Sanjeever/lxnt/actions/runs/50087312491) compared the same pinned static BusyBox 1.35.0 on Linux and Windows 10.0.26100 amd64. All nine invocations matched both streams and status across echo, cat and ls, including binary input, missing files and a nonempty directory.
- **Phase 0 and ABI extensions.** [18 Linux fixtures](https://github.com/Sanjeever/lxnt/actions/runs/50086762099) passed the Go runner and Windows CLI checks, including mode 0444, file size and read offsets. Malformed input returned 125 with separate diagnostics. See the [instruction subset](docs/execution-backends.md), [Linux ABI](docs/linux-abi.md) and [startup baseline](docs/performance.md#phase-0-baseline).
- **Limits.** Trusted x86-64 ET_EXEC or an experimental ET_DYN pair. ELF input and read-only file snapshots each have a 16 MiB limit. Segments and dynamic pages each have a 64 MiB limit. The stack is 1 MiB and the instruction budget is one million. [No sandbox](docs/security.md).

## Next actions

1. Check the [Alpine comparison](https://github.com/Sanjeever/lxnt/actions/workflows/alpine.yml) for the three echo invocations. Verify musl's RELRO requests separately. The runtime currently returns ENOSYS for mprotect.
2. With the same interpreter and program, `sh -c 'exit 37'` stops at `0x55550004c8dd: PSHUFD X0, X0, 0x0`. Check shell startup before attempting the pipeline.

## Pending verification

Loading additional shared objects, processes, redirection, signal delivery, peak working set, DBT performance and isolation remain unverified.
