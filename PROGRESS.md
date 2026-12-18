# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Milestone 1 passed. [Milestone 2 · Official Redis on Windows x64](docs/roadmap.md#official-images) needs its first comparison.** The existing Redis tests use a project-built image. Startup with the original `redis:alpine` entrypoint, loopback requests, logs, clean stop, removal, port reuse and volume recovery remain open. Official nginx and Docker workflows follow Redis.

## Resume here

1. Pin an official `redis:alpine` version and its `linux/amd64` manifest digest. Preserve the original config and layers like the [Alpine comparison](.github/workflows/official-alpine.yml).
2. Run the original startup on Linux and Windows with a published loopback port. Record the first diagnostic or client result before selecting a fix.

## Verified

The [official Alpine 3.22.8 comparison](https://github.com/Sanjeever/lxnt/actions/runs/50326282292) at `e1d3637` used the [pinned script](test/reference/official-alpine.sh) and `linux/amd64` manifest `sha256:9db2934886712d877c932e07249c75a59e6ca27adfbccc05261987a17bef2d63`. [Linux](https://github.com/Sanjeever/lxnt/actions/runs/50326282292/job/155241915522) and [Windows](https://github.com/Sanjeever/lxnt/actions/runs/50326282292/job/155242033048) ran the original `/bin/sh` with identical stdin. Both printed the OS information, root listing and `LXNT` from the pipeline through `/tmp/lxnt-check`, then exited 37. Fresh containers found the file absent and exited 0. Both output streams matched byte for byte and Windows diagnostics were empty.

The [push regression](https://github.com/Sanjeever/lxnt/actions/runs/50326528479) repeated both checks. [Reproduce](docs/testing.md#official-alpine-on-windows) with the `official-alpine` artifact and `bash test/reference/official-alpine.sh lxnt`. The default `run` budget is now two million instructions. Adding `--instructions 1000000` to the CLI invocation reproduces the [previous stop in child 6](https://github.com/Sanjeever/lxnt/actions/runs/50325903544).

[Full CI at e1d3637](https://github.com/Sanjeever/lxnt/actions/runs/50326282582) passed on Ubuntu 24.04 and [Windows Server 2025 x64](https://github.com/Sanjeever/lxnt/actions/runs/50326282582/job/155242148910) with LXNT's Go interpreter. Local macOS arm64 verification compared 30 fixtures and cross-compiled the Windows binaries. These checks use trusted inputs. LXNT has [no sandbox](docs/security.md).

- [Alpine 3.22.8 minirootfs](test/reference/guests.json) supplied musl and BusyBox. The [explicit interpreter pipeline](internal/runner/apps_test.go) wrote `LXNT\n` to `result.bin` and exited 37.
- The [two-layer test image](docs/testing.md#local-oci-image) ran repeatedly with fresh state and exit 28. [Redis recovery](internal/runner/redis_test.go) read back `saved` from a volume using a [four-ELF layout](internal/runner/image_test.go).
- [Compose](docs/testing.md#docker-cli) discovered the test services from the host. Guest DNS and cross-container traffic remain unverified. [BuildKit](docs/testing.md#buildkit), [portable CLI](docs/testing.md#portable-cli), [client probes](docs/testing.md#python-client) and [measurements](docs/performance.md) retain their documented scope.
