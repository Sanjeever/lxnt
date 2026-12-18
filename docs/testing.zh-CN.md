# 测试策略

[English](testing.md) · [首页](../README.zh-CN.md)

## GitHub Actions 上的 Linux 基准

向 `main` 推送或提交拉取请求时，若 Go 代码、Go 依赖、测试程序或工作流有变化，[Linux 基准工作流](../.github/workflows/linux-reference.yml)会自动执行，也可手动触发。Ubuntu x86-64 任务构建[测试程序](../test/fixtures)，记录 ELF 头与工具链，核对原始输出和退出状态。Windows 任务使用同一份产物运行 Go 测试。

在仓库根目录用 GitHub CLI 下载 main 最近一次成功运行的基准。使用前查看 `build.txt` 中的源码版本。

```powershell
$runId = gh run list -R Sanjeever/lxnt --workflow linux-reference.yml --branch main --status success --limit 1 --json databaseId --jq '.[0].databaseId'
gh run download $runId -R Sanjeever/lxnt -n linux-reference-amd64 -D ".tmp/reference-$runId"
```

产物保留 14 天。需要新的可执行文件和配套结果时，可在有工作流执行权限的仓库中运行以下命令。找到目标提交对应的成功运行，将下载命令和目录名中的编号换成新编号。使用 fork 时也要更换仓库名。

```powershell
gh workflow run linux-reference.yml --ref main
gh run list --workflow linux-reference.yml --limit 5
```

将下载的 `hello` 与同批次的 `stdout.bin`、`stderr.bin` 和 `exit.txt` 放在一起。运行 `go test ./...` 执行单元测试。将 `LXNT_REFERENCE` 设为产物目录的绝对路径可一并运行 Linux 基准测试。

```powershell
$env:LXNT_REFERENCE = (Resolve-Path ".tmp/reference-$runId").Path
go build -o .tmp/lxnt.exe ./cmd/lxnt
$env:LXNT_CLI = (Resolve-Path .tmp/lxnt.exe).Path
go test -v -count=1 ./...
```

## 静态 BusyBox

[BusyBox 基准工作流](../.github/workflows/busybox.yml)在自身变更时执行，也可用 `gh workflow run busybox.yml --ref main` 手动触发。工作流直接下载上游 x86-64 musl 版本，核对 SHA-256 并记录 ELF 头和 Linux 系统调用。运行时使用空环境、非 root 用户，且不存在 `/etc/busybox.conf`。Linux 记录 `echo`、`cat` 和空目录下 `ls -a` 的输出及退出状态。对照用例包括普通、无参数和 UTF-8 的 `echo`，二进制管道、空输入和缺失文件的 `cat`，以及空目录的 `ls -a .`。双文件测试会把 Linux 使用的两个文件一起传到 Windows，通过 `--file` 逆序载入，对比 `cat` 的拼接结果和 `ls -a .` 的排序。Windows 单独下载相同摘要的 BusyBox，使用 `lxnt exec` 运行相同参数，逐字节对比两个输出流，并核对退出状态和独立诊断文件。工作流不分发 BusyBox。

## Alpine 用户空间

[Alpine 工作流](../.github/workflows/alpine.yml)按 SHA-256 固定 3.22.8 x86-64 minirootfs，在 Ubuntu 上显式调用其中的 musl 解释器。它记录两个 ELF 的摘要和程序头、动态依赖、子进程跟踪、输出及退出状态。动态 echo 应退出 0。shell 管道应向 `result.bin` 写入 `LXNT\n`，退出 37。用 `gh workflow run alpine.yml --ref main` 可复测。Windows 单独下载同一归档，核对 Linux 记录的两个 ELF 摘要，通过 LXNT 的 Go 解释器显式指定 musl 运行 BusyBox。普通、无参数和 UTF-8 三组 echo 均逐字节对比两个输出流，核对退出状态，并检查诊断文件为空。管道仍在 Linux 上单独验证。

## 差分测试

1. 构建一次 x86-64 测试程序，记录源码版本、构建命令、工具链和 Linux 宿主版本。
2. 在 Linux 上运行，按原始字节分别捕获标准输出和标准错误，记录退出状态或终止信号。
3. 将同一份产物传到 Windows，记录 Windows 版本和执行后端。复现与该测试有关的参数、环境、输入和工作目录。
4. 比较结果。记录差异字节的位置，能定位时保留首个结果不同的系统调用。运行器诊断与两个输出流分开。超时视为失败。

对不确定值编写明确断言。例如，在一次执行中，两次读取同一进程的 PID 应得到相同结果。禁止通过整体规范化输出掩盖差异。

## 测试层次

- 单元测试覆盖寄存器解码、地址边界、错误转换和描述符归属。
- 差分测试覆盖真实 Linux 行为，兼顾成功和失败场景。
- 应用测试固定镜像摘要，验证用户能观察到的操作，例如 Redis 写入后读回。
- 基准测试记录 CPU、宿主版本、后端和样本数。分开测量冷启动和热启动。说明对照组，报告延迟分布、峰值内存和吞吐量。

参考 [Linux Test Project](https://github.com/linux-test-project/ltp) 和 [gVisor 系统调用测试](https://github.com/google/gvisor/tree/master/test/syscalls/linux)筛选用例。记录前置条件和跳过的项目。未经 Windows 实测的用例在该平台上仍属未验证。
