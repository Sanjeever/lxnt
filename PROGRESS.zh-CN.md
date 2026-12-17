# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**Phase 0 · M0.9 · 测量[解释器启动开销](internal/runner/benchmark_test.go)。**

## 已验证

- **M0.1，Linux。** [运行 50030818796](https://github.com/Sanjeever/lxnt/actions/runs/50030818796) 使用 GNU binutils 2.42 构建了 `88ca20c` 中的 [hello.s](test/fixtures/hello.s)。Linux 标准输出为 `LXNT\n`，标准错误为 `ok\n`，退出状态为 42。
- **M0.2，macOS arm64 和 [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50057641918)。** Go 1.23.12 和 1.27.5 [加载器测试](internal/loader/elf_test.go)确认下载的基准程序入口为 `0x401000`，包含三个可加载段。加载器可拒绝异常范围、动态映像、错误架构和不可执行的入口。Phase 0 将文件上限设为 16 MiB，可加载段内存上限设为 64 MiB。
- **M0.3，macOS arm64 和 [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50058116331)。** [映射测试](internal/loader/memory_test.go)覆盖段的精确边界、权限、清零和 1 MiB 栈。栈中包含一个参数、空环境及带终止项的辅助向量。
- **M0.4，macOS arm64 和 [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50058894477)。** [CPU 测试](internal/cpu/cpu_test.go)覆盖系统调用暂停、恢复执行、故障和循环指令上限。已禁用 cgo 交叉编译 Windows amd64 测试程序。
- **M0.5，macOS arm64 和 [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50059277603)。** [ABI 测试](internal/linux/registers_test.go)覆盖六个参数和有符号返回值，并验证基准程序能恢复执行。
- **M0.6，macOS arm64 和 [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50060124146)。** [运行器测试](internal/runner/exec_test.go)核对了六个 [Linux 基准产物](https://github.com/Sanjeever/lxnt/actions/runs/50059674363)，两个输出流和退出状态全部一致。解释器每次运行最多执行一百万条指令。
- **M0.7–8，macOS arm64 和 [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50060715464)。** [CLI 测试](internal/runner/exec_test.go)核对六个程序，结果与 Linux 一致。异常输入返回 125，诊断单独保存。

## 下一步

1. 用 QueryPerformanceCounter 在 Windows 复测。[运行 50061103258](https://github.com/Sanjeever/lxnt/actions/runs/50061103258) 中原计时器测得的首次写入中位数为零。
2. 测量解释器开销，记录运行静态 BusyBox 前的差距。

## 待验证

峰值工作集、DBT 性能和隔离能力均未验证。
