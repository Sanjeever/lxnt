# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**当前里程碑 · 在 Windows x64 上运行[官方 Alpine 镜像](docs/roadmap.zh-CN.md#官方镜像)。** 用未经修改的 `linux/amd64` 镜像启动默认 shell，与 Linux 对比输出、退出状态和文件系统生命周期。

| 官方镜像 | 加载 | 原始启动方式 | 应用验收 | 清理 |
| --- | --- | --- | --- | --- |
| `alpine` | 未验证 | 未验证 | 待验证 shell 管道 | 待验证新容器根目录 |
| `redis:alpine` | 未验证 | 未验证 | 待验证 SET/GET | 待验证换容器后从卷恢复 |
| `nginx:alpine` | 未验证 | 未验证 | 待验证 HTTP 与重载 | 待验证优雅停止 |

## 从这里接续

已有 [Alpine 测试](test/reference/guests.json)使用 minirootfs 归档，[Redis 镜像](internal/runner/image_test.go)由四份选定的 ELF 组装。两者均未验证官方镜像。官方镜像清单摘要尚未固定，暂无待跟进的官方镜像 CI。

1. 在 Linux 参考运行器上先执行 `docker buildx imagetools inspect docker.io/library/alpine:3.22`。记录版本和 `linux/amd64` **清单**摘要。按该摘要运行[默认 shell 验收用例](docs/roadmap.zh-CN.md#官方镜像)，保存 Linux 结果，准备保留原始镜像内容的 OCI 布局供 Windows 使用。
2. 执行 `.\verify.ps1` 构建。将镜像布局放在 `.tmp/alpine-oci`，清单摘要赋给 `$digest`，用相同的 shell 输入运行 `.\.tmp\lxnt.exe run --digest $digest .tmp/alpine-oci`。记录首个错误原文，补充回归测试，修复通用行为后重试原镜像。

**代码检查结果。** [命令解析](internal/oci/process.go)拒绝 `/bin/sh` 等路径，[镜像层组装](internal/oci/layer.go)拒绝目录和链接。实际首先遇到的错误仍待复现。

## 已验证

宿主为 Windows 10.0.26100 x64，使用 Go 解释器。[main 提交 3a6a1cd 的 CI](https://github.com/Sanjeever/lxnt/actions/runs/50274338294) 六个作业均通过，覆盖 30 个 ELF、10 个静态 BusyBox、14 个 Alpine 用例、Docker CLI、Compose、BuildKit 和便携安装。

- **会话复用。** 本机两个 API 进程分别通过[五轮和八轮 Compose 测试](docs/performance.zh-CN.md#重复运行-compose)。每轮容器 ID 都不同，初始键为空，queue 日志读到 EOF，两个端口均可重新绑定。较长会话的后五轮及随后 35 秒空闲期间，句柄数稳定在 207。
- **Redis 内存和负载。** [本机每个版本各测五轮](docs/performance.zh-CN.md#空闲-redis-内存)，每个空闲实例私有内存增量中位数从 34.97 MiB 降至 8.29 MiB。[动态映射](internal/loader/heap_test.go)来宾配额仍为 64 MiB。[双客户端 SET/GET](docs/performance.zh-CN.md#redis-set-和-get) 的峰值工作集中位数从 104.48 MiB 降至 50.66 MiB，吞吐量中位数相近。十轮均验证了独立取值、正常退出和两个端口复用。
- **实时日志。** [Docker CLI 27.5.1](docs/testing.zh-CN.md#跟随日志)通过私有管道跟随 queue 日志。历史就绪消息、实时 SAVE 错误和关机输出与最终快照逐字节一致。本机 [Python SDK](docs/testing.zh-CN.md#python-客户端)重新订阅并用 `tail=0` 跳过历史输出。Compose 跟随 queue 至正常退出。HTTP 测试覆盖双流、断连和空闲后推送。`dockerapi` 和 `service` 通过本机三轮竞态检测。
- **等待容器退出。** [Docker CLI](docs/testing.zh-CN.md#等待容器退出)对两个 Redis 容器依次返回 137 和 0。本机 [Python SDK](docs/testing.zh-CN.md#python-客户端)等到 queue 退出和移除，并按服务标签筛出全部四条事件。
- **会话事件。** [Container Tools 2.5.3](docs/testing.zh-CN.md#ide-客户端库)在两个 Redis 容器创建、启动、退出和移除时自动刷新。Docker CLI 回放了全部十条事件。[事件流测试](internal/dockerapi/events_test.go)覆盖断连、空闲和慢读。本机 [Compose 2.40.1](docs/testing.zh-CN.md#会话事件)筛出四条 queue 事件，包括 Redis 退出码 0。限时回放结束时客户端报告 EOF，退出码为 1。
- **Redis 快照。** 固定镜像的 [Windows CLI 测试](internal/runner/redis_test.go)与 [Linux](https://github.com/Sanjeever/lxnt/actions/runs/50259747539/job/155015171699) 一致。两次 SAVE 后再写入未保存的值并执行 SHUTDOWN NOSAVE，新进程读到 `saved`。卷归档被占用时 SAVE 返回 `-ERR`，宿主取消执行（137）并移除服务后仍能恢复上次快照。[本机中断探针](docs/testing.zh-CN.md#redis-保存中断)在文件同步后、改名前停止执行，重启也读到先前保存的值。
- **向量读取。** [readv 用例](https://github.com/Sanjeever/lxnt/actions/runs/50261277979/job/155020278415)的短读、EOF 和错误结果与 Linux 一致（退出码 36）。
- **编辑器。** [VS Code 1.151.0 和 Container Tools 2.5.3](docs/testing.zh-CN.md#ide-客户端库)通过私有管道检查双层示例服务和固定 Redis 镜像。本机核对了容器和镜像 ID、退出码 28、只读绑定和可写卷。
- **便携 CLI 和 SDK。** [独立 Windows Server 2025 运行器](https://github.com/Sanjeever/lxnt/actions/runs/50272363924/job/155059014240)未检出代码，安装后 Docker CLI 在空 PATH 下通过私有管道读到服务 ID、镜像 ID、退出码 28 和日志。服务移除和卸载均通过。本机已验证[单文件运行](docs/testing.zh-CN.md#单文件运行)。[Python SDK 7.1.0](docs/testing.zh-CN.md#python-客户端)查到两个 Redis 容器、网络和固定镜像。
- **Phase 7。** [main 提交 8042982 的 CI](https://github.com/Sanjeever/lxnt/actions/runs/50253103110) 和本机 Windows 验证均运行了两份 [scratch Dockerfile](test/buildkit/Dockerfile) 产物。[外部 Linux 工作节点](docs/architecture.zh-CN.md#外部镜像构建)使用 Buildx 0.39.1 和 BuildKit 0.35.2。首次构建和 COPY 命中缓存后均生成固定清单 `6cca8f78…`。两次 CLI 运行均与 hello 一致（退出码 42）。暂不支持 Windows 原生镜像构建。
- **Phase 6。** [main 提交 cce01ed 的 CI](https://github.com/Sanjeever/lxnt/actions/runs/50252207673) 经 [Windows 私有管道](cmd/lxnt/pipe_windows_test.go)运行 [Compose 2.40.1](test/compose.yaml)。Docker CLI 27.5.1 协商 API 1.47。[测试](internal/runner/docker_test.go)通过 `compose port` 按服务名发现两个 Redis 地址，核对独立数据、日志、停止和清理，重新绑定两个端口。本机直接执行 `up` 也已通过。受 1024 个文件描述符上限约束，Redis 将 maxclients 降至 992。服务发现在宿主侧完成，暂不支持来宾 DNS 和跨容器连接。

- **Phase 5。** [main 提交 a34986f 的 CI](https://github.com/Sanjeever/lxnt/actions/runs/50244618307/attempts/2) 验证了前台服务工作流、只读挂载、持久卷、日志和指令限制以及清理。[CLI 用例](internal/runner/exec_test.go)验证两路日志共享预算，7 字节失败、8 字节通过。`connect` 来宾耗尽 40 条指令后，端口可重新绑定。
- **持久卷。** [main 提交 3864f80 的 CI](https://github.com/Sanjeever/lxnt/actions/runs/50243945384) 验证移除服务、再次运行耗尽指令预算后，仍能读回与 Linux 管道一致的数据。[卷测试](internal/service/volume_test.go)覆盖独占访问、名称冲突和损坏的输入。

- **只读挂载。** OCI [CLI 测试](internal/runner/exec_test.go)使用 Linux 的 `file` ELF 读取单独挂载和通过单层目录挂载的 `sample.bin`。单元测试覆盖原地修改、读取偏移、拒绝写入和共享导入配额。
- **服务生命周期。** [main 提交 a6a1e2a 的 CI](https://github.com/Sanjeever/lxnt/actions/runs/50243022279) 验证了[前台服务管理](README.zh-CN.md#管理前台服务)、Redis 运行中和退出后的日志、运行中拒绝移除、宿主取消执行、移除与端口复用。退出后无常驻守护进程。双层镜像用例区分退出 28 与指令耗尽。

- **Phase 4。** [main 提交 1254713 的 CI](https://github.com/Sanjeever/lxnt/actions/runs/50221001972) 验证了 Redis 7.2.11 通过 `lxnt exec` 和 `lxnt run` 两种方式启动，后者使用[固定摘要的本地 OCI 镜像](README.zh-CN.md#运行本地-oci-示例)。[Windows CLI 用例](internal/runner/redis_test.go)通过三个独立回环连接执行 SET、GET 和 SHUTDOWN NOSAVE，读回 `LXNT`，确认 EOF 和退出状态 0，再重新绑定宿主端口。持久化已禁用。

- **线程。** [线程用例](test/fixtures/thread.s)与 [Linux](https://github.com/Sanjeever/lxnt/actions/runs/50218545459) 一致，覆盖共享描述符和内存、独立 TLS 和线程号、futex 唤醒以及通过 clear_child_tid 等待线程退出，退出 35。

- **来宾 TCP 流套接字。** [main CI](https://github.com/Sanjeever/lxnt/actions/runs/50216776798) 验证了绑定、描述符副本生命周期和端口复用。[回环用例](test/fixtures/connect.s)与 [Linux ELF 作业](https://github.com/Sanjeever/lxnt/actions/runs/50216930116)一致，覆盖 listen、connect、poll、accept4、EAGAIN、双向传输和 SHUT_WR 后的 EOF，退出 34。来宾连接归本次执行所有。

- **Redis 启动。** [Redis 7.2.11](https://github.com/Sanjeever/lxnt/actions/runs/50211639369) 执行 `--version` 返回构建标识 `d6aa7105286907c6`，退出 0。运行器和 CLI 与 Linux 的[描述符上限和单调时钟](https://github.com/Sanjeever/lxnt/actions/runs/50212226710)、[epoll 管道事件](https://github.com/Sanjeever/lxnt/actions/runs/50213013915)、[90 字节 x87 转换结果](https://github.com/Sanjeever/lxnt/actions/runs/50213109469)和[扩展精度算术](https://github.com/Sanjeever/lxnt/actions/runs/50213607327)一致。
- **Linux 服务基准。** [Ubuntu x86-64 上的 Redis](https://github.com/Sanjeever/lxnt/actions/runs/50213013915) 完成 SET、GET 和 SHUTDOWN NOSAVE，释放端口 16379。跟踪记录显示 epoll_create1、管道和套接字注册，以及三次线程创建。
- **回环 HTTP。** [BusyBox 1.35.0](https://github.com/Sanjeever/lxnt/actions/runs/50209188161) 通过宿主提供的单次连接运行 `httpd -i`。GET 返回 200 和 `second\n`，进程退出 0，端口可重新绑定。
- **Phase 3。** [双层 OCI 示例](README.zh-CN.md#运行本地-oci-示例)验证清单、配置、镜像层和 whiteout。复用同一份已加载镜像运行两次，通过 CLI 运行两次，均[输出 OK、退出 28](https://github.com/Sanjeever/lxnt/actions/runs/50208078622)。
- **Phase 2。** [Alpine 3.22.8 musl 和 BusyBox](https://github.com/Sanjeever/lxnt/actions/runs/50206743696) 运行外部 cat 管道，将 `LXNT\n` 写入 `result.bin`，退出 37。独立 PIE 调用 `./libadd.so`，退出 27。
- **Phase 0–1。** [ELF 用例](https://github.com/Sanjeever/lxnt/actions/runs/50086762099)和[静态 BusyBox](https://github.com/Sanjeever/lxnt/actions/runs/50087312491) 与 Linux 一致。详见[指令范围](docs/execution-backends.zh-CN.md)、[Linux ABI](docs/linux-abi.zh-CN.md) 和[启动性能基准](docs/performance.zh-CN.md#phase-0-实测)。

## 暂缓事项

阶段 8 暂停。Container Tools 日志查看器、全新消费版 Windows 安装和[桌面集成](docs/architecture.zh-CN.md#桌面与-ide-集成)尚待完成。暂不支持正数日志行数筛选和时间戳。Redis 自动快照、AOF 和断电恢复尚未验证。

## 限制

请使用可信 x86-64 程序。[尚无沙箱](docs/security.zh-CN.md)。[单层 OCI 根目录](docs/architecture.zh-CN.md#本地-oci-镜像)最多容纳 256 个文件，导入和写入各限 16 MiB。PID 1 最多创建 16 个依次执行的子进程，默认共用一百万条指令预算。Redis 测试使用两千万条。遇到阻塞管道操作时停止执行。镜像仓库拉取、通用根文件系统、信号投递、并发进程、DBT 性能和隔离能力均未验证。
