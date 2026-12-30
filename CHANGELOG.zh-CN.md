# 更新日志

[English](CHANGELOG.md)

## [Unreleased]

### 新增

- 支持 MOVNTDQ 将 XMM 寄存器写入对齐的来宾内存，并支持 SFENCE。

- 单线程客户端可在 `read` 或 `recvfrom` 中等待同一来宾进程树内的 Unix 域流对端发送数据或关闭。

- 支持在 Unix 域流上使用 MSG_DONTWAIT 进行单次非阻塞 `sendto` 或 `recvfrom`。

- 支持用 `clock_gettime` 读取线程虚拟 CPU 时间，用 `times` 读取进程和已回收子进程的 CPU 时间。解释器每个计费步累计一纳秒来宾用户时间。

- 支持超时指针为空的 `rt_sigtimedwait`，可以等待发往进程或指定来宾线程的信号。

- 支持按当前信号掩码执行 `pselect6` 或 `ppoll`，等待描述符就绪或超时。Apache 空闲时可在两次工作进程检查之间休眠。

- 支持 PREFETCHNTA 预取提示、对内存执行 LOCK XOR 和字节 CMPXCHG、通过 STC 设置进位标志，并支持 SSE4.2 的 CRC32 指令，可对字节、字、双字和四字输入计算 CRC-32C 校验值。

- 管道启动者可通过 `--allow-image-search` 授权来宾 root 列出和遍历拉取镜像的目录。

- 单线程来宾进程可在共享监听器上通过 `accept` 和 `accept4` 等待连接，并响应信号中断。

- 支持通过 `dup3` 复制来宾描述符，并可设置执行新程序时自动关闭。

- 支持通过 `unlinkat` 相对目录描述符删除来宾创建的文件。

- OCI 镜像已有 `/dev` 目录且缺少 `/dev/urandom` 时，可从来宾专用的只读随机设备读取随机字节。

- 支持通过 `fchownat` 和 `fchmodat2` 恢复文件和目录的元数据，并可禁止跟随路径末尾的符号链接。

- 支持 FWAIT 和通过 LDMXCSR 加载默认控制字。支持在未启用 CET 影子栈时执行 RDSSPD 和 RDSSPQ，并在未启用 MPX 时处理带 BND 前缀的分支。

- 拉取会话可通过 `--cpu-level x86-64-v2` 向来宾报告 x86-64-v2 特性位。解释器支持其中部分指令。

- 支持相对已打开的目录创建子目录，并通过描述符设置来宾文件的权限、属主和时间戳。拉取会话可显式授权每个容器 224 MiB 可写空间、每个卷 5120 个条目。

- 支持有符号打包字比较、PMINSD、PMAXSD、PSLLQ、PINSRD、PINSRQ、PEXTRD、PEXTRQ、ROUNDSD、CVTSD2SI、MOVDDUP、PMOVSXDQ、PMOVZXDQ、PBLENDVB、PBLENDW、MAXSS、更多 XMM 重排、混合和比较指令，以及 PCMPISTRI、CMPXCHG16B、POPCNT 和 LAHF/SAHF。

- 单线程来宾进程写满管道时可等待其他进程读取后继续写入，双向传输的数据量均可超过 64 KiB 管道容量。

- 镜像启动和 `execve` 支持逐层解析脚本解释器，可运行解释器本身也是脚本的入口命令。

- 支持创建、检查和复用 Docker 命名卷。管道启动者可用 `--volume-count 2` 授权两个独立卷，并重复指定 `--allow-env` 逐项授权容器环境变量。

- 新卷继承镜像预置的子目录，替换容器后保留目录的属主、属组和权限。

- 支持为已拉取的清单设置 `mysql:8.0` 等本地数字版本标签，供 Docker 客户端使用。

- 支持拉取在 `/dev` 下直接包含字符设备和 FIFO 的 Hub 镜像。来宾看不到这些条目。启用 `--large-images` 后，每个镜像的存储、解压和条目上限升至 288 MiB、832 MiB 和 28,672 项。

- 支持跨进程唤醒等待同一共享 futex 字的来宾进程，包括未设置超时的 WAIT_BITSET 请求。

- 支持在来宾栈上嵌套投递信号，包括 PostgreSQL 处理 SIGINT 时收到的 SIGCHLD。

