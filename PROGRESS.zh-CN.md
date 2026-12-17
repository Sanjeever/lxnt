# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**Phase 1 · 静态 BusyBox。** 对比只读普通文件和元数据。

## 已验证

- **BusyBox ls。** [运行 50085676661](https://github.com/Sanjeever/lxnt/actions/runs/50085676661) 在 Windows x64 上核对了空目录的 `ls -a .` 和全部六组 echo、cat 用例。
- **BusyBox cat。** [运行 50082125872](https://github.com/Sanjeever/lxnt/actions/runs/50082125872) 在 Linux 和 Windows 上核对了二进制管道、空输入和缺失文件三种情况，错误输出和退出码 1 一致。
- **BusyBox echo。** [运行 50079370211](https://github.com/Sanjeever/lxnt/actions/runs/50079370211) 在 Linux 和 Windows 10.0.26100 amd64 上使用 SHA-256 一致的 BusyBox 1.35.0 x86-64 musl 版本。Go 解释器运行 `echo LXNT`、无参数和 `-n` 配合 UTF-8 参数三种调用，两个输出流和退出码 0 均与 Linux 一致。详见[工作流](.github/workflows/busybox.yml)。
- **Phase 0 和 ABI 扩展。** [十七个 Linux 测试程序](https://github.com/Sanjeever/lxnt/actions/runs/50085346860)已通过运行器和 Windows CLI 测试。异常输入返回 125，诊断单独保存。详见[指令范围](docs/execution-backends.zh-CN.md)、[Linux ABI](docs/linux-abi.zh-CN.md) 和 [Phase 0 性能基准](docs/performance.zh-CN.md#phase-0-实测)。
- **限制。** 支持静态 x86-64 ET_EXEC，输入上限 16 MiB，可加载段内存上限 64 MiB，动态页上限 64 MiB，栈大小 1 MiB，指令上限一百万条。请使用[可信程序](docs/security.zh-CN.md)。

## 下一步

1. [运行 50086762099](https://github.com/Sanjeever/lxnt/actions/runs/50086762099) 已在 Windows 上通过 18 个 Linux 测试程序，覆盖普通文件元数据和内容。核对 BusyBox cat 和 ls 的双文件测试。
2. 小程序通过后，为 Phase 2 建立首个动态链接的 Alpine 基准。

## 待验证

Windows 非空目录、信号投递、峰值工作集、DBT 性能和隔离能力均未验证。
