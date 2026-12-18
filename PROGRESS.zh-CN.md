# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**Phase 2 · Alpine 用户空间。** 对比动态 BusyBox 与 Linux 的执行结果，推进 shell 启动。

## 已验证

- **解释器交接。** [运行 50088750729](https://github.com/Sanjeever/lxnt/actions/runs/50088750729) 在 Windows 上通过 19 个 ELF 用例。最小来宾解释器核对 AT_BASE 后跳转到 AT_ENTRY，位置无关主程序核对 AT_PHDR 后退出 24。
- **Phase 2，Linux。** [运行 50088001550](https://github.com/Sanjeever/lxnt/actions/runs/50088001550) 在 Ubuntu x86-64 上显式调用 Alpine 3.22.8 musl。动态 echo 退出 0。shell 管道创建子进程，将 `LXNT\n` 重定向到 `result.bin`，退出 37。
- **Phase 1。** [运行 50087312491](https://github.com/Sanjeever/lxnt/actions/runs/50087312491) 在 Linux 和 Windows 10.0.26100 amd64 上对比同一份静态 BusyBox 1.35.0。echo、cat 和 ls 共九组调用的两个输出流和退出状态均一致，覆盖二进制输入、缺失文件和非空目录。
- **Phase 0 和 ABI 扩展。** [18 个 Linux 测试程序](https://github.com/Sanjeever/lxnt/actions/runs/50086762099)已通过 Go 运行器和 Windows CLI 测试，覆盖 0444 权限、文件大小及读取偏移。异常输入返回 125，诊断单独保存。详见[指令范围](docs/execution-backends.zh-CN.md)、[Linux ABI](docs/linux-abi.zh-CN.md) 和[启动性能基准](docs/performance.zh-CN.md#phase-0-实测)。
- **限制。** 支持可信的 x86-64 ET_EXEC 和实验性的 ET_DYN 双映像。ELF 输入和只读文件快照各限 16 MiB。可加载段和动态页各限 64 MiB。栈大小 1 MiB，指令上限一百万条。[尚无沙箱](docs/security.zh-CN.md)。

## 下一步

1. [运行 50195887856](https://github.com/Sanjeever/lxnt/actions/runs/50195887856) 已验证 XMM 参数排列。对比 [interpreter.s](test/fixtures/interpreter.s) 新增的内存压栈检查。
2. Windows 10.0.26100 amd64 上执行 `lxnt exec --interpreter .tmp/alpine/lib/ld-musl-x86_64.so.1 .tmp/alpine/bin/busybox echo LXNT` 输出 LXNT，退出 0。给 [Alpine 工作流](.github/workflows/alpine.yml)增加 Windows 对比。
3. 验证 musl 的 RELRO 内存保护请求。使用相同的解释器和主程序执行 `sh -c 'exit 37'`，停在 `0x55550004c8dd: PSHUFD X0, X0, 0x0`。

## 待验证

额外共享对象加载、进程、重定向、信号投递、峰值工作集、DBT 性能和隔离能力均未验证。