- 对重启策略为 `always`、镜像停止信号为 SIGINT 的运行中容器，支持通过 Docker API 主动重启。

- 支持在连接前设置 TCP_NODELAY 和 SO_KEEPALIVE。私有网络流还支持 SO_ERROR 和 MSG_NOSIGNAL。

- 支持对单精度浮点数执行 MINSS，以及用 POP 将栈顶值写入 64 位内存操作数。

- 来宾 root 可列出和搜索卷恢复的目录。`openat` 和 `newfstatat` 支持相对已打开的目录解析路径。重命名来宾文件时检查源目录和目标目录的写权限。

- 支持用 `ftruncate` 调整来宾可写文件的长度，供 PHP 保存文件会话。

- 解释器支持运行在私有匿名映射中生成的来宾代码，包括 PCRE JIT 代码。对应的宿主页仍不可执行。

- 支持 PHP 限制请求执行时间所用的单次计时器，到期时向指定来宾线程投递信号。

- 支持通过有符号寄存器索引操作内存中的位，包括用 BTS 设置 `select` 描述符位图。

- 支持用 `sendto` 通过已连接的 TCP 流发送响应，包括转发端口接受的连接。

- 支持通过 `select` 等待来宾描述符可读或可写，包括等待转发端口的新连接。

- 私有网络转发的端口支持来宾通过 `[::]` 监听并接收 IPv4 连接。宿主入口仍使用 IPv4 回环地址。

- `fstat` 可读取来宾管道和标准流的元数据，GNU cat 可将 shell 的 here-document 内容写入容器日志。

- 来宾进程调用 `clock_nanosleep` 休眠时，其他进程可继续运行。PostgreSQL 可在 `pg_ctl` 等待期间处理停机请求。

- 宿主可取消的服务支持超过 30 秒的 epoll 超时。PostgreSQL 工作进程可设置五分钟等待，事件到达时提前唤醒。

- 来宾进程可通过 `prctl(PR_SET_PDEATHSIG)` 请求在父进程退出时接收信号。

- 来宾进程可在临时路径上监听 Unix 域流套接字并交换数据。客户端可查询 `SO_ERROR`，并用带 `MSG_NOSIGNAL` 的 `sendto` 发送数据。

- 支持对私有 /dev/shm 内的文件和已挂载镜像卷外的临时文件执行 `fsync` 和 `fdatasync`，包括 PostgreSQL 套接字锁文件。

- 来宾使用 `SA_RESTART` 注册的信号处理器返回后，重新执行被中断的阻塞管道读取。

- 来宾子进程可用 `setsid` 创建新会话，支持 PostgreSQL 的 `pg_ctl` 启动流程。

- 来宾信号处理器可修改保存的栈指针和指令指针，改变信号返回后的执行位置。

- 来宾忽略 SIGPIPE 时，向没有读端的管道写入数据会收到 EPIPE。

- 支持 PostgreSQL 初始化使用的无符号字节乘法指令 MUL。

- 支持 PostgreSQL 引导后初始化使用的标量双精度指令 MINSD、MAXSD 和 SQRTSD。

- 支持 PostgreSQL 引导后初始化使用的 CVTTPS2DQ、UNPCKLPS、UNPCKLPD、UNPCKHPD、非对齐传送指令 MOVUPD 和 XMM 形式的 PINSRW、PEXTRW。

- 单次实时时钟计时器默认最长 30 秒，PostgreSQL 等可取消服务最长 60 秒。到期后向来宾投递 SIGALRM。

- 拉取会话可用 `--volume-entries` 设置卷条目数上限。文件和目录默认共用 256 项，显式授权后最多 1024 项。

- 支持 PostgreSQL 引导阶段使用的 CBW、CWDE 和带立即数位索引的 LOCK BTS 指令。

- 支持单线程来宾进程等待其他进程写入管道或关闭最后一个写端。

- 拉取会话可用 `--writable-mib` 设置每个容器的可写文件预算，默认 16 MiB，最高 48 MiB。

- 支持 PostgreSQL 预写日志使用的 pwritev，按指定文件偏移依次写入多个来宾缓冲区。

- 支持用 fallocate 为来宾创建的文件预留空间，并在进程间共享 /dev/shm 文件映射。

- 来宾创建的文件支持进程持有的字节范围锁，包括已解除链接的 OPcache 锁文件。

