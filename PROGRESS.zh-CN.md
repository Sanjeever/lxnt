# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**Phase 0 · M0.4 · 在 Windows 验证 [Go 解释器](docs/execution-backends.zh-CN.md)。**

## 已验证

- **M0.1，Linux。** [运行 50030818796](https://github.com/Sanjeever/lxnt/actions/runs/50030818796) 使用 GNU binutils 2.42 构建了 `88ca20c` 中的 [hello.s](test/fixtures/hello.s)。Linux 标准输出为 `LXNT\n`，标准错误为 `ok\n`，退出状态为 42。
- **M0.2，macOS arm64 和 [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50057641918)。** Go 1.23.12 和 1.27.5 [加载器测试](internal/loader/elf_test.go)确认下载的基准程序入口为 `0x401000`，包含三个可加载段。加载器可拒绝异常范围、动态映像、错误架构和不可执行的入口。Phase 0 将文件上限设为 16 MiB，可加载段内存上限设为 64 MiB。
- **M0.3，macOS arm64 和 [Windows amd64](https://github.com/Sanjeever/lxnt/actions/runs/50058116331)。** [映射测试](internal/loader/memory_test.go)覆盖段的精确边界、权限、清零和 1 MiB 栈。栈中包含一个参数、空环境及带终止项的辅助向量。
- **M0.4，macOS arm64。** [CPU 测试](internal/cpu/cpu_test.go)覆盖基准程序系统调用暂停、注入结果、恢复执行、故障和循环指令上限。已禁用 cgo 交叉编译 Windows amd64 测试程序。

## 下一步

1. 检查 Windows CPU 测试。
2. 解码 Linux 寄存器参数并交付系统调用结果。

## 待验证

Windows 执行、系统调用接管、差分测试和隔离能力均未验证。
