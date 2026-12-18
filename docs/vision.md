# Project vision

[简体中文](vision.zh-CN.md) · [Home](../README.md)

LXNT aims to make Windows a first-class platform for Linux containers. The long-term product goal is a native alternative to Docker Desktop for developers who want to run existing Linux workloads without WSL, a VM or a Linux kernel.

## Three outcomes

1. **Linux runtime.** Run an unmodified ELF with `lxnt exec`. Keep the Linux ABI reusable across execution backends.
2. **Container engine.** Let a developer pull an OCI image and start a service with `lxnt run`. LXNT owns container lifecycle, storage, networking and resource controls.
3. **Docker compatibility.** Let a developer point a stock Docker CLI at LXNT and run an existing Compose project unchanged. Publish the exact API versions, commands and workloads that pass. Include image builds from Dockerfiles in the long-term scope.

These examples describe the intended experience. [Progress](../PROGRESS.md) tracks what works today.

## Design priorities

1. Accept the same Linux x86-64 executable that runs on Linux, without recompiling it or editing its file on disk.
2. Run as an ordinary Windows user. A Linux reference host may be used during development. The Windows runtime must work independently.
3. Make the supported behavior observable. Publish reproducible application tests, failure cases and measured costs for each execution backend.
4. Keep the local CLI usable offline with existing files and images. Introduce persistent services only when a workload requires them.
5. Aim for a single executable and a daemonless CLI. Document additional runtime dependencies when measurements or licensing justify them. Start the API service and future LXNT Desktop UI on demand.

Measure progress with unmodified official images and existing developer workflows. Report what runs on Windows, how to reproduce it and which behavior still blocks the next workload. Verify persistence and recovery separately from a successful client request.

The early project excludes arbitrary untrusted images, Linux kernel modules, additional CPU architectures and broad Docker API compatibility. The [roadmap](roadmap.md) sets the order of experiments.