- 支持同次运行的来宾进程共享小型 System V 内存段，包括 PostgreSQL 所用的控制段。

- 拉取会话可用 `--dynamic-mib` 设置每个地址空间的堆和动态映射预算，默认 64 MiB，上限从 224 MiB 提高到 528 MiB。

- 支持独占创建来宾文件和删除仍在使用的文件名，适用于 PostgreSQL 和 PHP OPcache 的临时锁文件。

- 支持 PostgreSQL 初始化中的 32 位地址长度 LEA 指令和打包减法 PSUBD、PSUBQ。

- 支持通过非阻塞 signalfd 描述符接收来宾待处理信号，并用 poll 和水平触发的 epoll 检查就绪状态。

- 支持打包 64 位逻辑右移，以及 PHP 启动时使用的带填充前缀的 LEA 和 CALL。

- 支持镜像入口通过 `/dev/fd/N` 查询和读取来宾管道，初始化程序可用 `chmod` 设置来宾创建的文件和目录权限。

- 支持 glibc 通过 MAP_STACK 和共享地址空间的 clone 在独立栈上启动子进程。

- 支持来宾通过 `access`、`readlink` 和带 AT_NO_AUTOMOUNT 的 `newfstatat` 检查路径。

- 通过 `api --pipe --forks <次数> --allow-pull ...` 设置累计创建进程次数。默认 16 次，最多 112 次，同时存活的后代最多 16 个。

- 支持来宾启动代码中的 PSHUFLW，并允许 musl 通过 STMXCSR 读取解释器的默认舍入模式。

- 支持来宾工具检查路径末尾的符号链接，并修改容器内新建目录的属主和权限。

- 支持动态链接的固定地址来宾程序。来宾 ELF 快照上限从 32 MiB 提高到 56 MiB，直接输入的宿主 ELF 上限仍为 16 MiB。

- 支持来宾普通文件的 64 位定位，允许程序回到镜像账户文件开头重新读取。

- 支持来宾程序通过 `time` 和 `gettimeofday` 读取实时时钟。

- 解释器支持 GNU find 和 Adminer 镜像加载器使用的单精度比较、转换、选择与重排指令。

- 支持 GNU `mkdir -p` 使用 O_NOFOLLOW 打开目录，再通过 `fchdir` 进入该目录。

- 镜像声明的卷支持保留嵌套文件和目录，包括空目录、来宾属主和权限。文件和目录共用 256 项上限。

- 支持 PostgreSQL 入口脚本中的 awk 使用的 x87 有限数部分求余和状态字读取。

- 启用 `--volume-root` 时，自动分配镜像声明的匿名卷，在容器检查和卷列表中显示卷名，支持通过 `docker compose down -v` 随容器移除。

- 单线程来宾可用 glibc 的 fork 所调用的 `clone` 形式创建进程，并在子进程私有内存中写入线程编号。

- 支持 Bash 使用的带 NOTRACK 前缀的近间接跳转和调用。

- 支持从已校验且无文件执行位的 Docker Hub 共享库加载只读可执行代码页，包括 libcap 等带解释器并声明库名的共享库。

- 使用默认 MXCSR 时，可通过 FXSAVE 和 FXRSTOR 保存和恢复解释器的 x87 与 XMM 状态。

- 支持 CMPXCHG8B、条件传送、MMX 和打包浮点运算。CPUID 报告 x86-64 基线特性位。对于遇到未知厂商会跳过特性检测的加载器，拉取会话可用 `--cpu-vendor intel` 选择 Intel 厂商标识。指令覆盖仍不完整。

- 支持 glibc 动态加载器在私有文件映射中使用旧标志 MAP_DENYWRITE。

- 支持单线程来宾调用 `vfork`。Shell 可启动子进程，父进程等待子进程成功执行 exec 或退出。

- 解释器新增对 PostgreSQL 镜像动态加载器和 libc 所用指令的支持，包括 MOVLPD、MOVHPD、LEAVE 和 XMM 字节算术、比较与逻辑运算。

- 拉取会话支持 `--forward 镜像引用 宿主端口:来宾端口`，由启动者授权从宿主回环端口转发到私有 Compose 网络中固定镜像的指定服务。

- 拉取会话中的容器可用按页对齐的 Docker `ShmSize` 设置私有 `/dev/shm` 文件预算，上限为 128 MiB。重启时清空该挂载，尚不支持文件共享映射。

