# Testing strategy

[简体中文](testing.zh-CN.md) · [Home](../README.md)

## Differential tests

1. Build an x86-64 fixture once. Record its source revision, build command, toolchain and Linux host version.
2. Run it on Linux and capture stdout and stderr as separate byte streams, plus the exit status or terminating signal.
3. Transfer the same artifact to Windows. Record the Windows build and selected backend. Reproduce the arguments, environment, input and working directory relevant to the test.
4. Compare the observations. Preserve byte offsets and the first differing syscall result when available. Keep runner diagnostics outside both streams. Treat a timeout as a failure.

Use explicit assertions for nondeterministic values. For example, check that two reads of the same process ID agree within one run. Never normalize an entire output stream to hide a mismatch.

## Test layers

- Unit tests cover register decoding, address bounds, error translation and descriptor ownership.
- Differential fixtures cover real Linux behavior. Include failures and successful calls.
- Application tests pin the image digest and exercise a user-visible operation, such as a Redis write followed by a read.
- Benchmarks record CPU, host build, backend and sample count. Separate cold and warm runs. Report latency distributions, peak memory and throughput with a named baseline.

Use [Linux Test Project](https://github.com/linux-test-project/ltp) and [gVisor syscall tests](https://github.com/google/gvisor/tree/master/test/syscalls/linux) to find relevant cases. Record prerequisites and skipped cases. A test that has never run on Windows remains unverified there.
