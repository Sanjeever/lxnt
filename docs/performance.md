# Performance goals

[简体中文](performance.zh-CN.md) · [Home](../README.md)

These are initial research targets. Publish results only after the workload passes its [compatibility checks](compatibility.md).

| Experiment | Target | Measurement |
| --- | --- | --- |
| CLI startup | < 30 ms | Launch the release build with a local version query and wait for exit. |
| ELF startup | < 10 ms | In an initialized runner, measure from opening the local fixture to its first guest write. Report full process startup separately. |
| Cached container startup | < 100 ms | From CLI launch to first expected output with the image already present and no engine running. |
| Incremental memory | < 20 MiB | Measure the change in private bytes across all LXNT processes per idle container, with a fixed guest and instance count. |
| Idle CLI mode | 0 persistent processes | Stop the last workload and check for residual workers. Record opt-in API and desktop services separately. |

Record hardware, Windows build, backend, commit, workload, concurrency and sample count. Separate cold and warm trials. Report median and p95 timings, peak memory, and raw before/after results on the same machine. For services, include throughput and p99 latency at the same load. Measure syscall-heavy and compute-heavy workloads separately before changing the execution backend.

## Idle Redis memory

On Windows 10.0.26100 x64 (Core i5-10400, 32 GB RAM), the median incremental private memory per idle Redis instance fell from **34.97 to 8.29 MiB** with copy-on-write dynamic pages. The median peak working set for the entire API process through startup of both services fell from 101.60 to 47.92 MiB. The two running containers and their API process together still used a median 84.00 MiB of private memory. The 20 MiB target concerns the increment.

Both builds used Go 1.27.5, the Go interpreter, `CGO_ENABLED=0` and `-trimpath`. The baseline was `807002e`. Each of five trials per build started a fresh `api --pipe --image` process with the pinned [Redis 7.2.11 project](../test/compose.yaml). File caches stayed warm. Compose 2.40.1 created both containers. Docker CLI 27.5.1 started cache, then queue. After creation and one second after each ready log, check the running count with `docker ps` and sample `PrivateMemorySize64` and `PeakWorkingSet64` on the API process. Divide the change from created to both running by two. Run `compose down`, verify an empty container list and stop the API.

| MiB, in trial order | Baseline | Copy on write |
| --- | --- | --- |
| Private increment per instance | 34.94, 34.97, 35.20, 34.56, 34.99 | 7.80, 8.29, 8.42, 7.79, 9.05 |
| Process peak working set through both ready | 100.98, 101.54, 101.89, 102.16, 101.60 | 47.49, 47.92, 48.14, 47.27, 49.46 |

A separate Go heap profile of two ready executions attributed 76% of sampled live bytes to dynamic page allocation. Sharing zero pages alone brought the median increment to 22.70 MiB. Sharing full pages of immutable file snapshots until first write brought it below target. The [mapping tests](../internal/loader/heap_test.go) check write isolation and fault boundaries. These samples cover idle guests with no client traffic. The Go runtime can retain memory after removal.

## Phase 0 baseline

[Run 50061515373](https://github.com/Sanjeever/lxnt/actions/runs/50061515373) used Windows 10.0.26100 amd64, AMD EPYC 7763, Go 1.27.5 and the Go interpreter at `7887d6a`. Each serial run of `hello` checked both streams and status 42. The first observation is separate from the next 100 samples. File caches were left intact.

| Interval | First | Median | p95 |
| --- | ---: | ---: | ---: |
| Open ELF to first write | 0.563 ms | 0.193 ms | 0.551 ms |
| CLI launch to process exit | 10.835 ms | 8.144 ms | 9.011 ms |

One full in-process run allocated 1,118,730 bytes on average. Peak working set remains unmeasured. The [original timer](https://github.com/Sanjeever/lxnt/actions/runs/50061103258) reported a zero median for the first write. The rerun used QueryPerformanceCounter on a different host. Set the variables in [testing](testing.md) and run

```powershell
go test -v -run '^$' -bench '^BenchmarkHello$' -benchmem -benchtime 100x -count 1 -timeout 60s ./internal/runner
```
