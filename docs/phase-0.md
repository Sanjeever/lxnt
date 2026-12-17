# Phase 0 — Run the first Linux ELF on Windows

[简体中文](phase-0.zh-CN.md) · [Home](../README.md) · [Roadmap](roadmap.md)

Run a trusted Linux x86-64 executable on Windows x86-64 as a standard user. The Windows run must work without WSL, a VM, a Linux kernel or a custom driver. CPU emulation is acceptable for this experiment. See [progress](../PROGRESS.md) before selecting a milestone.

| Milestone | Evidence for completion |
| --- | --- |
| M0.1 | A Linux build, ELF headers and observed output from the same run. |
| M0.2 | A loader accepts the reference and rejects malformed or unsupported layouts. |
| M0.3 | Guest mappings, access bounds, zero filling and initial stack pass tests. |
| M0.4 | A backend stops, resumes and enforces an execution limit on Windows. |
| M0.5 | Register decoding and syscall result delivery pass focused tests. |
| M0.6 | The three initial calls and their negative cases pass. |
| M0.7 | The CLI executes the reference and preserves its streams and status. |
| M0.8 | The full fixture set passes the Linux and Windows comparison. |
| M0.9 | Document measured backend costs, limitations and the next experiment. |

## 1. Establish the Linux reference

The [Linux reference job](../.github/workflows/linux-reference.yml) builds [hello.s](../test/fixtures/hello.s) as a static, non-PIE ELF64 `ET_EXEC` with an explicit `_start`, no libc and no interpreter. Use the [artifact instructions](testing.md#linux-reference-on-github-actions) to retrieve the executable and observations.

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
