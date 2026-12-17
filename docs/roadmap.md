# Roadmap

[简体中文](roadmap.zh-CN.md) · [Home](../README.md)

Phases 0–2 build the Linux runtime, 3–5 the container engine, and 6–8 the Docker-compatible developer experience. See [progress](../PROGRESS.md) for the current milestone. Advance when the listed behaviors have reproducible evidence. Keep independent research moving when a check is blocked.

| Phase | Goal | Acceptance evidence |
| --- | --- | --- |
| 0 | [First ELF](phase-0.md) | Run the same single-threaded fixture on Linux and Windows. Match both output streams, exit status and error cases. Record backend limitations. |
| 1 | Static BusyBox | Run selected applets such as `echo`, `cat` and `ls` against a controlled root. Compare bytes, errors and file metadata with Linux. |
| 2 | Alpine user space | Load musl and shared libraries. Execute a shell pipeline with child processes, redirection and a checked exit status. |
| 3 | OCI images | Resolve a pinned [OCI image](https://github.com/opencontainers/image-spec), verify its layers, apply whiteouts and run its configured command. Show that separate runs have independent writable state. |
| 4 | Network services | Serve a local HTTP request, then start Redis, write and read a key, shut down and verify port cleanup. Check persistence separately. |
| 5 | Container workflows | Start, inspect, stop and remove a service. Check logs, bind mounts, volumes, port mappings, resource limits and cleanup with no idle CLI daemon. |
| 6 | Docker clients | Select an LXNT context in an unmodified Docker CLI. Run a pinned two-service Compose project, check service discovery and logs, then tear it down. Record client and API versions. |
| 7 | Image builds | Build a pinned Dockerfile, run the resulting image and repeat with a warm cache. Evaluate BuildKit and document any external worker requirement. |
| 8 | Distribution and integrations | Install on a clean Windows host, run a supported project and uninstall cleanly. Evaluate single-file delivery, LXNT Desktop, IDE and SDK clients against the same engine. |

## Parallel research questions

Evaluate [execution cost](execution-backends.md) early with a fixed workload. Keep the emulator available for comparisons while testing DBT. Review [isolation](security.md) before expanding the trust model. Neither milestone depends on a calendar estimate.
