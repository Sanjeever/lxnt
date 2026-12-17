# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**Phase 2 · Alpine 用户空间。** 建立 [musl 基准](.github/workflows/alpine.yml)，先验证动态启动，再处理 shell 子进程。

## 已验证

- **Phase 1。** [运行 50087312491](https://github.com/Sanjeever/lxnt/actions/runs/50087312491) 在 Linux 和 Windows 10.0.26100 amd64 上对比同一份静态 BusyBox 1.35.0。echo、cat 和 ls 共九组调用的两个输出流和退出状态均一致，覆盖二进制输入、缺失文件和非空目录。
- **Phase 0 和 ABI 扩展。** [18 个 Linux 测试程序](https://github.com/Sanjeever/lxnt/actions/runs/50086762099)已通过 Go 运行器和 Windows CLI 测试，覆盖 0444 权限、文件大小及读取偏移。异常输入返回 125，诊断单独保存。详见[指令范围](docs/execution-backends.zh-CN.md)、[Linux ABI](docs/linux-abi.zh-CN.md) 和[启动性能基准](docs/performance.zh-CN.md#phase-0-实测)。
- **限制。** 支持可信的静态 x86-64 ET_EXEC。ELF 输入和只读文件快照各限 16 MiB。可加载段和动态页各限 64 MiB。栈大小 1 MiB，指令上限一百万条。[尚无沙箱](docs/security.zh-CN.md)。

## 下一步

1. 检查 [Alpine 工作流](.github/workflows/alpine.yml) 的动态 echo 和带重定向的 shell 管道，后者预期退出 37。
2. Alpine 3.22.8 BusyBox 请求 `/lib/ld-musl-x86_64.so.1`。当前加载器在 macOS arm64 上拒绝 ET_DYN 并返回 125。验证加载偏移、解释器解析以及程序和解释器各自的入口。

## 待验证

Windows 动态链接、进程、重定向、信号投递、峰值工作集、DBT 性能和隔离能力均未验证。
