# Roadmap

[简体中文](roadmap.zh-CN.md) · [Home](../README.md)

All milestones are planned. Each row describes an observable result. A passing workload establishes support for the tested configuration and operations.

| Phase | Goal | Acceptance evidence |
| --- | --- | --- |
| 0 | [First ELF](phase-0.md) | Run the same single-threaded fixture on Linux and Windows. Match both output streams, exit status and error cases. Record backend limitations. |
| 1 | Static BusyBox | Run selected applets such as `echo`, `cat` and `ls` against a controlled root. Compare bytes, errors and file metadata with Linux. |
| 2 | Alpine user space | Load musl and shared libraries. Execute a shell pipeline with child processes, redirection and a checked exit status. |
| 3 | OCI images | Resolve a pinned [OCI image](https://github.com/opencontainers/image-spec), verify its layers, apply whiteouts and run its configured command. Show that separate runs have independent writable state. |
| 4 | Network services | Serve a local HTTP request, then start Redis, write and read a key, shut down and verify port cleanup. Check persistence separately. |
| 5 | Container workflows | Exercise lifecycle commands, logs, mounts and resource limits. Validate specific Docker API and Compose workflows as they are implemented. |

## Parallel research questions

Evaluate [execution cost](execution-backends.md) early with a fixed workload. Keep the emulator available for comparisons while testing DBT. Review [isolation](security.md) before expanding the trust model. Neither milestone depends on a calendar estimate.
