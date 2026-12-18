# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**Phase 4 · 网络服务。** 启动固定版本的 Redis 服务。

## 已验证

- **Epoll。** Windows 10.0.26100 x64 上的 Go 解释器运行[管道用例](test/fixtures/epoll.s)，与 [Linux](https://github.com/Sanjeever/lxnt/actions/runs/50212413928) 一致。完整验证覆盖 24 个 ELF、10 个 BusyBox 和 9 个 Alpine 用例。Linux 上的 Redis 完成 SET、GET 和 SHUTDOWN NOSAVE，释放端口 16379。跟踪记录显示 epoll_create1、管道和套接字注册，以及三次线程创建。

- **单调时钟和描述符上限。** Windows x64 上的 Go 运行器和 CLI 与 NOFILE 为 1024:1024 的 [Linux 用例](https://github.com/Sanjeever/lxnt/actions/runs/50211763090)一致。降低软上限后无法再分配描述符，恢复成功，提高硬上限返回 EPERM。Redis 已能初始化单调时钟。完整验证覆盖 23 个 ELF、10 个 BusyBox 和 9 个 Alpine 用例。

- **Redis 版本查询。** Windows 10.0.26100 x64 上的 Go 解释器使用两千万条指令预算，运行 [Redis 7.2.11](docs/testing.zh-CN.md#alpine-用户空间)，与 [Linux](https://github.com/Sanjeever/lxnt/actions/runs/50210044716) 一致。构建标识 `d6aa7105286907c6`，退出 0，标准错误和诊断为空。完整验证覆盖 22 个 ELF、10 个静态 BusyBox 和 9 个 Alpine 用例。

- **回环 HTTP。** Windows 10.0.26100 x64 上的 Go 解释器通过宿主提供的单次 TCP 连接运行静态 BusyBox 1.35.0 `httpd -i`。GET 返回 200 和 `second\n`，进程退出 0，标准错误和诊断为空。单独校验时间戳和 ETag 后，响应与 [Linux](https://github.com/Sanjeever/lxnt/actions/runs/50208575539) 一致。退出后可重新绑定端口。完整验证覆盖 22 个 ELF、10 个静态 BusyBox 和 8 个 Alpine 用例。

- **Phase 3。** [提交 540e5fa 的 CI](https://github.com/Sanjeever/lxnt/actions/runs/50208078622) 确认了固定摘要的镜像布局和 whiteout 行为。Windows 10.0.26100 x64 上的 Go 解释器与 Linux 原生 ELF 结果一致。[双层镜像示例](README.zh-CN.md#运行本地-oci-示例)复用同一份镜像运行两次，通过 CLI 运行两次，均输出 `OK`、退出 28。标准验证覆盖 22 个 ELF 用例。

- **Phase 2。** Windows 10.0.26100 x64 上的 Go 解释器与 `13f9b0c` 的 [Linux 和 Windows CI](https://github.com/Sanjeever/lxnt/actions/runs/50206743696) 一致。Alpine 3.22.8 musl 在 shell 子进程中加载 BusyBox `cat`，管道将 `LXNT\n` 写入 `result.bin`，退出 37。独立 PIE 调用 `./libadd.so`，退出 27。两者的输出流和诊断均为空。[完整验证](docs/testing.zh-CN.md)覆盖 21 个 ELF、9 个静态 BusyBox 和 8 个 Alpine 用例，包括 RELRO、重定向和映像替换。
- **Phase 1。** [静态 BusyBox 1.35.0](https://github.com/Sanjeever/lxnt/actions/runs/50087312491) 的 echo、cat 和 ls 与 Linux 一致，覆盖二进制输入、缺失文件和非空目录。
- **Phase 0。** [ELF 测试程序](https://github.com/Sanjeever/lxnt/actions/runs/50086762099)通过 Go 运行器和 CLI 验证。异常输入返回 125，诊断单独保存。详见[指令范围](docs/execution-backends.zh-CN.md)、[Linux ABI](docs/linux-abi.zh-CN.md) 和[启动性能基准](docs/performance.zh-CN.md#phase-0-实测)。
- **限制。** 支持可信的 x86-64 ET_EXEC、独立 ET_DYN 或显式指定解释器的双映像。ELF 输入、导入快照和来宾可写数据各限 16 MiB。可加载段和动态页各限 64 MiB。每个栈 1 MiB。PID 1 最多创建 16 个依次执行的子进程，共用一百万条指令预算。管道容量 64 KiB，遇到阻塞读写时停止执行。[尚无沙箱](docs/security.zh-CN.md)。

## 下一步

1. 将[测试命令](docs/testing.zh-CN.md#alpine-用户空间)中的 `--version` 换为 `--bind 127.0.0.1 --port 16379 --save '' --appendonly no`。Windows 上的 Redis 已通过事件循环创建。解释器在 musl 的 `0x400000062fc5` 停止，指令为 FLD m64fp，紧接 FSTP m80fp。对照 Linux 验证 x87 转换。
2. 验证 SET、GET、关闭和端口释放，单独检查持久化。

## 待验证

Redis、来宾套接字系统调用、镜像仓库拉取、通用根文件系统、并发进程、信号投递、峰值工作集、DBT 性能和隔离能力均未验证。
