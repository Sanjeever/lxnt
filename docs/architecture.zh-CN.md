# 架构设计草案

[English](architecture.md) · [首页](../README.zh-CN.md)

本地 ELF 程序和 OCI 镜像共用运行器。OCI 前端解析镜像、组装来宾文件系统，再将可执行文件、参数和环境交给运行器。

```text
本地 ELF 或 OCI 进程配置
          |
    加载器和初始栈
          |
      执行后端 <--------> 来宾内存
          |                  ^
     系统调用或故障          |
          v                  |
   Linux ABI 和任务状态 -----+
          |
  描述符、VFS、套接字和时间
          |
    Windows 宿主服务
```

## 职责

| 组件 | 职责 |
| --- | --- |
| 加载器 | 校验 ELF 布局，构造来宾初始地址空间和栈。 |
| 执行后端 | 执行来宾指令，提供寄存器和受检内存访问，在系统调用、故障或达到执行上限时暂停。 |
| Linux ABI | 解码寄存器，落实 Linux 语义，转换错误，决定任务继续执行还是退出。 |
| 来宾资源 | 管理描述符生命周期、任务身份、映射权限，以及后续的文件系统和网络视图。 |
| Windows 适配层 | 执行获准的宿主操作，将实际结果交回 ABI 层。 |

## 一次写入的完整路径

后端遇到 `write(1, buf, n)` 时暂停。ABI 层查找来宾描述符 1，通过来宾内存接口读取可访问的字节。Windows 适配层写入指定输出流。ABI 层返回实际写入字节数或 Linux 错误。后端从下一条指令继续执行。

## 来宾进程

来宾线程共用解释器执行循环。运行器在系统调用边界或 4096 条指令的时间片结束后轮换可运行线程。重复串指令执行完毕后再切换。各线程保留独立的栈指针、寄存器、TLS 基址和信号掩码。Linux 层管理线程号、共享内存、描述符和 futex 等待队列。来宾指令在宿主上串行执行。

运行器每次执行一个来宾任务。fork 时复制 CPU 状态和私有内存，共享 MAP_SHARED 匿名页。优先运行最新创建的可执行进程。子进程阻塞在 epoll 或 wait4 时，父进程可在子进程退出前恢复。所有进程都阻塞时，运行器等待网络通知、最近的超时或取消请求。Linux 层保留退出状态，直到 wait4 回收。同一次运行的所有任务共用指令预算。子进程遇到执行故障时停止本次运行并报告诊断。

父子进程各有独立的描述符表，表项指向共享的打开文件，文件偏移和管道端点也随之共享。每次运行都使用独立的内存根目录。父进程可读取子进程创建的文件，导入快照保持只读。[ABI 说明](linux-abi.zh-CN.md)列出子进程数量、管道容量和文件存储上限。

在接受第三方工作负载之前，评估由独立监督进程管理受限工作进程的方案，测量系统调用路径中的跨进程开销。参见[安全边界](security.zh-CN.md)和[执行后端](execution-backends.zh-CN.md)。

## 本地 OCI 镜像

