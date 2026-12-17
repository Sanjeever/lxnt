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
