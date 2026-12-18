# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Alpine and Redis passed on Windows x64. [Milestone 3 · Official nginx](docs/roadmap.md#official-images) needs its first comparison.** The original master and workers, repeated HTTP responses, logs, reload, graceful stop, removal, port reuse and a read-only mounted page remain unverified. Docker workflows follow nginx.

## Resume here

1. Pin an official `nginx:alpine` version and its `linux/amd64` manifest digest. Preserve the original config and layers like the [Redis comparison](.github/workflows/official-redis.yml).
2. Compare the original entrypoint and master/worker configuration on Linux and Windows. Publish a loopback port and record the first startup diagnostic or HTTP result.

## Verified

The [official Redis 7.2.11 Alpine comparison](https://github.com/Sanjeever/lxnt/actions/runs/50332521617) at `9248561` used `linux/amd64` manifest `sha256:1cd18c9774579b583415e2a1ce464f183e5ed15203c5d8195dcfc6b9dc710cd1` with the original `docker-entrypoint.sh redis-server`. [Linux Docker](https://github.com/Sanjeever/lxnt/actions/runs/50332521617/job/155263671472) and [Windows LXNT](https://github.com/Sanjeever/lxnt/actions/runs/50332521617/job/155263837738) matched on SET, GET, SAVE and SHUTDOWN NOSAVE. Both checked logs, exit 0 and removal twice. A replacement reused `127.0.0.1:16379` and the volume at `/data`, loaded one key and returned `LXNT` after an unsaved overwrite.

[Reproduce](docs/testing.md#official-redis-on-windows) with the [pinned script](test/reference/official-redis.sh). Windows used the Go interpreter with 100 million instructions per container and a private guest-owned volume. Both stderr streams were empty. Redis logged an unavailable IPv6 socket, a reduction to 992 clients and unsupported cache reclamation. The [earlier SAVE failure](https://github.com/Sanjeever/lxnt/actions/runs/50332181391) came from applying the underlying directory's permissions to the mounted volume. This check uses the LXNT CLI on Windows. Docker client acceptance remains open.

The [official Alpine 3.22.8 comparison](https://github.com/Sanjeever/lxnt/actions/runs/50326282292) at `e1d3637` used the [pinned script](test/reference/official-alpine.sh) and `linux/amd64` manifest `sha256:9db2934886712d877c932e07249c75a59e6ca27adfbccc05261987a17bef2d63`. [Linux](https://github.com/Sanjeever/lxnt/actions/runs/50326282292/job/155241915522) and [Windows](https://github.com/Sanjeever/lxnt/actions/runs/50326282292/job/155242033048) ran the original `/bin/sh` with identical stdin. Both printed the OS information, root listing and `LXNT` from the pipeline through `/tmp/lxnt-check`, then exited 37. Fresh containers found the file absent and exited 0. Both output streams matched byte for byte and Windows diagnostics were empty.

The [push regression](https://github.com/Sanjeever/lxnt/actions/runs/50326528479) repeated both checks. [Reproduce](docs/testing.md#official-alpine-on-windows) with the `official-alpine` artifact and `bash test/reference/official-alpine.sh lxnt`. The default `run` budget is now two million instructions. Adding `--instructions 1000000` to the CLI invocation reproduces the [previous stop in child 6](https://github.com/Sanjeever/lxnt/actions/runs/50325903544).

At `8a7a88d`, the [Redis](https://github.com/Sanjeever/lxnt/actions/runs/50332920757) and [Alpine](https://github.com/Sanjeever/lxnt/actions/runs/50332920846) push regressions and [full CI](https://github.com/Sanjeever/lxnt/actions/runs/50332920793) passed on Ubuntu 24.04 and [Windows Server 2025 x64](https://github.com/Sanjeever/lxnt/actions/runs/50332920793/job/155265283178) with LXNT's Go interpreter. Local macOS arm64 verification compared 30 fixtures and cross-compiled the Windows binaries. These checks use trusted inputs. LXNT has [no sandbox](docs/security.md).

- [Alpine 3.22.8 minirootfs](test/reference/guests.json) supplied musl and BusyBox. The [explicit interpreter pipeline](internal/runner/apps_test.go) wrote `LXNT\n` to `result.bin` and exited 37.
- The [two-layer test image](docs/testing.md#local-oci-image) ran repeatedly with fresh state and exit 28. [Redis recovery](internal/runner/redis_test.go) read back `saved` from a volume using a [four-ELF layout](internal/runner/image_test.go).
- [Compose](docs/testing.md#docker-cli) discovered the test services from the host. Guest DNS and cross-container traffic remain unverified. [BuildKit](docs/testing.md#buildkit), [portable CLI](docs/testing.md#portable-cli), [client probes](docs/testing.md#python-client) and [measurements](docs/performance.md) retain their documented scope.