`lxnt run --digest sha256:<摘要> <镜像目录>` 从可信的 [OCI 布局](https://github.com/opencontainers/image-spec/blob/v1.1.1/image-layout.md)索引中直接选择清单。使用各个数据块前校验 SHA-256 和大小，再按配置中的 DiffID 校验解压后的各层。每份 JSON 限 1 MiB。最多 32 个 tar 或 gzip 层，存储总量限 32 MiB，解压总量限 48 MiB。

前端先按 [whiteout 规则](https://github.com/opencontainers/image-spec/blob/v1.1.1/layer.md#whiteouts)删除下层内容，再添加当前层文件。每次运行创建独立内存目录树，最多容纳 4096 项和 48 MiB 只读镜像数据。合并后的目录树须包含父目录。硬链接可指向同层先前出现的普通文件，共享数据和来宾 inode。来宾查找路径时最多跟随 40 个符号链接，按来宾 UID 和 GID 检查权限。新文件继承 setgid 目录的组。

Linux amd64 镜像将 Entrypoint 和 Cmd 组合为参数，传入 Env。无路径的命令从镜像的 PATH 查找。相对路径从 WorkingDir 开始查找。该值须为来宾中已存在且可进入的目录绝对路径，默认为 `/`。入口脚本以简短的 `#!` 行指定来宾解释器时，依次传入解释器的可选参数、脚本路径和剩余命令参数。静态或自行重定位的程序直接运行。对于动态链接的 PIE，运行器在启动和 `execve` 时从来宾目录树解析 PT_INTERP。尚不支持嵌套索引。

`run --volume <目录>` 最多保留镜像声明的一个空目录下的 256 个直属文件。镜像未声明卷时使用来宾根目录。默认情况下，声明的挂载点归启动时的来宾用户所有，权限为 0700。使用 `--image-user` 时，挂载点保留镜像目录的 UID、GID 和权限，入口脚本可切换到拥有该目录的服务账户。其他目录中的文件随进程结束丢弃。Windows 使用独占文件句柄保护每个卷。来宾文件名保存在 ZIP 归档内，不参与宿主路径解析。运行器恢复权限和内容，计入写入配额，拒绝与镜像或挂载文件同名的条目。

来宾自行退出或显式[同步文件或目录](linux-abi.zh-CN.md)时，LXNT 保存整个卷的待写更改。运行器写入新归档，使用 `File.Sync` 刷盘，关闭后替换旧归档。取消执行或运行时故障会丢弃上次保存后的更改。断电恢复和并发共享尚未验证。

## 从运行器到容器引擎

Docker API 卷的挂载根目录沿用镜像声明的空目录的属主、属组和权限，便于服务以来宾 root 身份启动并在初始化时切换用户。

本地 CLI 直接调用运行器。按需启动的 Docker API 适配层将 API 1.47 请求转换为服务操作。每个 Windows 管道会话持有经校验的镜像和一个网络。预载镜像支持两个独立实例，宿主可按服务名查询映射的回环地址。

在拉取会话中，命名网络可连接三个容器，无需发布宿主端口。每个容器启动时获得一份记录容器名和别名的 `/etc/hosts` 快照。网络内部按来宾 IPv4 地址和端口查找监听器。每个方向最多缓冲 64 KiB 数据，通过通知唤醒等待 poll 或 epoll 的接收端解释器。通信无需 DNS 服务器或宿主网络适配器。

`api --pipe --allow-pull` 启动时镜像列表为空。会话通过 [Docker Hub Registry API](https://docs.docker.com/reference/api/registry/latest/) 拉取已授权的单平台清单，复用本地布局的配置、镜像层及 DiffID 校验。每个镜像按配置选择来宾身份，校验及进程准备完成后才在内存中可见。会话退出时释放全部镜像。

每个存储块通过校验后，拉取程序逐层解压到私有文件树，同时计算完整解压流的摘要，包含 tar 尾部填充。[PostgreSQL 对照](../test/reference/postgres-adminer.sh)的数据库镜像各层存储量为 179,136,157 字节，解压量为 509,630,464 字节。管道启动者可在 `--volume-root` 或 `--allow-pull` 前添加 `--large-images`，将每个授权镜像的存储和解压上限分别设为 192 MiB 和 512 MiB。默认预算仍为 32 MiB 和 48 MiB。两种模式均保留 4096 项上限。

引擎负责解析镜像仓库引用、校验镜像层、准备独立可写存储，以及管理端口、挂载和任务生命周期。运行时接收进程配置和明确指定的资源。系统调用处理逻辑无需了解镜像格式和 HTTP 协议。

## 桌面与 IDE 集成

按需启动的 LXNT Desktop 可启动便携 CLI，读取管道地址，复用[已测客户端](testing.zh-CN.md#python-客户端)所用的版本、容器列表、详情和日志接口。由桌面进程管理 API 时，服务运行期间需保持 API 存活。关闭窗口时要明确是否停止服务。常驻托盘进程和独立状态存储会增加空闲开销，引入第二个状态管理方。待有工作流需要服务在 API 退出后继续运行时再评估这两项。

IDE 实验可为管道创建临时 [Docker 上下文](https://code.visualstudio.com/remote/advancedcontainers/develop-remote-host#_connect-using-docker-contexts)。重新启动 API 会改变地址。当前缺少文件传输和容器内执行接口，本次测试未覆盖 IDE 附加到运行中来宾的操作。

## 外部镜像构建

[构建测试](testing.zh-CN.md#buildkit)在独立 Linux 工作节点上使用 Docker Buildx 和 [docker-container 驱动](https://docs.docker.com/build/builders/drivers/docker-container/)。作业按镜像摘要启动 [BuildKit v0.35.2](https://github.com/moby/buildkit/blob/v0.35.2/LICENSE)（Apache-2.0），两次导出后移除构建器。工作节点需要 Docker Engine 和镜像仓库访问权限。LXNT 不分发构建器二进制文件，Windows 上无需常驻构建服务。

[OCI 导出器](https://docs.docker.com/build/exporters/oci-docker/)关闭来源证明和 SBOM 证明，直接导出 Linux amd64 镜像清单。现有加载器验证配置和 gzip 层。实验覆盖从 scratch 开始的外部构建。Windows 本机构建、Docker API 构建、RUN 步骤、嵌套索引和通用基础镜像仍待验证。