- 拉取会话中，未开启标准输入或自动移除的容器支持 `restart: always`。来宾退出后沿用可写文件、日志和剩余指令预算自动重启。手动停止、运行时错误和资源耗尽会终止重启循环。

- 管道启动者可用 `api --pipe --allow-env 变量名 --allow-pull ...` 授权添加一个来宾环境变量，由 Docker 客户端在创建容器时提供值。

- 从 Docker Hub 拉取镜像或使用 `run --image-user` 时，支持从镜像内的账户文件解析来宾用户名。

- 拉取后可用 `docker tag <名称>@sha256:<摘要> <名称>` 设置同仓库的本地 `latest` 标签，在同一管道会话中按名称检查镜像和创建容器。

- 支持拉取含 setuid 或 setgid 普通文件的 Docker Hub 镜像。保留这些文件的来宾元数据，禁止执行、可执行映射和挂载覆盖。

- 支持 OCI 镜像层用 `.` 或 `./` 声明来宾根目录。权限须为 0755，UID 和 GID 须匹配启动时的来宾身份。

- 将 Docker Hub 镜像层以流式方式读入来宾文件树。管道启动者可用 `api --pipe --large-images --allow-pull ...` 为可信清单启用更大的单镜像字节和条目预算。

- 在拉取会话的同一私有网络中连接最多三个容器。来宾可通过启动时的网络别名快照按服务名通信，无需开放宿主端口。

- 在拉取镜像的管道会话中可为每个容器设置最高 240 亿条指令的预算，并用 `--allow-bind` 授权一个只读文件挂载。

- 在管道会话中用 `docker kill --signal HUP <容器>` 或 `docker kill --signal QUIT <容器>` 向来宾 PID 1 发送信号。

- 替换容器后，卷内文件保留来宾 UID 和 GID。缺少属主元数据的旧归档沿用原有加载行为。

- 使用 `api --pipe --volume-root <目录> --allow-pull ...` 后，可用 Docker CLI 创建匿名磁盘卷，在同一会话内跨容器复用。拉取的镜像支持映射到固定的 IPv4 回环端口。

- 通过 Windows 管道使用 `docker run --rm -i` 运行已校验镜像的原始命令。LXNT 转发标准输入，分开传输标准输出和标准错误，退出后自动移除容器。

- 使用 `lxnt api --pipe --allow-pull 名称@sha256:<摘要> ...` 授权 Docker CLI 按固定摘要拉取 Docker Hub 官方镜像。镜像保留至管道会话退出。

- `run --bind` 配合 `--bind-target` 可将只读文件挂载到镜像已有文件的位置，例如 Web 服务器的首页。

- 新增 `lxnt signal`，向运行中的服务提交面向来宾 PID 1 的 HUP 或 QUIT 请求。`stop` 仍用于取消执行。

- 官方 nginx 1.28.0 Alpine 镜像可使用原始主进程和工作进程配置提供欢迎页或只读挂载页面，响应 HUP 重载和 QUIT 优雅停机。

- 新增 `run --image-user`，按可信镜像的数字身份启动来宾。镜像未指定用户时采用来宾 0:0。默认运行方式仍使用 1000:1000。

- 来宾服务可在 `--publish` 指定的端口绑定 0.0.0.0，宿主仍监听 127.0.0.1。IPv6 套接字返回 EAFNOSUPPORT。

- 按镜像的 PATH 查找 OCI 命令，使用来宾解释器启动入口脚本。

- `run --volume` 支持将文件保存在 OCI 镜像声明的单个已有空目录下。卷的 256 个文件配额与镜像条目分开计算。

- 支持从镜像中已有的工作目录启动 OCI 进程，来宾进程可切换目录并按当前目录解析相对路径。

- 使用来宾文件系统中的 ELF 解释器运行动态链接的 PIE 命令及其子程序。

- 本地 OCI 镜像支持目录、符号链接和指向同层先前普通文件的硬链接。每次运行使用独立的来宾目录树，最多容纳 4096 项和 48 MiB 镜像数据。

- 在 Windows 管道镜像会话中使用 `docker logs --follow` 读取历史日志并跟随实时输出。加上 `--tail 0` 可跳过历史日志。容器退出后日志流结束。

- 支持在管道会话中等待容器退出或移除。`docker wait` 按参数顺序输出各容器退出码。

