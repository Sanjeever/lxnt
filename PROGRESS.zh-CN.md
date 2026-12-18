# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**Phase 2 · Alpine 用户空间。** 等待 main CI 确认外部管道和共享对象。

## 已验证

- **外部管道与共享对象。** Windows 10.0.26100 x64 上的 Go 解释器与 [Linux 产物](https://github.com/Sanjeever/lxnt/actions/runs/50205367459)一致。Alpine musl 加载外部 BusyBox `cat`，将 `LXNT\n` 写入 `result.bin`，shell 退出 37。独立 PIE 调用 `./libadd.so`，退出 27。两者的输出流和诊断均为空。完整验证覆盖 21 个 ELF、9 个静态 BusyBox 和 8 个 Alpine 用例。

- **映像替换。** Windows 10.0.26100 x64 上的 Go 运行器和 CLI 均与 [Linux exec 用例](https://github.com/Sanjeever/lxnt/actions/runs/50205367459)一致。执行失败时保留 FD_CLOEXEC，成功后关闭该描述符，新程序收到传入的 argv 和 envp，退出 26。

- **文件重定向。** Windows 10.0.26100 x64 上的 Alpine shell 完成文件创建、子进程截断、父进程追加和读回，与 [Linux 产物](https://github.com/Sanjeever/lxnt/actions/runs/50203029095)一致。标准输出为 `LXNT!\n`，退出 37，标准错误和诊断为空。`./verify.ps1 -Full` 覆盖 20 个 ELF、9 个静态 BusyBox 和 6 个 Alpine 用例。
- **内建命令管道。** Windows x64 上的 Go 解释器运行两个 Alpine shell 子进程，结果与 [Linux 观测](https://github.com/Sanjeever/lxnt/actions/runs/50202331804)一致。`printf` 通过管道将 `LXNT\n` 交给 `read`，重定向到标准错误后恢复标准输出并写入 `done\n`，退出 37。[进程用例](test/fixtures/process.s)验证独立内存、描述符生命周期、EOF 和等待状态。
- **Shell 与 RELRO。** Windows 10.0.26100 x64 上的 Go 解释器执行 Alpine `sh -c 'printf "LXNT\n" && exit 37'`，与 [Linux 产物](https://github.com/Sanjeever/lxnt/actions/runs/50200979398)一致。标准输出为 `LXNT\n`，退出 37，标准错误和诊断为空。`./verify.ps1 -Full` 检查 musl 两段只读区（4 KiB 和 16 KiB）和 ELF 用例，覆盖 mprotect、F_GETFL、getcwd 和 getppid。
- **动态 echo。** [运行 50196719926](https://github.com/Sanjeever/lxnt/actions/runs/50196719926) 在 Windows x64 上通过 musl 运行 Alpine 3.22.8 BusyBox。普通、无参数和 UTF-8 三组 echo 均与 Linux 一致，退出 0，标准错误和诊断文件为空。运行 `./verify.ps1 -Full` 可复测。
- **解释器交接。** [运行 50196228798](https://github.com/Sanjeever/lxnt/actions/runs/50196228798) 在 Windows 上通过 19 个 ELF 用例，覆盖 XMM 参数排列、内存压栈与交换、可写 BSS 页尾填充。解释器核对 AT_BASE 后跳转到 AT_ENTRY，主程序核对 AT_PHDR 后退出 24。
- **Phase 2，Linux。** [运行 50088001550](https://github.com/Sanjeever/lxnt/actions/runs/50088001550) 在 Ubuntu x86-64 上显式调用 Alpine 3.22.8 musl。动态 echo 退出 0。shell 管道创建子进程，将 `LXNT\n` 重定向到 `result.bin`，退出 37。
- **Phase 1。** [运行 50087312491](https://github.com/Sanjeever/lxnt/actions/runs/50087312491) 在 Linux 和 Windows 10.0.26100 amd64 上对比同一份静态 BusyBox 1.35.0。echo、cat 和 ls 共九组调用的两个输出流和退出状态均一致，覆盖二进制输入、缺失文件和非空目录。
- **Phase 0 和 ABI 扩展。** [18 个 Linux 测试程序](https://github.com/Sanjeever/lxnt/actions/runs/50086762099)已通过 Go 运行器和 Windows CLI 测试，覆盖 0444 权限、文件大小及读取偏移。异常输入返回 125，诊断单独保存。详见[指令范围](docs/execution-backends.zh-CN.md)、[Linux ABI](docs/linux-abi.zh-CN.md) 和[启动性能基准](docs/performance.zh-CN.md#phase-0-实测)。
- **限制。** 支持可信的 x86-64 ET_EXEC 和实验性的 ET_DYN 双映像。ELF 输入、导入快照和来宾可写数据各限 16 MiB。可加载段和动态页各限 64 MiB。每个栈 1 MiB。PID 1 最多创建 16 个依次执行的子进程，共用一百万条指令预算。管道容量 64 KiB，遇到阻塞读写时停止执行。[尚无沙箱](docs/security.zh-CN.md)。

## 下一步

1. 核对 main CI 与全新 Linux 观测，确认 Phase 2 验收结果。
2. 从按摘要固定的本地 OCI 镜像布局开始 Phase 3。

## 待验证

并发进程、信号投递、峰值工作集、DBT 性能和隔离能力均未验证。
