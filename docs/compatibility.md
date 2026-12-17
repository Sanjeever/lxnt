# Compatibility evidence

[简体中文](compatibility.zh-CN.md) · [Home](../README.md)

The [progress record](../PROGRESS.md) summarizes the current result. This page defines the evidence required to make a support claim. Derive future compatibility tables from reproducible tests.

| Scope | Record | Verify independently |
| --- | --- | --- |
| Linux ABI | Architecture, syscall, arguments, fixture and backend | Return value, errno, memory changes, partial results and resource lifetime |
| ELF application | Build or digest, loader, libraries and flags | Startup, meaningful operation, failures and shutdown |
| OCI service | Image digest, command, mounts, ports and limits | Readiness, client request, cleanup, persistence and recovery where applicable |
| Docker workflow | CLI, API and Compose versions, project and engine configuration | Commands, exit codes, inspect results, networking and teardown |

Use **verified** for observations that pass the named checks, **partial** for a tested subset with explicit gaps, and **unverified** where evidence is missing. Report known failures with a reproducer. For example, a Redis round trip establishes basic request handling. Restart recovery needs a separate test that reads back previously committed data.

Keep Linux reference results separate from Windows results and identify the execution backend. A successful emulator test cannot establish DBT performance or the safety of running untrusted images.
