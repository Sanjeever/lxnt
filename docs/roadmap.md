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

Keep earlier workloads in regression coverage. Revisit distribution and integrations when they block the active workflow.

## Existing projects

After the four official image checks, reproduce an existing Linux project under the [same product constraints](vision.md). Establish its Linux result, then use the first reproducible Windows difference to choose the next fix. Continue through the whole user operation. Follow the [selection rules](../AGENTS.md#choose-work-in-continuous-development) again when it passes.

The first reference is Docker's [PostgreSQL and Adminer Compose project](https://github.com/docker-library/docs/blob/62b61480e2ee79e7e000a41a00a1700ba98f5286/postgres/compose.yaml). It combines a host-facing web application with a database on the Compose network. The earlier Alpine probe connected to two independent services from inside that network.

Use the upstream file unchanged with stock Docker CLI and Compose. In an isolated test image store on each host, pull these official `linux/amd64` manifests by digest and tag them locally with the names the file uses. Verify the resolved images. Configure the test engine to restrict published ports to loopback before startup. Preserve the [security boundaries](security.md) and use disposable test data.

| Service | Image version | Manifest digest |
| --- | --- | --- |
| `db` | postgres 19.0 | `sha256:daf0de86e8e4383cbd4ed02785a77d0e86968feb0610c6e928720394a5d1f372` |
| `adminer` | adminer 6.3.2 | `sha256:ef2a70227480e583703dd78f3b2bdc47d2a74053599c3110e36e11c889028248` |

1. Start with fresh data using `docker compose up -d --pull never`. Let the original database entrypoint initialize PostgreSQL. Preserve the environment, shared memory setting, restart policies and port mapping.
2. From the host, open Adminer on `127.0.0.1:8080`, log in to PostgreSQL at `db`, commit a distinctive row and read it back through Adminer. A login page or a direct SQL probe alone leaves this operation open.
3. Run `docker compose restart db`. Reconnect through Adminer and read the committed row before writing again. This checks restart with the same container. Report replacement and crash recovery separately.
4. Check both services' logs. Run `docker compose down -v` and verify removal of the project containers, network and attached anonymous volumes, and reuse of the host port.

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
