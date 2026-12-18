# Testing strategy

[简体中文](testing.zh-CN.md) · [Home](../README.md)

## Linux reference on GitHub Actions

The [Linux reference workflow](../.github/workflows/linux-reference.yml) runs on changes to Go code, Go dependencies, fixtures or the workflow in pushes to `main` and pull requests. It also supports manual dispatch. Ubuntu x86-64 builds the [fixtures](../test/fixtures), records the ELF headers and toolchain, and checks the raw streams and status. A Windows job runs the Go tests with that artifact.

Download the latest successful reference on `main` from the repository root with GitHub CLI. Inspect the source revision in `build.txt` before using the artifact.

```powershell
$runId = gh run list -R Sanjeever/lxnt --workflow linux-reference.yml --branch main --status success --limit 1 --json databaseId --jq '.[0].databaseId'
gh run download $runId -R Sanjeever/lxnt -n linux-reference-amd64 -D ".tmp/reference-$runId"
```

Artifacts are retained for 14 days. To produce a fresh pair of executable and observations, run the following in a repository where you can dispatch workflows. Select the successful run for your intended commit and substitute its ID in the download command, including the directory name. For a fork, change the repository too.

```powershell
gh workflow run linux-reference.yml --ref main
gh run list --workflow linux-reference.yml --limit 5
```

Keep `hello`, `stdout.bin`, `stderr.bin` and `exit.txt` together. Run `go test ./...` for unit tests. Set `LXNT_REFERENCE` to the absolute artifact directory to include the Linux reference tests.

```powershell
$env:LXNT_REFERENCE = (Resolve-Path ".tmp/reference-$runId").Path
go build -o .tmp/lxnt.exe ./cmd/lxnt
$env:LXNT_CLI = (Resolve-Path .tmp/lxnt.exe).Path
go test -v -count=1 ./...
```

## Static BusyBox

The [BusyBox reference workflow](../.github/workflows/busybox.yml) runs on changes to that workflow or via `gh workflow run busybox.yml --ref main`. It downloads the upstream x86-64 musl build directly, verifies SHA-256 and logs the ELF headers and Linux syscall trace. It uses an empty environment and a non-root user with no `/etc/busybox.conf`. Linux records both streams and status for `echo`, `cat` and `ls -a` in an empty directory. Comparisons cover plain, empty and UTF-8 `echo` invocations, `cat` with a binary pipe, EOF and a missing file, and `ls -a .` in an empty directory. Two further cases transfer the original input files to Windows and import them in reverse order with `--file` to check concatenation and directory sorting. Windows downloads BusyBox separately, checks the same digest, runs the same arguments with `lxnt exec`, compares both streams byte for byte and checks the status and separate diagnostics file. The workflow does not redistribute BusyBox.

## Alpine user space

The [Alpine workflow](../.github/workflows/alpine.yml) pins the 3.22.8 x86-64 minirootfs by SHA-256 and invokes its musl interpreter explicitly on Ubuntu. It logs both ELF digests, program headers, dynamic dependencies and child processes, and checks the output and status. Dynamic echo should exit 0. The shell pipeline should redirect `LXNT\n` to `result.bin` and exit 37. Reproduce with `gh workflow run alpine.yml --ref main`. Windows downloads the same archive, verifies both ELF digests against Linux and runs BusyBox with LXNT's Go interpreter and the explicit musl path. For plain, empty and UTF-8 echo, the job compares both streams and exit status against the Linux artifact and requires an empty diagnostics file. The pipeline still runs on Linux alone.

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
