# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**Phase 0 · M0.2 · 加载首个 ELF。** 从[加载器要求](docs/phase-0.zh-CN.md#2-加载测试程序)开始。目前尚无 Windows 运行器。

## 已验证

- **M0.1，Linux 基准。** [Actions 运行 50030818796](https://github.com/Sanjeever/lxnt/actions/runs/50030818796) 使用 GNU binutils 2.42 构建了 `88ca20c` 中的 [hello.s](test/fixtures/hello.s)。生成的 x86-64 ELF64 可执行文件入口为 `0x401000`，包含三个可加载段，无解释器。Linux 标准输出为 `LXNT\n`，标准错误为 `ok\n`，退出状态为 42。

## 下一步

1. 取回[基准产物](docs/testing.zh-CN.md#github-actions-上的-linux-基准)。编写首批加载器测试时初始化 Go 模块。在执行来宾代码前验证入口和段边界。
2. 覆盖截断输入、错误架构和不可执行的入口。随后映射各段，测试清零、权限和栈对齐。
3. 评估 Windows 执行后端，再实现首批系统调用。

## 待验证

Windows 执行、系统调用接管、差分测试和隔离能力均未验证。执行后端及其分发许可待评估。当前没有阻止加载器开发的问题。
