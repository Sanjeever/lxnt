# Phase 0 — Run the first Linux ELF on Windows

[简体中文](phase-0.zh-CN.md) · [Home](../README.md) · [Roadmap](roadmap.md)

**Status — planned.** Run a trusted Linux x86-64 executable on Windows x86-64 as a standard user. The Windows run must work without WSL, a VM, a Linux kernel or a custom driver. CPU emulation is acceptable for this experiment.

## 1. Establish the Linux reference

Start here. Add assembly source under `test/fixtures/` with a reproducible build command for an x86-64 Linux host or CI runner. Use a static, non-PIE ELF64 `ET_EXEC` with an explicit `_start`, no libc and no interpreter. Keep generated binaries in `.tmp/` or CI artifacts.

The program should issue a raw `write` to each output stream, check both return values and call `exit(42)` on success. Choose a different exit code on failure. Use these exact bytes, with LF line endings.

| Observation | Expected value |
| --- | --- |
| stdout | `LXNT\n` (5 bytes) |
| stderr | `ok\n` (3 bytes) |
| Exit status | `42` |

Inspect the ELF headers and run it on Linux. Preserve the build command, actual observations and artifact for the Windows test. If Linux is unavailable, mark the reference run pending and continue independent loader tests.

## 2. Load the fixture

Initialize the Go module `github.com/Sanjeever/lxnt` when adding the first Go code. Use a standard ELF parser. Check the class, byte order, machine, file type, entry point and segment bounds. Reject unsupported dynamic executables explicitly.

Map `PT_LOAD` segments with their permissions and zero the tail where memory size exceeds file size. Prepare a 16-byte-aligned initial stack with argument and environment terminators and a terminated auxiliary vector. Test the layout directly. Reject a truncated segment, a wrong machine and an entry point outside executable memory.

## 3. Evaluate an execution backend

Follow the [backend criteria](execution-backends.md). Prove that the backend can stop at a syscall, expose registers and guest memory, accept a return value and resume exactly once. Add a bounded execution test for a nonterminating fixture. Record the Windows build, dependency versions and distribution constraints.

## 4. Implement the minimal ABI

Implement [write, exit and exit_group](linux-abi.md) for one task. Add separate fixtures for an invalid descriptor, a wholly inaccessible buffer, an unknown syscall and termination via `exit_group`. Make each fixture check its actual return value or exit status. Change the payload and exit code in a second success case to detect hard-coded output.

## 5. Verify the complete run

Expose a local command shaped like `lxnt exec <path-to-elf>`. Capture guest streams without line-ending conversion. Use the [differential test procedure](testing.md) on the exact Linux artifact. Verify that a host loader error is distinguishable from guest exit 42.

Phase 0 passes when the valid and negative cases agree with Linux, malformed inputs fail predictably and the Windows execution path is reproducible. Record outstanding DBT and security questions separately. Defer registries, shells, networking and a daemon until their workloads need them.
