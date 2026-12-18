# LXNT progress

[简体中文](PROGRESS.zh-CN.md) · [Roadmap](docs/roadmap.md) · [Development](docs/development.md)

**Milestone 1 · [Official Alpine on Windows x64](docs/roadmap.md#official-images).** The first gap is a pinned official image and comparable runs. The repository has no `linux/amd64` manifest pin for Alpine, matching Linux baseline or Windows diagnostic from that image. No failed attempt or outstanding CI run for the official image is recorded.

**Pending.** Load the unchanged image, start its default shell on stdin, compare OS information, root listing, pipeline output and status 37 with Linux, then verify the file is absent in a fresh container. Official Redis, nginx and the subsequent Docker workflow remain unverified.

## Resume here

1. On a Linux reference runner, run `docker buildx imagetools inspect docker.io/library/alpine:3.22`. Record the version and the **linux/amd64 manifest digest**, distinct from the multi-platform index. The existing [Alpine job](test/reference/alpine.sh) extracts files from a minirootfs. Rerunning it cannot supply this baseline.
2. With that digest in `$digest`, run `docker run --rm -i docker.io/library/alpine@$digest` twice, feeding the [two roadmap inputs](docs/roadmap.md#official-images) separately. Capture both streams and each exit status. Prepare a local OCI layout with the original manifest, config and layers and verify the digest.
3. On Windows, build with `.\verify.ps1`. Set `$digest` to the same digest and run `.\.tmp\lxnt.exe run --digest $digest .tmp/alpine-oci` with the same stdin bytes for each check. Keep [diagnostics](cmd/lxnt/main.go) separate via `LXNT_DIAGNOSTICS` (new path per run). Capture the first exact failure to decide which layer to investigate.

**Code inspection.** [Manifest resolution](internal/oci/layout.go) precedes [command validation](internal/oci/process.go), which rejects paths like `/bin/sh`. [Layer assembly](internal/oci/layer.go) requires regular files at the root with restricted modes and ownership.

**Hypothesis.** Command validation may stop startup before assembly. The first failure is unknown until the pinned run.

## Verified

[CI at 3a6a1cd](https://github.com/Sanjeever/lxnt/actions/runs/50274338294) passed on Ubuntu 24.04 and [Windows Server 2025 x64](https://github.com/Sanjeever/lxnt/actions/runs/50274338294/job/155064501337) with LXNT's Go interpreter on Windows. These are regression baselines for trusted inputs. LXNT has [no sandbox](docs/security.md).

- [Alpine 3.22.8 minirootfs](test/reference/guests.json) supplied musl and BusyBox. The [explicit interpreter pipeline](internal/runner/apps_test.go) wrote `LXNT\n` to `result.bin` and exited 37.
- The [two-layer test image](docs/testing.md#local-oci-image) ran repeatedly with fresh state and exit 28. [Redis recovery](internal/runner/redis_test.go) read back `saved` from a volume using a [four-ELF layout](internal/runner/image_test.go).
- [Compose](docs/testing.md#docker-cli) discovered the test services from the host. Guest DNS and cross-container traffic remain unverified. [BuildKit](docs/testing.md#buildkit), [portable CLI](docs/testing.md#portable-cli), [client probes](docs/testing.md#python-client) and [measurements](docs/performance.md) retain their documented scope.
