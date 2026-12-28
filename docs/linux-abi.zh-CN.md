# Linux ABI

[English](linux-abi.md) · [首页](../README.zh-CN.md)

首个目标是 Linux x86-64 LP64 系统调用 ABI。它与 Windows 调用约定、System V 函数调用约定分别处理。

| 值 | 寄存器 |
| --- | --- |
| 系统调用号 | `rax` |
| 第 1 至 6 个参数 | `rdi`、`rsi`、`rdx`、`r10`、`r8`、`r9` |
| 结果或负的 Linux errno | `rax` |

## 初始栈

入口栈按 16 字节对齐，包含 argc、argv、envp 和辅助向量。CLI 启动时来宾环境为空。加载器提供 AT_PHDR、AT_PHENT、AT_PHNUM、AT_PAGESZ、AT_BASE、AT_ENTRY、AT_RANDOM 和 AT_NULL。程序头表必须完整位于一个可读 PT_LOAD 段的文件数据中。AT_PHDR 使用映射后的来宾地址。AT_RANDOM 指向每次执行时新生成的 16 个随机字节。

加载器参照 [Linux elf_load](https://codebrowser.dev/linux/linux/fs/binfmt_elf.c.html#414)，将可写 PT_LOAD 映射至最后一个 4 KiB 页的末尾。有 BSS 时从段内文件数据末尾开始清零，无 BSS 时保留同页文件内容至页末或 EOF。补齐部分计入 64 MiB 映像上限。加载器拒绝重叠映射。

## 解释器入口

实验性 ET_DYN 加载使用固定偏移。主程序为 `0x555500000000`，解释器为 `0x400000000000`。使用 `exec` 启动动态链接的 PIE 时须显式指定 `--interpreter`。OCI 启动和来宾 `execve` 从来宾目录树解析 PT_INTERP。PT_INTERP 不会触发宿主路径查找。执行从解释器开始，AT_BASE 指向解释器基址，AT_ENTRY 和 AT_PHDR 描述主程序。重定位由来宾解释器负责。

无 PT_INTERP 的独立 ET_DYN 使用解释器基址加载，AT_BASE 为零，须自行完成重定位。

## 首批行为

运行 OCI 镜像时，若已有 `/dev` 目录且 `/dev/null` 名称空闲，运行器会在该处添加来宾[空设备](https://man7.org/linux/man-pages/man4/null.4.html)。该字符设备（主设备号 1，次设备号 3）占一个文件表项，读取返回 EOF，写入丢弃数据，无需打开宿主设备。

[`/dev/urandom`](https://man7.org/linux/man-pages/man4/random.4.html) 遵循相同的挂载规则。这个只读来宾字符设备（主设备号 1，次设备号 9）每次读取时使用 Go 的 `crypto/rand`，每次传输最多填充 32 KiB 可写来宾内存。暂不支持写入、内存映射和从该设备执行 `sendfile`。

在该目录下，`open` 可通过 `/dev/stdout` 和 `/dev/stderr` 以只写方式重新打开当前来宾输出流。已有镜像条目优先。描述符已关闭时返回 ENOENT。暂不支持重定向到其他描述符类型的流和通用 `/proc/self/fd` 查找。

镜像已有 `/dev` 且缺少 `/dev/fd` 时，运行器增加一个来宾目录。调用进程可通过 `/dev/fd/N` 查询或只读打开自己持有的管道读端，来宾 UID 须与创建管道的用户一致。[stat 和跟随链接的 newfstatat](../test/reference/probes/pipe-path.s) 返回与 fstat 相同的管道标识和模式。新描述符使用独立的状态标志，共享原管道缓冲区。查找过程不会访问宿主描述符。

| 系统调用 | 编号 | 原型范围 |
| --- | --- | --- |
| `read` | 0 | 可读取普通文件或标准输入。标准输入每次最多 32 KiB。消费输入前检查可写范围。 |
| `write` | 1 | 向来宾标准输出、标准错误、管道或可写文件写入原始字节。返回实际写入量，支持短写。 |
| `open`、`close` | 2、3 | 打开来宾目录或普通文件，支持创建、截断和追加内存文件，umask 为 0022。目录树默认最多容纳 4096 项，导入更大的目录树时上限为 28,672 项，新建文件共限 16 MiB。每个任务最多 1024 个描述符，优先复用最小可用编号。 |
| `stat`、`fstat`、`lstat` | 4、5、6 | 来宾拥有权限为 0755 的根目录。OCI 条目保留权限和属主信息。`lstat` 返回末尾链接自身的信息。`fstat` 将标准流和[匿名管道](../test/reference/probes/pipe-read.s)报告为 FIFO。管道两端共享来宾 inode。查找来宾路径时不访问宿主文件系统。 |
| `poll` | 7 | 返回普通文件、管道和流套接字的就绪、挂断及无效描述符状态。存在网络通知源时，无限等待和最长 30 秒的超时等待会让出调度。 |
| [`ppoll`](../test/reference/probes/ppoll.s) | 271 | 按当前信号掩码等待描述符就绪。超时指针为空时无限等待。原始系统调用接受相对 timespec 并写回剩余时间。超过 30 秒的定时等待需要宿主提供取消通道。 |
| [`lseek`](../test/reference/probes/seek.s) | 8 | 普通文件支持 SET、CUR、END 三种定位方式。重复描述符共享 64 位偏移，定位结果为负时保留原偏移。 |
| [`mmap`](https://man7.org/linux/man-pages/man2/mmap.2.html)、`munmap` | 9、11 | 支持私有和共享匿名页以及不可变文件快照。私有文件映射忽略 MAP_DENYWRITE。私有零页和快照整页在首次写入时复制。共享匿名页在映射时分配，fork 后共享数据，权限独立。文件映射请求 PROT_EXEC 时要求导入文件具有执行权限。未指定 MAP_STACK 的私有匿名页也可以请求 PROT_EXEC。解释器从这些页读取来宾指令，宿主页仍无执行权限。访问完全超出文件末尾的页会触发故障。固定地址映射可替换动态页。映射与堆共享[动态页预算](security.zh-CN.md#本地-docker-api)。非固定地址的私有匿名 PROT_NONE 映射每次可预留至多 1 GiB 地址空间，每个独立区间计一页。可访问页始终逐页计费。 |
| `mprotect` | 10 | 设置来宾页的读写权限或禁止访问，覆盖 musl RELRO。遇到未映射页时返回 ENOMEM。请求执行权限时返回 ENOSYS。 |
| `brk` | 12 | 从 ELF 末尾向上对齐到页边界。按页分配和释放，失败时返回原堆边界。每个地址空间的动态页预算默认为 64 MiB。 |
| `rt_sigaction` | 13 | 查询和注册进程的信号处理方式。fork 时复制。exec 重置捕获的信号，保留忽略的信号。投递时使用来宾恢复入口，按 SA_ONSTACK 选择备用栈。 |
| `rt_sigprocmask` | 14 | 查询或更新任务的 64 位信号掩码。SIGKILL 和 SIGSTOP 不可屏蔽。 |
| [`rt_sigreturn`](../test/reference/probes/signal-redirect.s) | 15 | 恢复最内层信号帧保存的 CPU 状态和信号掩码，应用来宾对 RSP 和 RIP 的修改。暂不支持改写其他上下文字段。每个线程最多支持 64 层[嵌套信号帧](../test/reference/probes/nested-signal.s)，受来宾栈空间和指令预算限制。 |
| `ioctl` | 16 | FIONBIO 切换管道和套接字共享的非阻塞标志。标准流和目录的终端查询返回 ENOTTY。 |
| [`pread64`](https://man7.org/linux/man-pages/man2/pread.2.html) | 17 | 按非负 64 位偏移读取普通文件，保留共享游标。流返回 ESPIPE。 |
| [`pwrite64`](https://man7.org/linux/man-pages/man2/pwrite.2.html) | 18 | 按非负偏移写入可写来宾文件，保留共享游标。O_APPEND 强制追加到末尾。 |
| [`pwritev`](../test/reference/probes/fallocate.s) | 296 | 按相同的定位规则依次写入最多 1024 个缓冲区。后续缓冲区访问失败或文件达到配额时返回已写字节数。 |
| [`readv`](https://man7.org/linux/man-pages/man2/readv.2.html) | 19 | 按顺序将普通文件和流套接字的数据读入最多 1024 个缓冲区。遇到 EOF、短读或不可写目标时停止，保留共享偏移和已读字节。 |
| `writev` | 20 | 按顺序写入最多 1024 个向量，按 32 KiB 分批。短写时返回实际字节数。 |
| `access` | 21 | 按来宾身份检查路径是否存在及访问权限。来宾 UID 0 可以初始化按镜像身份挂载的卷根，变更属主后仍然有效。来宾 UID 0 可列出和搜索来宾创建或从卷恢复的目录。子目录写入和普通文件访问仍检查对应权限位。 |
| [`select`](https://man7.org/linux/man-pages/man2/select.2.html)、[`pselect6`](../test/reference/probes/pselect6.s) | 23、270 | 检查普通文件、管道、信号描述符和流套接字的读写就绪状态。支持最多 1024 个描述符。超时指针可为空，指定等待时间时最长 30 秒。无描述符的等待也会让出执行权。原始 pselect6 系统调用使用 timespec，以纳秒精度写回剩余时间。尚不支持临时信号掩码和带外数据。 |
| [`pipe`、`pipe2`](../test/reference/probes/pipe-read.s) | 22、293 | 分配 64 KiB 来宾管道，支持 O_CLOEXEC 和 O_NONBLOCK。不超过 4096 字节的写入原子完成，非阻塞写无法继续时返回 EAGAIN。多个来宾进程共存时，单线程进程可在 read 中等待数据或 EOF，在 [write 或 writev](../test/reference/probes/pipe-pressure.s) 中等待可用空间。信号中断部分写入时返回已写字节数。尚未传输数据时，信号中断返回 EINTR，设置 [SA_RESTART](../test/reference/probes/pipe-restart.s) 时重新执行调用。最后一个读端关闭且来宾[忽略 SIGPIPE](../test/reference/probes/pipe-ignored.s) 时，写端收到已写字节数或 EPIPE。需要投递 SIGPIPE 时仍停止执行并报告诊断。 |
| [`shmget`、`shmat`、`shmctl`、`shmdt`](../test/reference/probes/shared-segment.s) | 29、30、31、67 | 每次运行最多支持 16 个 System V 共享段，每段 1 至 4096 字节，权限为 0600。传入空地址时在来宾空闲地址建立读写映射。IPC_RMID 释放键，已有映射保留至分离。其他控制命令返回 ENOSYS。运行器不会打开宿主 IPC 对象。 |
| `dup`、`dup2`、[`dup3`](../test/reference/probes/fd-owner.s) | 32、33、292 | 共享打开文件的偏移和状态标志。替换其他描述符时清除目标的 FD_CLOEXEC 位，dup3 指定 O_CLOEXEC 时设置该位。dup3 遇到相同描述符或未知标志时返回 EINVAL。 |
| `getpid` | 39 | 每次执行从独立的来宾进程号 1 开始。 |
| `sendfile` | 40 | 从普通文件复制到输出流或已发布的连接。根据实际发送字节数更新指定的 64 位偏移，指针为空时更新共享游标。标准输入返回 EINVAL。 |
| `socket` | 41 | 创建 IPv4 TCP 或 [Unix 域](https://man7.org/linux/man-pages/man7/unix.7.html)流套接字，支持 SOCK_NONBLOCK 和 SOCK_CLOEXEC。私有网络启用授权转发后，AF_INET6 流可在转发端口的 `[::]` 上监听并接收 IPv4 映射连接。未绑定的 IPv6 数据报套接字支持地址和类型查询。尚不支持 IPv6 外连和 UDP 数据传输。未启用转发时 AF_INET6 返回 EAFNOSUPPORT。 |
| `connect`、[`accept`、`accept4`](../test/reference/probes/accept-wait.s)、`listen` | 42、43、288、50 | 可连接本地监听端或同一私有网络内的通配地址监听端。每个方向缓冲 64 KiB。私有网络连接可立即完成。单线程进程可等待连接，包括经授权转发的连接。捕获信号时返回 EINTR，设置 SA_RESTART 时重启调用。非阻塞监听端在队列为空时返回 EAGAIN。尚不支持非阻塞回环连接。 |
| `sendto` | 44 | 通过已连接的流发送数据，目标地址须为空。Unix 域流和私有网络流支持 MSG_NOSIGNAL，对端关闭后发送返回 EPIPE，不投递信号。Unix 域流还支持单独使用 MSG_DONTWAIT 或与 MSG_NOSIGNAL 组合，此时队列已满返回 EAGAIN。 |
| [`recvfrom`](../test/reference/probes/unix-stream.s) | 45 | 不请求源地址时接收流数据。单线程进程通过 read 或 recvfrom 阻塞读取 Unix 域流时，可等待同一来宾进程树内的对端发送数据或关闭。Unix 域流上的 MSG_DONTWAIT 使单次收发采用非阻塞模式，保留描述符原有标志。流仍打开且无数据时，非阻塞读取返回 EAGAIN。 |
| `shutdown` | 48 | SHUT_WR 让对端在读完缓冲区后收到 EOF。 |
| `bind` | 49 | 在来宾内部绑定 127.0.0.1 端口。指定 0 时在 32768 至 60999 中选择空闲端口。显式发布的来宾端口也可绑定 0.0.0.0，宿主仍在回环地址监听。fork 和 dup 共享绑定，最后一次关闭时释放。[Unix 域流套接字](../test/reference/probes/unix-stream.s)使用来宾进程树共享的临时路径，路径保留到 unlink。尚不支持抽象地址和持久卷内路径。 |
| `getsockname`、`getpeername` | 51、52 | 返回绑定地址。未绑定的 IPv4 流返回 0.0.0.0:0，未命名的 Unix 域流仅返回地址族。未连接时查询对端返回 ENOTCONN。 |
| [`socketpair`](https://man7.org/linux/man-pages/man2/socketpair.2.html) | 53 | 用有容量限制的来宾队列创建互连的 AF_UNIX 流端点。支持 SOCK_NONBLOCK 和 SOCK_CLOEXEC。 |
| [`setsockopt`、`getsockopt`](../test/reference/probes/tcp-options.s) | 54、55 | TCP 流可读写 SO_REUSEADDR、TCP_NODELAY 和 SO_KEEPALIVE，连接前也可设置。内存流直接交付数据和关闭通知。转发连接将 TCP 选项应用到已接受的宿主套接字。支持查询 SO_TYPE、SO_DOMAIN、SO_PROTOCOL 和 SO_ACCEPTCONN。Unix 域流和私有网络流可用 SO_ERROR 读取并清除待处理的连接重置错误。 |
| [`clone`](https://man7.org/linux/man-pages/man2/clone.2.html) | 56 | [创建进程](../test/reference/probes/clone-process.s)时支持 SIGCHLD 和空栈指针，CHILD_SETTID、CHILD_CLEARTID 可选。子进程独享地址空间，计入 fork 配额。每进程默认最多 16 个线程，拉取会话可用 `--threads` 提高到 32 个，要求共享地址空间、文件系统上下文、文件表、信号处理和 SysV 信号量状态并设置 SETTLS。PARENT_SETTID 和 CHILD_CLEARTID 可选。接受已废弃的 DETACHED 标志。多线程期间 fork 返回 ENOSYS。 |
| `fork` | 57 | 每次执行的所有进程默认共享 16 次 fork 配额，包含嵌套调用。拉取会话可用 `--forks` 将累计上限设为最多 112 次，同时存活的后代最多 16 个。子进程独享内存，共享打开的文件和指令预算。子进程在 epoll 或 wait4 阻塞时父进程可恢复。各父进程独立回收直接子进程。 |
| [`vfork`](https://man7.org/linux/man-pages/man2/vfork.2.html) | 58 | 单线程父进程暂停到子进程退出或成功执行 exec。子进程借用父进程地址空间，使用独立描述符表。[带 CLONE_VM、CLONE_VFORK 和 SIGCHLD 的 clone](../test/reference/probes/clone-vfork.s) 遵循相同规则，可指定子进程栈。MAP_STACK 不改变匿名映射的大小和权限。与 fork 共用配额。[Linux 探针](../test/reference/probes/vfork.s) |
| [`execve`](https://man7.org/linux/man-pages/man2/execve.2.html) | 59 | 线程组主线程可用来宾可执行文件或[最多五层脚本](../test/reference/probes/script-chain.s)替换当前映像，最后一层解释器须为可执行程序。每层解释器接收对应的可选参数和前一层脚本路径。argv 和 envp 共限 128 KiB。保留 PID、信号掩码和指令预算，成功后关闭带 FD_CLOEXEC 的描述符并结束同组其他线程。 |
| `exit` | 60 | 结束调用任务。父进程可观察到退出状态的低八位。 |
| `wait4` | 61 | 按 PID 或 -1 回收一个已退出的子进程，支持 WNOHANG，资源使用缓冲区须为空。 |
| `kill` | 62 | 向本次运行中存活的来宾 PID 发送信号。支持信号 0、已捕获和已忽略的标准信号。所有线程都屏蔽或同步等待某个标准信号时，也可在默认处置下发送该信号。注册的 SIGCHLD 处理器会收到子进程号和退出状态。 |
| [`uname`](https://man7.org/linux/man-pages/man2/uname.2.html) | 63 | 报告 Linux x86_64，节点名为 `lxnt`，来宾 ABI 发行标识为 `3.2.0-lxnt`，版本为 `LXNT`，域名为 `(none)`。加载器可以从[数字前缀](../test/reference/probes/uname.s)解析目标 ABI。系统调用覆盖仍不完整。宿主身份保持私有。 |
| `fcntl` | 72 | F_GETFD 和 F_SETFD 读写每个描述符的 FD_CLOEXEC 标志。F_GETFL 返回访问模式和文件状态标志。F_SETFL 修改管道和套接字共享的 O_NONBLOCK。F_DUPFD 和 F_DUPFD_CLOEXEC 从指定的最小编号开始复制描述符。来宾创建的文件支持非负 SEEK_SET 范围的[记录锁](../test/reference/probes/lockfile.s)，每次运行最多 1024 条。冲突时 F_SETLK 返回 EAGAIN，F_SETLKW 因暂不支持阻塞等待而返回 ENOSYS。 |
| [`fsync`、`fdatasync`](https://man7.org/linux/man-pages/man2/fsync.2.html) | 74、75 | 通过卷目录或来宾在其中创建的文件同步[整个卷](architecture.zh-CN.md#本地-oci-镜像)。存储失败返回 EIO 并保留待写更改。私有 /dev/shm 内的文件和已挂载镜像卷外的具名临时文件直接写入内存，同步时保留卷归档原状。导入文件、卷外目录及未挂卷时的普通文件返回 ENOSYS。 |
| [`ftruncate`](../test/reference/probes/truncate.s) | 77 | 调整来宾创建的可写普通文件长度，保留各打开文件的偏移。扩展部分填零，受所在挂载点的配额限制。共享内存文件仍有映射时，改变长度返回 ENOSYS。 |
| `getcwd` | 79 | 返回解析链接后的来宾工作目录和末尾的 NUL。缓冲区过短时返回 ERANGE。 |
| `chdir`、[`fchdir`](https://man7.org/linux/man-pages/man2/chdir.2.html) | 80、81 | 按路径或已打开的目录描述符进入有搜索权限的来宾目录。子进程在 fork 时继承工作目录，exec 后保留。 |
| [`rename`](https://man7.org/linux/man-pages/man2/rename.2.html) | 82 | 重命名或替换来宾创建的普通文件，要求源目录和目标目录均可写。已打开的描述符继续访问被替换文件，直到最后一次关闭。禁止改名或替换导入文件和绑定挂载。 |
| [`mkdir`、`mkdirat`](../test/reference/probes/directory-fd.s) | 83、258 | 在来宾内创建目录，应用 umask 0022。相对路径可从目录描述符开始解析。父目录带 setgid 位时继承其组和 setgid 位。镜像声明的卷支持嵌套目录，挂载到来宾根目录的卷仍限直属文件。 |
| [`unlink`](../test/reference/probes/lockfile.s)、[`unlinkat`](../test/reference/probes/directory-fd.s) | 87、263 | 删除来宾创建的普通文件。标志为零时，unlinkat 从目录描述符或 AT_FDCWD 解析相对路径，绝对路径忽略目录描述符。尚不支持 AT_REMOVEDIR。O_CREAT 配合 O_EXCL 可立即复用文件名。已打开的描述符保留原文件及其占用的存储配额，直到最后一次关闭。 |
| `readlink` | 89 | 读取来宾符号链接保存的目标，按缓冲区字节数截断，不附加终止符。非链接返回 EINVAL。 |
| [`chmod`](../test/reference/probes/directory-mode.s) | 90 | 来宾 root 或属主可修改来宾创建的目录和普通文件权限。普通文件权限限于 0755 的子集，仍禁止执行。 |
| [`chown`](https://man7.org/linux/man-pages/man2/chown.2.html) | 92 | 修改来宾创建的文件和目录的归属。来宾 UID 0 可指定新所有者。编号为 -1 时保留该字段。 |
| [`fchmod`、`fchown`](../test/reference/probes/fd-owner.s) | 91、93 | 通过描述符修改来宾创建的文件或目录的权限和归属。删除文件名后，已打开的文件仍可访问。修改权限不会授予执行资格。 |
| [`utimensat`](../test/reference/probes/file-time.s) | 280 | 通过路径或描述符设置来宾文件和目录的访问时间、修改时间。支持 UTIME_NOW 和 UTIME_OMIT。卷归档保留显式设置的纳秒级时间戳。 |
| [`getrlimit`、`setrlimit`、`prlimit64`](https://man7.org/linux/man-pages/man2/getrlimit.2.html) | 97、160、302 | 查询或更改当前进程的 RLIMIT_NOFILE。软硬上限初始值均为 1024。提高硬上限返回 EPERM。fork 时继承独立副本。 |
| `getuid`、`getgid`、`geteuid`、`getegid` | 102、104、107、108 | 来宾 UID 和 GID 默认为 1000。使用 `run --image-user` 时，空用户、`0` 或 `0:0` 对应 0:0，真实、有效和保存的身份相同。 |
| `setuid`、`setgid` | 105、106 | UID 0 的来宾线程可修改自己的身份，放弃 UID 0 后无法恢复。其他用户可保留当前身份。无效编号返回 EINVAL。 |
| `getppid` | 110 | 返回来宾父进程号，PID 1 返回 0。 |
| [`setsid`](../test/reference/probes/setsid.s) | 112 | PID 1 是初始来宾会话的首进程。子进程继承会话，可用自身 PID 创建新会话。每个会话有一个进程组，没有控制终端。进程组组长调用时返回 EPERM。 |
| [`getgroups`、`setgroups`](https://man7.org/linux/man-pages/man2/getgroups.2.html) | 115、116 | 线程继承用于权限检查的附加组。来宾 UID 0 可替换调用线程的附加组列表，上限为 65,536 个组编号。 |
| `rt_sigpending` | 127 | 查询已屏蔽的待处理信号。FIOASYNC 和 F_SETOWN 启用 AF_UNIX 流套接字对的输入和对端关闭 SIGIO 通知。F_GETOWN 查询来宾所有者。 |
| [`rt_sigtimedwait`](../test/reference/probes/sigwait.s) | 128 | 超时指针为空且掩码长度为 8 字节时，从调用线程或进程队列消费一个匹配信号，可写回 128 字节的 siginfo。等待集合排除 SIGKILL 和 SIGSTOP。捕获集合外的信号会中断等待并返回 EINTR。超时指针非空时返回 ENOSYS。 |
| `rt_sigsuspend` | 130 | 使用临时信号掩码等待。捕获信号后，处理器返回时被中断的调用返回 EINTR。 |
| [`setitimer`](../test/reference/probes/real-timer.s) | 38 | 设置单次 ITIMER_REAL、取消计时或读取原计时器的剩余时间。默认最长 30 秒，宿主提供取消通道时最长 60 秒。到期后调度器向来宾投递 SIGALRM。exec 保留计时器，fork 的子进程从未启用状态开始。周期计时和 CPU 计时返回 ENOSYS。 |
| `sigaltstack` | 131 | 查询、注册或禁用线程的备用信号栈。fork 时复制，新线程及 exec 后默认禁用。嵌套信号处理器在备用栈上使用被中断处理器红区下方的剩余空间。尚不支持 SS_AUTODISARM。 |
| [`prctl`](https://man7.org/linux/man-pages/man2/PR_SET_PDEATHSIG.2const.html) | 157 | 通过 PR_SET_PDEATHSIG 和 PR_GET_PDEATHSIG 设置或查询[父进程退出信号](../test/reference/probes/parent-signal.s)。标准信号入队时携带退出父进程的来宾 PID。传入 0 可清除设置。fork 后子进程及凭据变化时清除设置，普通 exec 保留。PID 1 退出时结束本次运行。 |
| `arch_prctl` | 158 | 支持 ARCH_SET_FS 和 ARCH_GET_FS。基址保存在来宾寄存器中。FS 相对寻址使用相同的来宾内存权限检查。 |
| `gettid` | 186 | 返回当前来宾线程号，主线程的 TID 等于 PID。 |
| [`futex`](../test/reference/probes/shared-futex.s) | 202 | 支持无超时的 WAIT、WAIT_BITSET 和普通 WAKE。无超时的 WAIT_BITSET 允许 CLOCK_REALTIME，要求掩码非零。[带超时的 WAIT_BITSET_PRIVATE](../test/reference/probes/futex-timeout.s) 支持 CLOCK_MONOTONIC 或 CLOCK_REALTIME 绝对截止时间和 0xffffffff 掩码。值不匹配时即使已过期也返回 EAGAIN。等待到期返回 ETIMEDOUT。剩余等待时间超过 30 秒时要求宿主提供取消通道。WAKE 匹配所有掩码。共享映射的同一个字可以通过不同地址或在 fork 后跨进程唤醒。私有映射和设置 FUTEX_PRIVATE_FLAG 的等待限于同一进程。其他带超时的等待和 WAKE_BITSET 返回 ENOSYS。 |
| [`epoll_create`、`epoll_create1`、`epoll_ctl`、`epoll_wait`、`epoll_pwait`](https://man7.org/linux/man-pages/man7/epoll.7.html) | 213、291、233、232、281 | 管道和流套接字支持水平触发，已连接的流套接字还支持边沿触发，每条记录 12 字节，每个事件集最多注册 1024 项。无限期等待和定时等待期间可调度其他线程和进程。超过 30 秒的定时等待需要宿主提供取消通道。非空信号掩码以及管道和监听套接字的边沿触发返回 ENOSYS。 |
| `getdents64` | 217 | 每次打开目录时创建独立游标，依次返回 `.`、`..` 和直接子项。 |
| `set_tid_address` | 218 | 记录 clear_child_tid 来宾地址并返回线程号。退出时若仍有其他线程，清零该地址的值并唤醒一个共享等待者。 |
| [`gettimeofday`、`time`](../test/reference/probes/wall-time.s) | 96、201 | 以秒和微秒读取实时时钟，或返回整秒数。两者均允许结果指针为空，时区指针须为空。 |
| [`timer_create`、`timer_settime`、`timer_delete`](../test/reference/probes/real-timer.s) | 222、223、226 | 每进程支持一个使用 SIGEV_THREAD_ID 的相对 CLOCK_BOOTTIME 计时器。到期时向指定线程投递携带来宾 sigval 的 SI_TIMER 信号。默认最长 30 秒，宿主提供取消通道时最长 600 秒。fork 的子进程不继承，exec 清除计时器。周期计时和绝对截止时间返回 ENOSYS。 |
| [`clock_gettime`](../test/reference/probes/cpu-time.s) | 228 | CLOCK_REALTIME、CLOCK_MONOTONIC 和 CLOCK_THREAD_CPUTIME_ID 写入 Linux x86-64 timespec。同一次来宾执行中的所有进程共享单调时钟原点。各线程的虚拟 CPU 时间从零开始，解释器每个计费步累计一纳秒，exec 后保留。 |
| [`times`](../test/reference/probes/cpu-time.s) | 100 | 以 100 Hz 节拍返回来宾启动以来经过的单调时间。缓冲区非空时，以同一单位写入进程和已回收子进程的 CPU 时间，含子进程已回收的后代。用户时间汇总所有线程的用时。解释器处理系统调用和等待时不计来宾系统时间。 |
| [`clock_nanosleep`](https://man7.org/linux/man-pages/man2/clock_nanosleep.2.html) | 230 | CLOCK_REALTIME 和 CLOCK_MONOTONIC 支持最长 30 秒的相对休眠，期间调度其他就绪的来宾任务。捕获信号后返回 EINTR，可按请求写回剩余时间。绝对时间休眠返回 ENOSYS。 |
| `exit_group` | 231 | 结束整个线程组。首个测试程序只有一个线程。 |
| `tgkill` | 234 | 向同一来宾进程的指定线程发送信号。相同编号的实时信号仍在等待投递时再次发送返回 EAGAIN。捕获信号可以中断 futex 等待并返回 EINTR。 |
| [/dev/shm 文件的 `mmap`](../test/reference/probes/shared-file.s) | 9 | 以 O_RDWR 打开的文件支持非固定地址 MAP_SHARED，可在 fork 后共享数据，描述符读写也能看到变化。映射前须分配所需范围。禁止执行，映射期间暂不支持扩容和截断。 |
| [`fallocate`](../test/reference/probes/fallocate.s) | 285 | 模式 0 在来宾创建的可写文件中预留空间。扩展部分填零，文件偏移保持不变。/dev/shm 按整页单独计费。其他模式返回 EOPNOTSUPP。 |
| [`signalfd4`](../test/reference/probes/signalfd.s) | 289 | 创建非阻塞描述符或替换信号掩码。poll 和水平触发的 epoll 可报告匹配的来宾待处理信号。读取时从调用者队列中取出信号，每条记录 128 字节。无法选择 SIGKILL 和 SIGSTOP。 |
| `openat`、`newfstatat` | 257、262 | 从[来宾目录描述符](../test/reference/probes/directory-fd.s)解析相对路径，AT_FDCWD 表示当前目录。绝对路径忽略目录描述符。open 和 openat 忽略[未分配的第 2 至 5 位标志](../test/reference/probes/fd-owner.s)。打开目录时支持 O_NOFOLLOW 和 O_NOCTTY。O_NOFOLLOW 拒绝路径末尾的符号链接。stat 标志支持 AT_SYMLINK_NOFOLLOW 和 AT_NO_AUTOMOUNT。来宾 execve 成功后，查询 `/proc/self/exe` 返回当前来宾可执行文件的元数据，包括 setuid 和 setgid 位。 |
| [`fchownat`、`fchmodat`、`fchmodat2`](../test/reference/probes/directory-mode.s) | 260、268、452 | 相对工作目录或目录描述符修改归属和权限。带标志参数的两个调用支持 AT_SYMLINK_NOFOLLOW 和 AT_EMPTY_PATH。禁止跟随符号链接时，修改链接权限返回 EOPNOTSUPP。目录权限可包含 sticky 和 setgid 位。导入文件保持只读。 |
| [`getrandom`](https://man7.org/linux/man-pages/man2/getrandom.2.html) | 318 | 每次用 Go 的 `crypto/rand` 填充至多 32 KiB 可写来宾内存。接受 0 或 GRND_NONBLOCK，暂不支持 GRND_RANDOM 和 GRND_INSECURE。 |

分开验证无效描述符和不可读缓冲区。无效描述符应返回 `-EBADF`。使用有效输出流，从完全未映射的地址范围写入非空数据时应返回 `-EFAULT`。未知系统调用返回 `-ENOSYS`。后端故障与来宾错误应能明确区分。

后续根据真实测试程序的调用记录扩展文件操作和内存映射。为每个新增调用明确结构体布局、资源归属、部分完成时的结果和可观测副作用。禁止将来宾指针直接交给宿主 API。

## 参考资料

[x86-64 psABI](https://gitlab.com/x86-psABIs/x86-64-ABI) · [Linux 系统调用表](https://github.com/torvalds/linux/blob/master/arch/x86/entry/syscalls/syscall_64.tbl) · [syscall(2)](https://man7.org/linux/man-pages/man2/syscall.2.html) · [write(2)](https://man7.org/linux/man-pages/man2/write.2.html) · [_exit(2)](https://man7.org/linux/man-pages/man2/_exit.2.html)
