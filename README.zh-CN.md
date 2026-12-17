# LXNT

[English](README.md)

LXNT（Linux on Windows NT）旨在让 Windows 直接运行未经修改的 Linux x86-64 二进制程序和 OCI 容器镜像，无需 WSL、虚拟机或 Linux 内核。Linux ABI 兼容层和运行时主体计划使用 Go 实现。

**项目处于设计阶段。** 当前仓库收录项目计划，尚无可执行程序、已支持的镜像或经过验证的安全隔离能力。

## 首个里程碑

在 Linux 和 Windows 上运行同一个静态链接 ELF，逐字节比较标准输出、标准错误，并核对退出状态。Windows 端先用 CPU 模拟器验证兼容层，再通过独立实验评估同架构动态二进制翻译。

从 [Phase 0 实施计划](docs/phase-0.zh-CN.md) 开始。文档定义了首个测试程序、原型范围和验收条件。

## 项目导航

| 问题 | 文档 |
| --- | --- |
| LXNT 希望支持哪些工作负载？ | [项目愿景](docs/vision.zh-CN.md) |
| Linux 请求如何交给 Windows 处理？ | [系统架构](docs/architecture.zh-CN.md) |
| 如何执行来宾指令？ | [执行后端](docs/execution-backends.zh-CN.md) |
| 系统调用要保留哪些行为？ | [Linux ABI](docs/linux-abi.zh-CN.md) |
| 如何验证兼容性？ | [测试策略](docs/testing.zh-CN.md) |
| 当前可以信任哪些输入？ | [安全边界](docs/security.zh-CN.md) |
| 跑通第一个 ELF 后做什么？ | [路线图](docs/roadmap.zh-CN.md) |

参与开发前请阅读 [AGENTS.md 中文版](AGENTS.zh-CN.md)。

## 致谢

感谢以下项目的开发者探索运行 Linux 程序的不同路径，并公开分享他们的成果。

- [Foreign Linux](https://github.com/wishstudio/flinux) 展示了如何通过动态二进制翻译和系统调用模拟，在 Windows 用户态运行 Linux 二进制程序。
- [gVisor](https://github.com/google/gvisor) 启发我们将用 Go 实现的 Linux 语义与执行来宾代码的平台分开设计。
- [WSL 1 团队](https://learn.microsoft.com/en-us/previous-versions/windows/desktop/cmdline/wsl-architectural-overview) 公开介绍了 Windows NT 如何处理 Linux 系统调用，以及实现 `fork` 时遇到的难题。
- [Unicorn Engine](https://github.com/unicorn-engine/unicorn) 提供带 Go 绑定的 CPU 模拟器，我们计划在首个 ELF 实验中评估它。

## 许可证

[MIT](LICENSE)
