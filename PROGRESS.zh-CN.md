# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**Phase 3 · OCI 镜像。** 运行按摘要固定的本地 Linux amd64 镜像。

## 已验证

- **本地 OCI 验证。** Windows 10.0.26100 x64 上的 Go 解释器与 [Linux 原生 ELF](https://github.com/Sanjeever/lxnt/actions/runs/50207413574) 结果一致。[双层镜像示例](README.zh-CN.md#运行本地-oci-示例)复用同一份镜像运行两次，通过 CLI 运行两次，均输出 `OK`、退出 28。标准验证现覆盖 22 个 ELF 用例。

- **Phase 2。** Windows 10.0.26100 x64 上的 Go 解释器与 `13f9b0c` 的 [Linux 和 Windows CI](https://github.com/Sanjeever/lxnt/actions/runs/50206743696) 一致。Alpine 3.22.8 musl 在 shell 子进程中加载 BusyBox `cat`，管道将 `LXNT\n` 写入 `result.bin`，退出 37。独立 PIE 调用 `./libadd.so`，退出 27。两者的输出流和诊断均为空。[完整验证](docs/testing.zh-CN.md)覆盖 21 个 ELF、9 个静态 BusyBox 和 8 个 Alpine 用例，包括 RELRO、重定向和映像替换。
- **Phase 1。** [静态 BusyBox 1.35.0](https://github.com/Sanjeever/lxnt/actions/runs/50087312491) 的 echo、cat 和 ls 与 Linux 一致，覆盖二进制输入、缺失文件和非空目录。
- **Phase 0。** [ELF 测试程序](https://github.com/Sanjeever/lxnt/actions/runs/50086762099)通过 Go 运行器和 CLI 验证。异常输入返回 125，诊断单独保存。详见[指令范围](docs/execution-backends.zh-CN.md)、[Linux ABI](docs/linux-abi.zh-CN.md) 和[启动性能基准](docs/performance.zh-CN.md#phase-0-实测)。
- **限制。** 支持可信的 x86-64 ET_EXEC、独立 ET_DYN 或显式指定解释器的双映像。ELF 输入、导入快照和来宾可写数据各限 16 MiB。可加载段和动态页各限 64 MiB。每个栈 1 MiB。PID 1 最多创建 16 个依次执行的子进程，共用一百万条指令预算。管道容量 64 KiB，遇到阻塞读写时停止执行。[尚无沙箱](docs/security.zh-CN.md)。

## 下一步

1. 通过 main CI 确认固定摘要镜像和独立可写状态。
2. 从受限的回环 HTTP 服务及 Linux 参考用例开始 Phase 4。

## 待验证

镜像仓库拉取、通用根文件系统、网络、并发进程、信号投递、峰值工作集、DBT 性能和隔离能力均未验证。
