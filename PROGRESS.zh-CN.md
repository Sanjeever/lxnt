# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**Phase 1 · 静态 BusyBox。** 先对照 Linux 验证 `echo`，再为 `cat` 和 `ls` 提供文件访问能力。

## 已验证

- **Phase 0。** [Windows x64 CLI 测试](https://github.com/Sanjeever/lxnt/actions/runs/50060715464)使用同一批六个 [Linux 测试程序](test/fixtures)，两个输出流和退出状态均与 Linux 一致。Go 解释器支持[部分指令](docs/execution-backends.zh-CN.md)和[三个系统调用](docs/linux-abi.zh-CN.md)。异常输入返回 125，诊断可单独保存。详见[启动性能基准](docs/performance.zh-CN.md#phase-0-实测)。
- **限制。** 支持静态 x86-64 ET_EXEC，输入上限 16 MiB，可加载段内存上限 64 MiB，栈大小 1 MiB，指令上限一百万条。请使用[可信程序](docs/security.zh-CN.md)。

## 下一步

1. [七个 Windows 测试程序](https://github.com/Sanjeever/lxnt/actions/runs/50064933783)已通过，覆盖 UTF-8 参数和字节扫描。检查 [binary.s](test/fixtures/binary.s) 的有符号位移回归测试。
2. 在辅助向量中提供程序头、入口和页大小。修正启动布局后，使用 [BusyBox 1.35.0 musl](https://busybox.net/downloads/binaries/1.35.0-x86_64-linux-musl/busybox) 重新验证 `lxnt exec .tmp/busybox echo LXNT`。

## 待验证

BusyBox 小程序、来宾文件访问、峰值工作集、DBT 性能和隔离能力均未验证。
