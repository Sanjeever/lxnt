# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**当前验收项 · [PostgreSQL 与 Adminer](docs/roadmap.zh-CN.md#现有项目)。** 四项官方镜像验收均已在 Windows x64 普通账户下通过。

## 从这里接续

[Windows 在 `3670ea5` 上](https://github.com/Sanjeever/lxnt/actions/runs/52254943710)提交事务约 13 秒后收到 HTTP 200。使用 `--instructions 2600000000` 时，PostgreSQL 随后停在 `guest child 71: instruction limit reached at 0x7ffffea96771`。下一次 GET 返回 403，尚未执行 SELECT。[完整 CI](https://github.com/Sanjeever/lxnt/actions/runs/52254942542) 通过。

Windows x64 本机使用已初始化的卷副本和 120 秒诊断超时，Adminer 在重启前和重启后的新会话中各返回一个匹配的结果单元格。两个镜像均使用原始入口，本机客户端直接调用服务重启方法。两次启动合计消耗 582,166,632 条 PostgreSQL 指令和 1,140,641,572 条 Adminer 指令。结合此前初始化约 23.4 亿条、临时启动和建库约 1.46 亿条的测量，预计数据库全流程需要约 31 亿条指令。对照为每个容器申请 32 亿条，可能占用更多 CPU 时间。重启沿用剩余额度，默认仍为 2000 万条。

另外两次本机重放在读回前报 `The futex facility returned an unexpected error code.` 和 `unsupported default disposition for guest signal 6`。其中一次跟踪到进程 33 调用 futex，操作码 0x109，期望值 0，未设超时，返回 ENOSYS。下一步单独验证共享等待并重跑原 Compose 流程。

[Windows 在 `b64cdd2` 上](https://github.com/Sanjeever/lxnt/actions/runs/52252826993)越过 fork 失败，开始返回事务页面。客户端报 `Adminer HTTP 200 Operation timed out after 15007 milliseconds with 3674 bytes received`。[完整 CI](https://github.com/Sanjeever/lxnt/actions/runs/52252826067) 通过。保留 15 秒请求时限，继续验证事务结果、同一容器重启、新会话读回和清理。

本机 Windows x64 两次重放均从同一已初始化测试卷的副本启动，在事务请求期间采集 CPU 性能数据。两次页面均报告六条语句成功，其中一条插入一行。在 i5-10400 和 Go 1.27.5 上，将解码缓存从 4096 项扩大至 16,384 项并减少操作数复制和临时分配后，事务耗时从 48.8 秒降到 29.8 秒。解码器累计 CPU 采样时间从 26.2 秒降到 11.9 秒。长时间运行的每棵来宾进程树分配的缓存表空间增至原来的四倍。

另一次重放在重启前已读回标记行。数据库处理 SIGINT 期间收到 SIGCHLD，当时信号掩码为 0x400002。解释器报 `unsupported guest signal frame for signal 17`。[嵌套信号探针](test/reference/probes/nested-signal.s)检查两次返回、掩码和中断前的栈。

[Windows 在 `8059948` 上](https://github.com/Sanjeever/lxnt/actions/runs/52251513579)从空卷启动，已通过 Adminer 打开 PostgreSQL 查询表单。提交事务的 POST 返回 HTTP 403。使用 `--forks 64` 时，PostgreSQL 两次报 `could not fork new process for connection: Resource temporarily unavailable`。[完整 CI](https://github.com/Sanjeever/lxnt/actions/runs/52251514988) 通过。

对照现申请累计 80 次 fork，为多次数据库连接和后台任务多留一组 16 次的额度。每次 fork 都可能复制私有页，顺序执行的总开销可能增加。同时存活的后代仍限 16 个，指令预算仍为 26 亿，默认仍允许 16 次 fork。另一次本机测试卷恢复重放中，镜像指定的 SIGINT 触发快速关闭，数据库完成检查点并再次就绪。下一步用 Compose 重启并通过新的 Adminer 会话验证读回。

[Windows 在 `f5bdf0b` 上](https://github.com/Sanjeever/lxnt/actions/runs/52250204405)打开 SQL 表单时在相同地址复现本机 POP 故障。宿主客户端报 `Adminer HTTP 0 Empty reply from server`。[完整 CI](https://github.com/Sanjeever/lxnt/actions/runs/52250202460) 通过。

`44095f6` 在 Windows 本机隔离重放时保留两个镜像的原始入口，用已初始化的测试卷副本和 120 秒诊断超时打开 SQL 表单，提交对照事务，结果表格中恰有一个单元格包含 `lxnt-adminer-19-restart`。两个来宾使用私有网络，每个容器有 26 亿条指令预算。本机 i5-10400 上，GET / 耗时 32.4 秒，首次 SQL 表单耗时 26.6 秒，事务耗时 51.0 秒，最终 SELECT 耗时 39.4 秒。下一步用原始 Compose 项目、空卷和原有 15 秒 HTTP 时限重跑。同一容器重启、新会话读回和清理仍待验收。

[Windows 在 `5023852` 上](https://github.com/Sanjeever/lxnt/actions/runs/52247045983)的 GET / 返回 200，POST / 返回 303，随后打开 PostgreSQL 查询表单时返回 403。[完整 CI](https://github.com/Sanjeever/lxnt/actions/runs/52247042778) 通过。Linux Docker 已完成事务、重启读回和清理。登录重定向成功后仍需验证数据库连接。

本机用已初始化的卷副本重放时，来宾 root 无法搜索属主为 999:0、权限为 0700 的目录。`a885fd8` 支持目录搜索后，find 以目录描述符 5 和 AT_SYMLINK_NOFOLLOW 调用 newfstatat，返回 ENOSYS。`48bd18b` 后，find 以描述符 5 和标志 0xb0900 调用 openat，返回 ENOSYS。

诊断时用 gosu postgres 运行入口脚本，数据库就绪。Adminer 复现了 403，正文报告 TCP_NODELAY 设置失败。逐次跟踪又到达 SO_KEEPALIVE、SO_ERROR 及带 MSG_NOSIGNAL 的 8 字节 sendto。另一次较慢的重放中，子进程 21 停在 `unsupported prefix at 0x5555004a60f8: MINSS X4, X1`，随后连接被拒绝。支持 MINSS 并修复私有网络流后，PostgreSQL 收到 8 字节并回复 1 字节。双方又交换多次数据，随后 SQL 页面请求遇到 EOF，PHP 停在 `unsupported instruction at 0x7ffff6774517: POP [RSP+Reg(0)]`。

[`5bef079` 的对照](https://github.com/Sanjeever/lxnt/actions/runs/52244960336)复现了 [Windows 超时](https://github.com/Sanjeever/lxnt/actions/runs/50760391371/job/156638354296)。PostgreSQL 完成卷初始化并以 PID 1 启动。PHP 接受首次回环连接，客户端报 `Adminer HTTP 0 Operation timed out after 15002 milliseconds with 0 bytes received`。Linux Docker 已通过重启读回和清理。Windows 登录、事务、重启读回和清理仍待验收。

本机 Windows 使用固定摘要的 Adminer 镜像单独运行两次，客户端均未请求压缩，并将诊断等待时间延长到 15 秒以上。两次从接受连接到响应均约 41 秒。原始命令返回 HTTP 200，正文为 2517 字节错误页。另一次跟踪显示，mmap 申请 65536 字节匿名内存，保护位为 7，标志为 0x22，返回 EINVAL。PCRE JIT 警告导致响应头提前发出，session_start 失败，Adminer 报 SID 常量未定义。诊断时添加 `-d pcre.jit=0` 后，返回 5753 字节登录页，包含令牌。此前请求压缩时客户端报告 gzip 解码错误。上述诊断均不计入验收。

`8e7862e` 支持[私有匿名页中的来宾代码](test/reference/probes/private-code.s)后，Windows 本机离线重放相同请求，原始 PHP 命令在 38.7 秒后返回 5753 字节登录页，包含表单令牌。此前一次耗时 42.5 秒，返回错误页。[同一个 ELF](https://github.com/Sanjeever/lxnt/actions/runs/52246276244) 已在 Linux 和 Windows 上通过。PHP 在请求结束时报 `ftruncate() failed: Function not implemented (38)` 和 `Failed to write session data (files)`。

[Windows 在 `8dd3a97` 上](https://github.com/Sanjeever/lxnt/actions/runs/52246277035)约 12 秒后收到 GET / 的 HTTP 200 响应，在原有 15 秒时限内进入登录 POST。POST 返回 200，未重定向，客户端报 `Adminer login failed`。`2bfa5b9` 支持 [ftruncate](test/reference/probes/truncate.s) 后，本机重放时两条会话警告均消失。5417 字节的页面包含登录表单和令牌，本机首次响应仍耗时 36.9 秒。下一步在原 Compose 项目中检查登录和会话保存。

[Windows 在 `83099e9` 上](https://github.com/Sanjeever/lxnt/actions/runs/50756119852)修复 [cat 的 fstat 失败](https://github.com/Sanjeever/lxnt/actions/runs/50754534678)后达到数据库就绪。[在 `94c59d9` 上](https://github.com/Sanjeever/lxnt/actions/runs/50758430135)，Adminer 接受请求，客户端报 `Missing Adminer form token`。本机 PHP 报 `Could not create timer: Function not implemented (38)`。它请求 CLOCK_BOOTTIME、SIGEV_THREAD_ID、信号 35 和 600 秒超时。

[Windows 在 `bd51d96` 上](https://github.com/Sanjeever/lxnt/actions/runs/50751938154)启动临时服务器并运行 psql。PostgreSQL 报 `could not enable SIGALRM timer: Function not implemented`，psql 报 `could not get socket error status: Function not implemented`。支持 Unix 域流 SO_ERROR、sendto 和 60 秒 ITIMER_REAL 后，本机单独重放通过 docker_setup_db。执行 docker_temp_server_stop 时，clock_nanosleep 连续 600 次返回 ENOSYS。pg_ctl 报 `server does not shut down` 后，PostgreSQL 才处理快速停机信号并完成检查点。

支持 clock_nanosleep 相对休眠后解决了 [pg_ctl 超时](https://github.com/Sanjeever/lxnt/actions/runs/50753505224)。本机在数据库就绪后延长重放，累计执行 224,433,918 条指令时，子进程 27 报 `unsupported prefix at 0x5555004a60f8: MINSS X4, X1`。

[Windows 在 `d15a3e8` 上](https://github.com/Sanjeever/lxnt/actions/runs/50750659842)通过 [300000 毫秒的 epoll 等待](https://github.com/Sanjeever/lxnt/actions/runs/50749728236)。使用 `--instructions 2400000000 --forks 48` 时，PostgreSQL 报 `could not fork "autovacuum launcher" process: Resource temporarily unavailable`。pg_ctl 输出 `server started` 后，入口脚本也无法 fork。

本机 Windows 使用已初始化的卷副本，调用镜像内的 docker_temp_server_start 和 docker_setup_db。限定 11 次 fork 时复现上述两处失败。允许 24 次 fork 后，子进程 16 耗尽 6000 万条指令。运行至套接字错误时累计 fork 16 次，执行 145,814,228 条指令。

[Windows 在 `9bbf7ab` 上](https://github.com/Sanjeever/lxnt/actions/runs/50748795385)越过 [Unix 套接字创建失败](https://github.com/Sanjeever/lxnt/actions/runs/50747684700)，输出 `listening on Unix socket "/var/run/postgresql/.s.PGSQL.5432"`。子进程 48 至 53 报 `FATAL: could not request parent death signal: Function not implemented`。单独重放时跟踪到 prctl(1, 30) 返回 ENOSYS。[父进程退出信号探针](https://github.com/Sanjeever/lxnt/actions/runs/50749728952)已在两端通过。

此前将 8192 字节管道读取暂停至 SIGALRM 触发，可复现 [Broken pipe](https://github.com/Sanjeever/lxnt/actions/runs/50722334729)。支持 [SA_RESTART](https://github.com/Sanjeever/lxnt/actions/runs/50723711873) 后，Windows 在相同时序下完成初始化。PID 47 写入 69 字节套接字锁文件，随后描述符 6 上的 fsync 返回 ENOSYS，与 [Compose 失败](https://github.com/Sanjeever/lxnt/actions/runs/50746576636)一致。单独重放时写入全部 68 字节，修复前后 fsync 从 ENOSYS 变为 0。

此前 Windows 初始化先后耗尽 [8 亿](https://github.com/Sanjeever/lxnt/actions/runs/50710988267)、[12 亿](https://github.com/Sanjeever/lxnt/actions/runs/50715547118)和 [16 亿](https://github.com/Sanjeever/lxnt/actions/runs/50720562808)条指令，可用 `--instructions` 复现。Windows 首次启动最多检查 270 次，并记录原有第 90 和 180 次的状态。Linux 和重启仍检查 90 次。卷内达到 512 项时，[创建 template0](https://github.com/Sanjeever/lxnt/actions/runs/50720741076) 在 base/4/4156 失败，本机跟踪记录到 29,219,481 字节。增加到 1024 项后，[复制 postgres 数据库](https://github.com/Sanjeever/lxnt/actions/runs/50721146121)写入 base/5/1255 时用尽 32 MiB。改用 48 MiB 后，单独重放实际写入超过 4000 万字节，约在第 23.4 亿条指令处到达 pg_ctl。

Windows x64、i5-10400、Go 1.27.5 下交替重放 PostgreSQL，使用全新卷和 2 亿条指令。复用解码结果缓冲区前三次耗时 36.92、34.05 和 35.07 秒，之后为 29.28、31.39 和 28.20 秒。同期另有一次较长重放。该测量覆盖部分引导过程。

运行 `gh workflow run postgres-adminer.yml --ref main` 发起[对照](.github/workflows/postgres-adminer.yml)。[脚本](test/reference/postgres-adminer.sh)使用上游原版 Compose 文件和固定清单的 PostgreSQL 19.0、Adminer 6.3.2。[宿主客户端](test/reference/adminer.php)通过 127.0.0.1:8080 上的 Adminer 提交 SQL，重启同一数据库容器后建立新会话读回数据。

[Linux Docker](https://github.com/Sanjeever/lxnt/actions/runs/50450208897/job/155666391532) 在 `docker compose restart db` 前后都读到 `lxnt-adminer-19-restart`。容器 ID 不变，启动时间变化。服务日志、匿名卷清理和端口复用检查均通过。

Windows x64 上的 LXNT Go 解释器以普通账户运行（`elevated=false Users=true Administrators=false`）。Docker CLI 27.5.1 和 Compose 2.40.1 从[拒绝 usr/bin/chage](https://github.com/Sanjeever/lxnt/actions/runs/50451369159) 推进到两个镜像都能拉取、打标签、检查和启动。set-ID 文件保留元数据并禁止执行。检查确认重启策略、数据库环境、私有 128 MiB /dev/shm、/var/lib/postgresql 上的[匿名卷](https://github.com/Sanjeever/lxnt/actions/runs/50486920347)和回环端口映射。管道所有者显式授权 POSTGRES_PASSWORD 和固定 Adminer 清单的端口转发。

[一次运行](https://github.com/Sanjeever/lxnt/actions/runs/50494817384)报告 `modified guest signal context is unsupported`。本地重放在 initdb 前捕获到信号 23 将 RSP 减 8 并修改 RIP。[信号跳转探针](https://github.com/Sanjeever/lxnt/actions/runs/50722334321)已在两端通过。PHP 通过 OPcache 加锁后报告 `Failed to listen on [::]:8080 (reason: php_network_getaddresses: getaddrinfo for :: failed: Name has no usable address)`。本地跟踪显示 socket(AF_INET6, SOCK_DGRAM, 0) 返回 EAFNOSUPPORT。宿主入口保持为 IPv4 回环地址。

对照显式指定 `--dynamic-mib 224 --writable-mib 48 --volume-entries 1024`。在 192 MiB 下，分配 159,858,688 字节共享内存失败。缩小缓冲区重试用完引导前最后两次 fork。在 224 MiB 下，[32 次 fork 的对照](https://github.com/Sanjeever/lxnt/actions/runs/50497250457)运行到 WAL 初始化。延长本地运行后，约用 7.02 亿条指令完成引导，第 33 次 fork 返回 EAGAIN。本地运行到计时器失败时 RSS 峰值为 1,218,347,008 字节。

[支持 pwritev 后](https://github.com/Sanjeever/lxnt/actions/runs/50497500642)，本地首次写入 WAL 段在偏移 16,722,317 字节处耗尽空间，其他文件占 16 MiB 配额中的 54,899 字节。改用 32 MiB 后，[Windows](https://github.com/Sanjeever/lxnt/actions/runs/50499874546) 在创建 global/2677 时失败。本地跟踪显示卷有 256 个条目、18,994,803 字节，来宾文件表占用 10,731 项，上限 12,288 项。改用 512 项后，[Windows](https://github.com/Sanjeever/lxnt/actions/runs/50500308359) 遇到 PSUBD。[支持 PSUBD 后](https://github.com/Sanjeever/lxnt/actions/runs/50500510368)耗尽六亿条指令。

`8b42c6a` 在 [Windows](https://github.com/Sanjeever/lxnt/actions/runs/50498573331) 引导阶段遇到 `guest child 37: instruction limit reached at 0x5555006da0c0`。在 macOS arm64 单独重放，3.2 亿条指令内跟踪到 3735 次成功管道写入，共 581,701 字节。启用解码缓存前后写入字节数相同，耗时从 86.28 秒降到 55.38 秒，RSS 峰值从 1,280,638,976 字节变为 1,407,287,296 字节。两次均为启用性能采样的单次离线运行，使用全新来宾进程树和固定 PostgreSQL 镜像层，都未完成引导。

复用解码结果后，在本地延长跟踪，执行第 321,117,889 条指令时遇到位于 0x55550051b27a 的 CWDE。支持 CWDE 后，来宾约在第 5.44 亿条指令处尝试创建 global/2677。在 macOS arm64 上临时设定 7.2 亿条指令上限，复用经校验的内存区域下标后，复现该失败的耗时从 98.02 秒降到 38.36 秒，RSS 峰值分别为 1,090,109,440 和 1,144,094,720 字节。两次都向引导管道写入 11,881 次，共 974,919 字节。

对照使用显式选项。[默认拉取](https://github.com/Sanjeever/lxnt/actions/runs/50450208897/job/155666502621)停在 48 MiB 展开上限。固定数据库镜像需要 `--large-images`，存储 179,136,157 字节，展开 509,630,464 字节，导入 10,469 个条目。基线特性位相同时，glibc 对默认 CPU 厂商只查询叶 0，随后[拒绝指令集](https://github.com/Sanjeever/lxnt/actions/runs/50483777457)。指定 `--cpu-vendor intel` 后查询叶 1 并继续。

## 已验证

`f23d86c` 的 [Docker 对照](https://github.com/Sanjeever/lxnt/actions/runs/50449548564)和[完整 CI](https://github.com/Sanjeever/lxnt/actions/runs/50449548529)通过。LXNT 管道进程记录为 `elevated=false Users=true Administrators=false`。Docker CLI 27.5.1 从空会话拉取三个清单，重复验证 Alpine、Redis 和 nginx。Compose 2.40.1 从 Alpine 按服务名访问两项服务，PONG 和 615 字节页面均与 Linux 一致，清理后项目容器和网络均为空。

`9979808` 的 [nginx 对照](https://github.com/Sanjeever/lxnt/actions/runs/50449239035)和[完整 CI](https://github.com/Sanjeever/lxnt/actions/runs/50449239039)通过。在普通 Windows 账户下，默认页和挂载页各返回三次 HTTP 200，内容与 Linux 一致。两代工作进程均正常退出，两次主进程退出码为 0，单独取消测试退出码为 137。发送信号、读取日志、检查挂载和移除容器也使用同一账户。

`65eb783` 的 [Redis 对照](https://github.com/Sanjeever/lxnt/actions/runs/50448866122)和[完整 CI](https://github.com/Sanjeever/lxnt/actions/runs/50448866185)通过。在普通 Windows 账户下，两种来宾模式的保存与恢复结果均匹配 Linux。此前使用 `--image-user` 的[运行](https://github.com/Sanjeever/lxnt/actions/runs/50448650368)报 `find: chown: Function not implemented`，退出码为 1。CLI 曾把 /data 的属主改为来宾 root。现在该镜像保留 999:1000 和权限 0755，与 [Linux 挂载点](https://github.com/Sanjeever/lxnt/actions/runs/50448280406)一致。归档中的 dump.rdb 使用镜像身份时归 999:1000 所有，默认模式下归 1000:1000 所有。两次覆盖键值且未保存后，替换容器均读回 `LXNT`。

`d32c1e0` 的 [Alpine 对照](https://github.com/Sanjeever/lxnt/actions/runs/50448280379)和[完整 CI](https://github.com/Sanjeever/lxnt/actions/runs/50448280545)通过。Linux 确认镜像 User 为空。Windows 上默认来宾 1000:1000 与 `--image-user` 对应的 0:0 均输出相同的 267 字节，标准错误与诊断为空，两次退出码为 37 和 0。四个 LXNT 进程均匹配临时账户，记录为 `elevated=false Users=true Administrators=false`。[验收脚本](test/ordinary-user.ps1)独立于来宾身份设置核验宿主令牌。

在 `02087c5` 的 [Docker 工作流](https://github.com/Sanjeever/lxnt/actions/runs/50363141271)中，Docker CLI 27.5.1 从空的 LXNT 管道会话拉取三个固定清单，运行镜像原始命令。随后用 Compose 2.40.1 启动 Redis 和 nginx，从 Alpine 按服务名访问两者。

`d360ab5` 的[推送回归](https://github.com/Sanjeever/lxnt/actions/runs/50363693009)和[完整 CI](https://github.com/Sanjeever/lxnt/actions/runs/50363692982)均通过。两端按项目标签筛选，在 Alpine 访问服务前均查到两个容器和一个网络，清理后均为空。[工作流](.github/workflows/docker-pull.yml)随 main 相关推送执行，也可手动触发。

在 `02087c5` 上，[Ubuntu Docker 和 Compose 2.38.2](https://github.com/Sanjeever/lxnt/actions/runs/50363141271/job/155370190775) 与 [Windows LXNT 和 Compose 2.40.1](https://github.com/Sanjeever/lxnt/actions/runs/50363141271/job/155370512136) 使用[同一项目](test/official-compose.yaml)和 [Alpine 输入](test/reference/official-compose.sh)。Redis 返回 `+PONG` 和 `+OK`。nginx 记录 HTTP 200，返回一致的 615 字节页面。两端均检查日志，并确认 `compose down -v` 后项目容器和网络列表为空。Windows 通过容器启动时的 `/etc/hosts` 快照解析别名，尚无动态 DNS 服务。[此前失败](https://github.com/Sanjeever/lxnt/actions/runs/50361673856)发生在私有网络绑定通配地址和清理卷选项时。

在同一会话中，`docker run` 还在 127.0.0.1:18080 重复了 nginx 检查。欢迎页和只读挂载页分别在 HUP 前请求两次，替换工作进程后再请求一次，均与 Linux 一致。两次运行都在 QUIT 后退出 0。API 启动者授权了页面路径和每容器一亿条指令。[默认两千万条指令](https://github.com/Sanjeever/lxnt/actions/runs/50360487790)在重载期间耗尽。

在 `91ade77` 上，[Windows x64 的 Docker CLI 27.5.1 和 Linux Docker](https://github.com/Sanjeever/lxnt/actions/runs/50359612302) 对照运行 Redis 7.2.11 Alpine，SET、GET、SAVE、未保存覆盖写和 SHUTDOWN NOSAVE 结果一致。替换容器复用卷和 127.0.0.1:16379，加载一个键并返回 `LXNT`。两次运行都核对日志、退出码 0 和移除结果。Windows 还验证了卷清理。[此前恢复失败](https://github.com/Sanjeever/lxnt/actions/runs/50359141327)源于 `dump.rdb` 丢失来宾属主。磁盘归档现已保留 UID 和 GID。

在 `958fc36` 上，[Windows x64 的 Docker CLI 27.5.1](https://github.com/Sanjeever/lxnt/actions/runs/50353459804) 再次拉取三个镜像，并在同一管道会话执行两次 Alpine 3.22.8 `docker run --rm -i`。两路输出与 Linux 一致，包含系统信息、根目录列表和 `LXNT`。shell 退出 37，新容器确认文件不存在并退出 0。客户端列出的容器列表为空。[此前失败](https://github.com/Sanjeever/lxnt/actions/runs/50352092925)发生在创建容器前，退出 125。[完整 CI](https://github.com/Sanjeever/lxnt/actions/runs/50353459858) 也已通过。

在 `1c51ba1` 上，[Windows x64 的 Docker CLI 27.5.1](https://github.com/Sanjeever/lxnt/actions/runs/50351710341) 从 Docker Hub 将三个固定清单的官方镜像拉取到同一个空的 `api --pipe --allow-pull` 会话。三次拉取均退出 0，检查结果显示三个不同的配置摘要和原始命令。[基线](https://github.com/Sanjeever/lxnt/actions/runs/50350864902)在拉取 Alpine 时因 `POST /v1.47/images/create` 失败退出 1。管道会话在内存中保留已校验的镜像，退出时释放。

提交 `f069803` 的[官方 nginx 1.28.0 Alpine 对照](https://github.com/Sanjeever/lxnt/actions/runs/50348608912)使用[固定的 linux/amd64 清单](test/reference/official-nginx.sh) `sha256:09ab424a8c788f8d0fe3a64429f6d19dfa526885c8609b748d0943a75dcb9f8c`。[Linux Docker](https://github.com/Sanjeever/lxnt/actions/runs/50348608912/job/155319665933) 和 [Windows LXNT](https://github.com/Sanjeever/lxnt/actions/runs/50348608912/job/155319814887) 保留原入口、命令和自动工作进程配置。两端在 HUP 前各返回两次 HTTP 200，替换工作进程后再返回一次。收到 QUIT 后均退出 0，保存的日志与两路输出一致。移除后，替代容器复用 127.0.0.1:18080，在 `/usr/share/nginx/html/index.html` 只读挂载文件并重复检查。两端的 615 字节欢迎页和 54 字节挂载页面分别逐字节相同。

下载对应产物后，按[测试说明](docs/testing.zh-CN.md#在-windows-上验证官方-nginx)执行 `bash test/reference/official-nginx.sh lxnt full`。Linux 每代启动四个工作进程。Windows 使用 Go 解释器、`--image-user` 和每容器 1 亿条指令预算，每代启动一个工作进程。nginx 日志记录了尚未支持的 initgroups、PR_SET_DUMPABLE、eventfd、sendmsg 和 PID 文件 unlink 调用。sendmsg 失败后，nginx 通过 kill 向工作进程发信号。移除时丢弃私有文件系统。[推送回归](https://github.com/Sanjeever/lxnt/actions/runs/50349162526)还检查了每个工作进程的退出码、访问日志字节数，并单独验证取消解释器时退出 137。

提交 `9248561` 的[官方 Redis 7.2.11 Alpine 对照](https://github.com/Sanjeever/lxnt/actions/runs/50332521617)使用 `linux/amd64` 清单 `sha256:1cd18c9774579b583415e2a1ce464f183e5ed15203c5d8195dcfc6b9dc710cd1` 和原始启动命令 `docker-entrypoint.sh redis-server`。[Linux Docker](https://github.com/Sanjeever/lxnt/actions/runs/50332521617/job/155263671472) 和 [Windows LXNT](https://github.com/Sanjeever/lxnt/actions/runs/50332521617/job/155263837738) 的 SET、GET、SAVE 和 SHUTDOWN NOSAVE 结果一致。两端各执行两次，均核对日志、退出码 0 和移除结果。替代容器复用 `127.0.0.1:16379` 和 `/data` 卷，加载一个键，读回覆盖前已保存的 `LXNT`。

按[测试说明](docs/testing.zh-CN.md#在-windows-上验证官方-redis)使用[固定脚本](test/reference/official-redis.sh)复现。Windows 使用 Go 解释器和归来宾用户所有的私有卷，每个容器预算 1 亿条指令。两次运行的标准错误均为空。Redis 日志记录了 IPv6 不可用、客户端上限降为 992 和缓存回收未实现。[此前 SAVE 失败](https://github.com/Sanjeever/lxnt/actions/runs/50332181391)源于挂载卷沿用底层镜像目录权限。Windows 验收使用 LXNT CLI。

提交 `e1d3637` 的[官方 Alpine 3.22.8 对照](https://github.com/Sanjeever/lxnt/actions/runs/50326282292)使用[固定脚本](test/reference/official-alpine.sh)和 `linux/amd64` 清单 `sha256:9db2934886712d877c932e07249c75a59e6ca27adfbccc05261987a17bef2d63`。[Linux](https://github.com/Sanjeever/lxnt/actions/runs/50326282292/job/155241915522) 和 [Windows](https://github.com/Sanjeever/lxnt/actions/runs/50326282292/job/155242033048) 用相同标准输入启动原始 `/bin/sh`，输出系统信息、根目录列表和管道经 `/tmp/lxnt-check` 写入的 `LXNT`，退出 37。新容器确认文件不存在，退出 0。两次运行的标准输出和标准错误均逐字节一致，Windows 诊断为空。

[推送回归](https://github.com/Sanjeever/lxnt/actions/runs/50326528479)再次通过两项检查。使用 `official-alpine` 产物和 `bash test/reference/official-alpine.sh lxnt` [复现](docs/testing.zh-CN.md#在-windows-上验证官方-alpine)。`run` 默认预算现为 200 万条指令。给 CLI 加上 `--instructions 1000000` 可复现[此前第 6 个子进程耗尽预算](https://github.com/Sanjeever/lxnt/actions/runs/50325903544)的问题。

提交 `02087c5` 的 [Alpine](https://github.com/Sanjeever/lxnt/actions/runs/50363138192)、[Redis](https://github.com/Sanjeever/lxnt/actions/runs/50363138121) 和 [nginx](https://github.com/Sanjeever/lxnt/actions/runs/50363138174) 回归及[完整 CI](https://github.com/Sanjeever/lxnt/actions/runs/50363138236) 均在 Ubuntu 24.04 和 Windows Server 2025 x64 通过，Windows 使用 LXNT 的 Go 解释器。macOS arm64 本地验证对比了 30 个参考用例并交叉编译 Windows 程序。以下检查使用可信输入。LXNT [尚无沙箱](docs/security.zh-CN.md)。

- [Alpine 3.22.8 minirootfs](test/reference/guests.json) 提供 musl 和 BusyBox。[显式指定解释器的管道用例](internal/runner/apps_test.go)把 `LXNT\n` 写入 `result.bin`，退出状态为 37。
- [双层测试镜像](docs/testing.zh-CN.md#本地-oci-镜像)多次运行均从全新状态启动，退出状态为 28。[Redis 恢复用例](internal/runner/redis_test.go)使用[四份 ELF 组装的镜像](internal/runner/image_test.go)，从卷中读回 `saved`。
- [预载镜像的 Compose 示例](docs/testing.zh-CN.md#docker-cli)验证宿主侧服务发现。[BuildKit](docs/testing.zh-CN.md#buildkit)、[便携 CLI](docs/testing.zh-CN.md#便携-cli)、[客户端探测](docs/testing.zh-CN.md#python-客户端)和[性能测量](docs/performance.zh-CN.md)的适用范围见各自记录。