- 支持在 Windows 管道会话中通过 `docker events` 或 Docker SDK for Python 订阅容器和网络生命周期事件，按类型、动作、标签和 Unix 时间范围筛选。

- 支持 Redis 7.2.11 通过 `SAVE` 保存快照，下次使用同一卷执行 `lxnt run` 时加载最新 RDB。

- 支持通过 Linux `readv` 将普通文件读入多个缓冲区。

- 支持重命名和替换来宾创建的文件。已打开的描述符仍能访问被替换的文件。

- 使用 `docker info` 查询来宾平台、可见容器数和镜像数。容器列表和详情显示只读绑定目标和可写根卷，隐藏宿主路径。

- 支持通过 Docker SDK for Python 7.1.0 读取日志快照、按标签筛选容器和网络，并用 `dangling=False` 查找固定镜像。

- 可通过 `verify.ps1 -Portable` 构建 Windows x64 便携 ZIP 包，解压到用户目录后直接运行 `lxnt.exe`。

- 可用 `docker compose port` 按服务名查询分配的回环地址。每个容器支持一个 TCP 映射，宿主端口由系统在 127.0.0.1 上分配。

- 支持 Compose 在一个会话网络内创建、启动、列出、查询、停止和移除最多两个容器。各容器沿用所选镜像的原始命令，分别保存日志快照。

- 使用 `api --pipe --image <名称>@sha256:<摘要> <镜像目录>` 加载一个校验过的本地 OCI 镜像后，可用 `docker image ls --digests` 列出镜像，按完整引用或配置摘要查询详情。

- 使用 `lxnt api --pipe` 创建限当前账户访问的 Windows Docker 接口。会话支持创建、查询和移除一个本地网络。加 `--state <目录>` 选中前台服务时，接口保持只读。

- 支持通过 Docker CLI 按名称或标签查询本地网络列表。前台服务没有共享网络。

- 使用 `api --listen <端口> --state <目录>` 指定本地服务，通过 Docker CLI 查看容器列表、按标签筛选、查询详情并读取保存的标准输出和标准错误。

- 通过 `lxnt api --listen <端口>` 启动前台回环接口，支持 Docker CLI 上下文选择和 API 1.47 版本查询。

- 保存的服务日志默认合计限 16 MiB，可通过 `--log-limit <字节数>` 调整。

- 使用 `--volume <目录>` 跨次运行复用来宾创建的文件。来宾调用 `fsync` 和 `fdatasync` 可保存卷内全部待写更改，后续取消执行或运行时故障时仍保留已保存内容。

- 使用 `run --bind <路径>` 在 OCI 来宾根目录只读挂载宿主文件或单层目录，可读取宿主原地修改的内容。

- 使用 `run --state <目录>`、`inspect`、`logs`、`stop` 和 `rm` 管理前台 OCI 服务。退出后仍可查看端口映射、指令预算和执行结果。

