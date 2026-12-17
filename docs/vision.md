# Project vision

[简体中文](vision.zh-CN.md) · [Home](../README.md)

LXNT targets developers who need to run Linux tools and services on Windows machines where virtualization is unavailable or undesirable. The long-term goal is a reusable Linux ABI implementation. The first product goal is a local OCI runtime for trusted workloads.

## Design priorities

1. Accept the same Linux x86-64 executable that runs on Linux, without recompiling it or editing its file on disk.
2. Run as an ordinary Windows user. A Linux reference host may be used during development. The Windows runtime must work independently.
3. Make the supported behavior observable. Publish reproducible application tests, failure cases and measured costs for each execution backend.
4. Keep the local CLI usable offline with existing files and images. Introduce persistent services only when a workload requires them.

Success for the first useful service means starting a pinned Redis image, completing a client write and read, and shutting down cleanly. Persistence and recovery require separate evidence.

The early project excludes arbitrary untrusted images, Linux kernel modules, additional CPU architectures and broad Docker API compatibility. The [roadmap](roadmap.md) sets the order of experiments.
