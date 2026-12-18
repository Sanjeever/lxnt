# Roadmap

[简体中文](roadmap.zh-CN.md) · [Home](../README.md)

## Official images

Run existing Linux workloads on Windows x64 as an ordinary user without WSL, a VM or a Linux kernel. The first row with any unmet check is the active milestone. Advance automatically in order once all checks in that row have reproducible end-to-end evidence and the [required verification](development.md#verify-and-commit) passes.

| Milestone | Acceptance on Windows |
| --- | --- |
| 1. Alpine | Start the image's default shell with stdin. Read `/etc/os-release`, list `/`, run a pipeline through `/tmp` and check output and exit status against Linux. Start a fresh container and verify the file is gone. |
| 2. Redis | Start `redis:alpine` with its original entrypoint and command. Use a host client on a published loopback port for `SET` and `GET`. Check logs, clean stop, removal and port reuse. Save to a volume and read the saved value from a replacement container. |
| 3. nginx | Start `nginx:alpine` with its original entrypoint, command and master/worker configuration. Verify repeated HTTP 200 responses and the expected page, access logs, a successful reload, graceful stop, removal and port reuse. Repeat with a read-only mounted page and verify its contents. |
| 4. Docker workflows | Point a stock Docker CLI at LXNT. Pull all three images from an empty image store and repeat the checks with `docker run`. Use `docker compose up` to start the services, reach them by service name from Alpine, then verify logs, `docker compose down` and cleanup. |

Pin a version and the official `linux/amd64` manifest digest for each image. Compare the same image, original startup configuration and inputs on Linux and Windows. For milestones 1–3, a local OCI layout preserving the original manifest, config and layers is sufficient. Record registry and Docker CLI results separately.

Extracted binaries, custom or repacked images, entrypoint overrides, single-process nginx and focused tests are diagnostic evidence only. Never substitute easier inputs, omit a failing case or relax comparisons to pass. Keep the original failure reproducible across any necessary input refresh and revalidate the affected checks.

Automate each check as it becomes runnable. Feed the following stdin to Alpine's default shell on both hosts. Compare stdout, stderr and exit status (37). Then feed `test ! -e /tmp/lxnt-check` to a fresh container on each host and require exit 0.

```sh
set -e
cat /etc/os-release
ls /
printf 'LXNT\n' | cat > /tmp/lxnt-check
cat /tmp/lxnt-check
exit 37
```

Keep earlier workloads in regression coverage. After these milestones, select the next gap from a reproducible failure in an existing Linux project following the [vision](vision.md). Revisit distribution and integrations when they block that workflow.

## Prototype milestones

Phases 0–7 established the capabilities below with specific fixtures. Phase 8 is paused. Preserve its [verified results](../PROGRESS.md#verified) while official images take priority.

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

## Performance and isolation

Measure [execution cost](execution-backends.md) when it limits a target workload. Keep the interpreter as a baseline for DBT. Review [isolation](security.md) before expanding the trust model. Official image compatibility does not establish a sandbox.
