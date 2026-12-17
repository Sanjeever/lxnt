# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**Phase 0 · M0.3 · 映射 ELF 并建立初始栈。** 参见[加载器要求](docs/phase-0.zh-CN.md#2-加载测试程序)。

## 已验证

- **M0.1，Linux。** [运行 50030818796](https://github.com/Sanjeever/lxnt/actions/runs/50030818796) 使用 GNU binutils 2.42 构建了 `88ca20c` 中的 [hello.s](test/fixtures/hello.s)。Linux 标准输出为 `LXNT\n`，标准错误为 `ok\n`，退出状态为 42。
- **M0.2，macOS arm64。** Go 1.23.12 [加载器测试](internal/loader/elf_test.go)确认下载的基准程序入口为 `0x401000`，包含三个可加载段。加载器可拒绝异常范围、动态映像、错误架构和不可执行的入口。Phase 0 将文件上限设为 16 MiB，可加载段内存上限设为 64 MiB。

## 下一步

1. 检查 Windows 加载器任务。映射各段，验证访问边界、权限和清零行为，测试初始栈对齐及终止项。
2. 评估 Windows 执行后端，再实现系统调用。

## 待验证

Windows 执行、系统调用接管、差分测试和隔离能力均未验证。执行后端及其分发许可待评估。
