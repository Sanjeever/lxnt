# 执行后端

[English](execution-backends.md) · [首页](../README.zh-CN.md)

核心实验是验证 Windows 用户态进程能否以可接受的开销可靠接管 Linux x86-64 系统调用。Linux 的 `syscall` 指令必须先交给 Linux ABI 层处理，避免 Windows 将其解释为 NT 请求。设计不能假设 Windows 会抛出可捕获的异常。

| 路线 | 当前选择 | 需要的证据 |
| --- | --- | --- |
| CPU 模拟 | 优先验证原型，候选为 [Unicorn](https://www.unicorn-engine.org/)。 | 核对 Windows x64 集成、系统调用暂停、内存权限、故障报告和依赖许可条件。 |
| 同架构动态二进制翻译（DBT） | 优先研究的性能路线。 | 测量翻译执行开销，在声明范围内验证直接和间接跳转、故障和代码变化时的控制流。 |
| 静态重写 | 未来可用于受限工作负载优化。 | 界定可提前识别的代码范围和拒绝不支持代码的方式。 |
| 内核辅助 | 未来可选研究。 | 引入驱动前先确认受支持的接口、签名要求和实测收益。 |

## 后端决策

候选后端使用相同的 ELF 测试程序和 ABI 测试。比较冷启动耗时、重复系统调用延迟、计算吞吐和峰值内存，明确记录未支持的情况。模拟器测试为 ABI 提供基准。原生执行与隔离能力分别验收。

## 参考项目

- [Foreign Linux](https://github.com/wishstudio/flinux) 探索在 Windows 用户态翻译执行 Linux 程序。
- [gVisor 执行平台](https://gvisor.dev/docs/architecture_guide/platforms/)将执行与内存操作从应用内核中分离。其 systrap 机制依赖 Linux seccomp。
- [WSL 架构](https://learn.microsoft.com/en-us/previous-versions/windows/desktop/cmdline/wsl-architectural-overview)介绍 WSL 1 使用的内核支持。微软将相关驱动列在[闭源组件](https://learn.microsoft.com/en-us/windows/wsl/opensource)中。

这些项目可供设计参考。复用代码或随 LXNT 分发依赖前，需分别核对许可证。