- 通过 `lxnt run --instructions 20000000 --publish 0:16379 --digest <摘要> <镜像目录>` 运行固定摘要的 Redis OCI 示例。完整验证会在本地缓存中生成镜像。
- 使用 `--publish 宿主端口:来宾端口` 在宿主回环地址映射一个来宾监听端口。Redis 7.2.11 可通过不同连接处理 SET、GET 和 SHUTDOWN NOSAVE。
- 每进程默认最多运行 16 个来宾线程，拉取会话可用 `--threads` 提高到 40 个。全位掩码的私有 FUTEX_WAIT_BITSET 等待可指定单调时钟或实时时钟的绝对截止时间。
- 在同一次来宾执行中绑定、监听和连接 IPv4 回环端口，双向收发数据。宿主监听须显式启用。
- 使用水平触发的 epoll 监看来宾管道就绪和挂断事件。
- 支持查询单调时钟，并在初始硬上限 1024 以内调整当前进程的文件描述符上限。
- 通过 `exec --instructions <条数>` 设置来宾进程共享的指令预算，默认仍为一百万条。
- 通过 `exec --listen <端口>` 将一个本机 TCP 连接交给 BusyBox `httpd -i` 等 inetd 模式的程序处理。
- 通过 `lxnt run --digest sha256:<摘要> <镜像目录>` 运行可信的本地 Linux amd64 OCI 镜像。校验镜像层、应用 whiteout 删除标记后，用独立可写状态启动镜像指定的命令。详见[镜像限制](docs/architecture.zh-CN.md#本地-oci-镜像)。
- 使用 `--executable` 导入可信程序，供来宾调用 `execve`。映像替换时复制参数和环境，关闭设置了执行时关闭标志的描述符。
- 通过 musl 加载显式导入的共享对象，支持 Alpine shell 用外部 BusyBox `cat` 执行管道并将结果重定向到文件。
- 使用 `lxnt exec <elf> [args...]` 运行可信的静态 Linux x86-64 ELF 测试程序。Go 解释器支持部分指令、读取标准输入、写入标准输出和标准错误、调整堆大小、私有匿名映射、通过 `mprotect` 设置数据页权限、查询文件元数据、信号掩码、非特权用户和组身份、`getpid`、`gettid`、`set_tid_address`、`exit`、`exit_group` 和通过 `arch_prctl` 设置及读取来宾 FS 基址。
- Windows x64 已验证静态 BusyBox 1.35.0 的 `echo`、`cat` 和 `ls -a`，覆盖标准输入、缺失文件和只读目录列表。
- 通过可重复的 `--file` 选项向来宾提供只读普通文件。每次执行最多 256 个文件，合计 16 MiB。
- Windows x64 可通过实验性 `--interpreter` 选项指定 musl，运行 Alpine 3.22.8 动态链接的 BusyBox `echo` 和 `sh -c 'printf "LXNT\n" && exit 37'`。
- 支持 Alpine shell 内建命令组成的双子进程管道、描述符重定向和退出状态回收。子进程依次执行，与父进程共用一百万条指令预算。
- 支持在内存中创建、截断和追加来宾文件。同一次运行中父子进程共享这些文件，导入文件保持只读。

### 变更

- 可写预算超过 16 MiB 时，保存卷的文件压缩门槛从 1 MiB 降至 8 KiB。Docker API 会话每次同步可为每个卷复用最多 8 MiB 未变化的压缩分块，局部覆盖后仍可复用其他分块。**旧版无法恢复压缩条目。**

- 按镜像身份挂载的卷现在会保留卷根权限、归属和时间戳的变化。**旧版无法读取更新后的 v2 归档。** 现有 v1 归档仍可读取。

- 来宾 `uname -r` 从 `LXNT` 改为 `3.2.0-lxnt`。此前按数字读取发行标识的加载器会得到零。

- 减少 PHP 请求和数据库初始化期间的重复指令解码和临时分配。长时间运行的来宾进程树共享 65,536 项解码缓存，每个 CPU 复用 16 字节向量操作数缓冲区。

- 重复访问同一来宾页时，先检查上次命中的内存区域，减少映射表查找开销。

- 来宾进程树可复用已解码的 x86 指令。每次复用前重新检查执行权限和指令字节。

- OCI 镜像各层解压总量上限从 32 MiB 提高到 48 MiB，存储总量上限仍为 32 MiB。

- `lxnt run` 的进程树默认共享指令预算从 100 万条提高到 200 万条。使用 `--instructions 1000000` 可恢复原上限。`exec` 默认仍为 100 万条。

- 空闲容器共用零页和不可变文件快照的完整页，首次写入时才创建私有副本，降低内存占用。来宾内存配额仍按映射大小计算。

### 修复

- Windows 上的 RDTSC 改用高精度时钟，修复 MySQL 校准计时器时连续读到相同时间戳导致的除零错误。

- Windows 上读者短暂占用卷归档时，LXNT 会等待句柄释放并重新尝试替换，避免来宾同步立即收到 EIO。

- 支持带重复地址长度前缀的寄存器运算。REX.W 覆盖操作数长度前缀时仍按 64 位执行。

- `open` 和 `openat` 忽略 x86-64 未分配的第 2 至 5 位标志，修复携带这些位独占创建文件时返回 EINVAL 的问题。

- 虚拟 CPU 未声明 LZCNT 时，按 BSR 执行对应编码。

- `run --image-user --volume` 现在保留镜像声明挂载点的来宾属主、属组和权限。此前该目录归启动用户所有，权限为 0700，导致官方 Redis 入口脚本启动失败。

- 仅读取卷时保留原归档，避免其他读取者打开文件期间 Windows 拒绝替换导致运行失败。

[Unreleased]: https://github.com/Sanjeever/lxnt/commits/main/
