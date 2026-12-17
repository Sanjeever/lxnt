# LXNT

[简体中文](README.zh-CN.md)

LXNT (Linux on Windows NT) aims to run unmodified Linux x86-64 binaries and OCI container images on Windows without WSL, a virtual machine, or a Linux kernel. Go will implement the Linux ABI and most of the runtime.

**Status — design stage.** This repository contains the project plan. There is no executable, supported image, or security boundary yet.

## First milestone

Run the same small, statically linked ELF on Linux and Windows. Compare the exact bytes written to stdout and stderr and the process exit status. The Windows experiment will start with a CPU emulator. A separate experiment will evaluate same-architecture dynamic binary translation.

Start with the [Phase 0 implementation plan](docs/phase-0.md). It defines the first test fixture, the limits of the prototype, and what counts as a successful run.

## Project guide

| Question | Document |
| --- | --- |
| Which workloads should LXNT support? | [Vision](docs/vision.md) |
| How does a Linux request reach Windows? | [Architecture](docs/architecture.md) |
| How will guest instructions execute? | [Execution backends](docs/execution-backends.md) |
| What must a syscall preserve? | [Linux ABI](docs/linux-abi.md) |
| How will we check compatibility? | [Testing](docs/testing.md) |
| What can we trust? | [Security](docs/security.md) |
| What comes after the first ELF? | [Roadmap](docs/roadmap.md) |

For work in this repository, read [AGENTS.md](AGENTS.md).

## Acknowledgments

Thank you to the teams who explored different ways to run Linux programs and shared their work.

- [Foreign Linux](https://github.com/wishstudio/flinux) demonstrated how dynamic binary translation and syscall emulation can run Linux binaries in Windows user space.
- [gVisor](https://github.com/google/gvisor) inspired the separation between a Go implementation of Linux semantics and the platform that executes guest code.
- The [WSL 1 team](https://learn.microsoft.com/en-us/previous-versions/windows/desktop/cmdline/wsl-architectural-overview) documented how Windows NT handles Linux system calls, including the challenges of implementing `fork`.
- [Unicorn Engine](https://github.com/unicorn-engine/unicorn) provides a CPU emulator with Go bindings that we plan to evaluate for the first ELF experiment.

## License

[MIT](LICENSE)
