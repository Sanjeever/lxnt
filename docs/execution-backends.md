# Execution backends

[简体中文](execution-backends.zh-CN.md) · [Home](../README.md)

The central experiment is whether a Windows user process can mediate Linux x86-64 syscalls reliably at an acceptable cost. A Linux `syscall` instruction must reach the Linux ABI layer before Windows can interpret it as an NT request. The design cannot assume that Windows raises a catchable exception.

| Approach | Decision | Evidence needed |
| --- | --- | --- |
| CPU emulation | Prototype first. [Unicorn](https://www.unicorn-engine.org/) is a candidate. | Verify Windows x64 integration, syscall stops, memory permissions, fault reporting and dependency terms. |
| Same-architecture dynamic binary translation (DBT) | Preferred performance experiment. | Measure translated execution and prove correct control flow across direct and indirect branches, faults and code changes within the declared scope. |
| Static rewriting | Possible optimization for a constrained workload. | Define which code can be discovered ahead of time and how unsupported code is rejected. |
| Kernel assistance | Optional future research. | Identify a supported interface, signing requirements and a measurable benefit before adding a driver. |

## Backend decision

Use the same ELF fixtures and ABI tests across candidates. Compare cold startup, repeated syscall latency, compute throughput and peak memory. Record unsupported cases explicitly. An emulator pass establishes a reference for the ABI. Native execution and isolation each require their own evidence.

## Prior work

- [Foreign Linux](https://github.com/wishstudio/flinux) explores user-mode translation on Windows.
- [gVisor platforms](https://gvisor.dev/docs/architecture_guide/platforms/) separate execution and memory operations from the application kernel. Its systrap mechanism depends on Linux seccomp.
- [WSL architecture](https://learn.microsoft.com/en-us/previous-versions/windows/desktop/cmdline/wsl-architectural-overview) describes kernel support for WSL 1. Microsoft lists the driver in its [closed components](https://learn.microsoft.com/en-us/windows/wsl/opensource).

These projects provide design references. Check each license before reusing code or distributing a dependency with LXNT.
