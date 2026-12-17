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
