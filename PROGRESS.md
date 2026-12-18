# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Milestone 1 · [Official Alpine on Windows x64](docs/roadmap.md#official-images) is blocked before shell startup.** The [comparison at eaf3e41](https://github.com/Sanjeever/lxnt/actions/runs/50319884941) used [Alpine 3.22.8](test/reference/official-alpine.sh), pinned to the `linux/amd64` manifest `sha256:9db2934886712d877c932e07249c75a59e6ca27adfbccc05261987a17bef2d63`.

[Linux](https://github.com/Sanjeever/lxnt/actions/runs/50319884941/job/155219651673) printed the OS information, root listing and `LXNT`, then exited 37. The fresh container exited 0. Both [Windows attempts](https://github.com/Sanjeever/lxnt/actions/runs/50319884941/job/155219753253) exited 125 with empty guest streams and the same runtime diagnostic.

```text
lxnt: execution failed: expected an explicit executable path in the guest root, got "/bin/sh"
```

macOS arm64 reproduced the same rejection using the Linux artifact. The two Windows checks remain open. Official Redis, nginx and Docker workflows are pending.

## Resume here

1. [Reproduce](docs/testing.md#official-alpine-on-windows) with the `official-alpine` artifact from run `50319884941` and `bash test/reference/official-alpine.sh lxnt`. If expired, dispatch `gh workflow run official-alpine.yml --ref main` and check the SHA.
2. Reduce the failure to an OCI regression test. [Command validation](internal/oci/process.go) rejects nested paths before [layer assembly](internal/oci/layer.go). The image config specifies `/bin/sh` and the layer contains `bin/sh -> /bin/busybox`. Resolve paths within the guest root and preserve the original command. Keep host paths inaccessible.
3. After each fix, rerun the dedicated comparison on the pushed revision and inspect both attempts. Standard CI exercises a separate [minirootfs](test/reference/alpine.sh).

## Verified

[CI at f8a9855](https://github.com/Sanjeever/lxnt/actions/runs/50319476320) passed on Ubuntu 24.04, [macOS](https://github.com/Sanjeever/lxnt/actions/runs/50319476320/job/155218219903) and [Windows Server 2025 x64](https://github.com/Sanjeever/lxnt/actions/runs/50319476320/job/155218365568). macOS compared 30 fixtures and cross-compiled the Windows binaries. Windows ran the full suite with LXNT's Go interpreter. These are regression baselines for trusted inputs. LXNT has [no sandbox](docs/security.md).

- [Alpine 3.22.8 minirootfs](test/reference/guests.json) supplied musl and BusyBox. The [explicit interpreter pipeline](internal/runner/apps_test.go) wrote `LXNT\n` to `result.bin` and exited 37.
- The [two-layer test image](docs/testing.md#local-oci-image) ran repeatedly with fresh state and exit 28. [Redis recovery](internal/runner/redis_test.go) read back `saved` from a volume using a [four-ELF layout](internal/runner/image_test.go).
- [Compose](docs/testing.md#docker-cli) discovered the test services from the host. Guest DNS and cross-container traffic remain unverified. [BuildKit](docs/testing.md#buildkit), [portable CLI](docs/testing.md#portable-cli), [client probes](docs/testing.md#python-client) and [measurements](docs/performance.md) retain their documented scope.
