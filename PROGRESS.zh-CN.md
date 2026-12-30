# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**进行中 · [WordPress 与 MySQL](test/reference/wordpress-mysql.sh)。** 首个上游 Compose 项目和四项官方镜像验收均已在 Windows x64 普通账户下通过。

## 从这里接续

**`fb90276` 仍未通过 Windows 上的 MySQL 就绪检查。** [Linux Docker](https://github.com/Sanjeever/lxnt/actions/runs/52719966884/job/163163042055) 发布了文章和附件，替换两个容器后再次读回，删除两个卷并重新绑定 8080。[Windows LXNT](https://github.com/Sanjeever/lxnt/actions/runs/52719966884/job/163163427282) 与 [`728aec5`](https://github.com/Sanjeever/lxnt/actions/runs/52430041502/job/162187256448) 到达相同步骤。Apache 已启动，InnoDB 完成初始化，MySQL 记录了初始账户创建信息（MY-010453）。检查 240 次后，两个容器仍在运行，均未重启。数据库卷有 178 个条目，包含 110 个 performance_schema 定义、ca.pem 和 server-cert.pem。日志未出现 `Database files initialized` 或 3306 端口就绪信息。尚未执行宿主安装步骤。[完整验证](https://github.com/Sanjeever/lxnt/actions/runs/52719963640)通过。

设置 `LXNT_CHECK_PROGRESS=1` 后，[验收构建](internal/runner/progress_check.go)对挂载卷的每棵进程树每一亿条指令采样一次。MySQL 最后一次采样时，`728aec5` 在 315.672 秒内达到 5,500,100,771 步，[`2710202`](https://github.com/Sanjeever/lxnt/actions/runs/52717040284/job/163153624062) 在 292.063 秒内达到 5,100,104,812 步，`fb90276` 在 292.093 秒内达到 6,000,117,052 步。最新一次运行有 142.417 秒用于 17,354 次保存，其余 149.676 秒包括解释执行、调度和其他等待。第 30 亿至第 41 亿步，`2710202` 和 `fb90276` 分别用时 24.926 和 16.925 秒，期间各有两次卷保存，分别共用 27 和 21 毫秒。托管主机耗时有波动。原验收脚本、固定输入、限额和断言均未改变。

**Windows 单服务诊断**在计时修复后用内存卷快照运行固定镜像的 MySQL 原入口，日志出现 3306 端口就绪信息。就绪前最后一次采样记录了 204 亿条指令和 159,565 次保存。若要在最新 Compose 采样的 292.093 秒内完成相同工作量，即使保存不耗时，每秒也至少需执行 6,980 万条指令。即使执行不耗时，每次保存也要低于 1.84 毫秒。这两项估算来自不同运行。使用磁盘卷的 Compose 项目仍需验证发布和替换后读回。

**下一项实验**是在 MySQL 初始化和时区导入期间测量每次同步的变化字节数，以及元数据变更、文件增长和页面覆盖的频率。对比追加变化并刷盘与重写完整 ZIP 的成本，计入生成检查点的耗时。变更卷格式前，验证写入中断、刷盘失败、恢复上次提交和存储占用上限。保留原有 240 次检查、两个操作阶段和全部持久化要求。

### Windows 计时校准

在 i5-10400 上用 `fb90276` 重放，927 秒时完成初始化，1,007 秒时临时服务器启动，端口为 0。时区导入后，入口创建了 exampledb 和 exampleuser，完成授权，1,921 秒时停止临时服务器。1,986 秒时正式服务器记录了 3306 端口的 `ready for connections`，诊断随即停止。最后一次采样记录了 20,400,387,504 步，159,565 次内存快照共用 54.422 秒。此次沿用原入口、环境和资源上限，尚未验证磁盘提交、Compose、客户端连接或 WordPress。仍有原生 AIO、CAP_SYS_NICE 和 mysql.sock 符号链接相关诊断。

在 `2710202` 上，本机 Windows 单独重放固定 MySQL 镜像的原入口，643.367 秒后记录了 `Database files initialized`。临时 Go overlay 在内存中保留卷内变化的 64 KiB 分块。初始化完成前最后一次采样达到 83 亿条指令，37,600 次保存共用 12.397 秒。出现 `Starting temporary server` 后，子进程 115 报 `guest divide error at 0x1a33a21: zero divisor`。这个故障发生在 Compose 验收截止点之后。

在固定镜像中以 999:999 执行 `mysqld --daemonize --skip-networking --default-time-zone=SYSTEM --socket=/var/run/mysqld/mysqld.sock` 可单独检查启动前段。[计时校准](https://github.com/mysql/mysql-server/blob/mysql-8.0.46/mysys/my_rdtsc.cc#L730-L742)使用 `0x1a339ae` 和 `0x1a33a08` 两次 RDTSC 之差作除数。三次 Windows 跟踪中，线程 CPU 时间都前进了 19 纳秒，每对时间戳却相同。[回归测试](internal/runner/cputime_test.go)复现了零差值。`fb90276` 使用 [Windows 性能计数器](internal/monotime/clock_windows.go)后，三次差值分别为 87.3、49.3 和 49.2 微秒。三次重放均继续运行至诊断设定的 4,000 万条指令上限。

### 卷压缩

在同一台 Windows 主机上，临时 Go 探针每轮向新文件追加 1,000 条记录，每次写入后调用 File.Sync。三种大小轮换顺序各测 3 轮。每轮写入和刷盘的平均耗时，512 字节为 0.87 至 4.04 毫秒，16 KiB 为 0.76 至 3.71 毫秒，64 KiB 为 0.92 至 1.00 毫秒。测量不含构建归档、替换和恢复。各轮波动较大，单凭记录大小难以预测提交耗时。

本机 MySQL 重放在第 47 亿条指令处停止，磁盘快照有 168 个条目。许多表定义小于原先的 64 KiB 压缩门槛。Windows 临时基准每轮恢复一份快照副本，依次覆盖 mysql.ibd 的 60 个 16 KiB 页，每次写入后都调用[来宾卷保存逻辑](internal/service/volume.go)。每轮结束后重新打开归档，逐项核对文件名和内容。在 i5-10400 上交替各测 5 次，压缩门槛降至 8 KiB 后，最终 ZIP 从 4,811,869 字节降至 3,728,930 字节，单次保存耗时中位数从 9.27 毫秒降至 8.05 毫秒。每次保存的分配量从约 989 kB 升至 996 kB。缓存仍按 64 KiB 分块跟踪修改，每次同步仍将整个归档刷盘并替换。

### 连续寄存器操作

Windows 上的 [`fdfa87d`](https://github.com/Sanjeever/lxnt/actions/runs/52714633759/job/163145493943) 和 [`341095e`](https://github.com/Sanjeever/lxnt/actions/runs/52715270645/job/163147571882) 均到达 MY-010453。最后一次采样分别达到 54 亿和 42 亿步，卷保存分别耗时 73.160 和 120.175 秒。第 30 亿至第 41 亿步，`728aec5`、`fdfa87d` 和 `341095e` 分别耗时 35.420、37.681 和 29.903 秒。这一区间内卷保存最多用时 85 毫秒。各次运行使用的托管主机不同。

本机 Windows x64 诊断使用临时 Go overlay，统计目标为 64 位通用寄存器、源为寄存器或立即数的连续 MOV、ADD 和 ADC。MySQL 从空磁盘卷单独启动，沿用固定镜像、入口、环境和 CPU 设置。诊断将每层下载时限设为 3 分钟，子进程 74 在第 47 亿条指令处停止。最后一个完整计数区间截至第 46 亿条。在 15 字节内合并完整指令，前 26 亿步最多可省 6,910 万次取指（2.7%），后 20 亿步最多可省 4.563 亿次（22.8%）。这一估算尚未扣除缓存失配和调度边界的影响。

[解释器](internal/cpu/decode.go)现在每次取指最多复用 5 条此类操作。[测试](internal/cpu/decode_test.go)覆盖子进程映射冲突、窗口内外的代码改写、执行权限撤销、读故障、线程时间片和指令上限。在 i5-10400 和 Go 1.27.5 上，将基准固定在同一逻辑处理器，三个版本轮换顺序各测 6 次，每次循环访问 4 KiB 页 12,000 轮。临时基准包含加载、MUL、ADD、ADC、MOV 和分支，`48bd2c0`、`fdfa87d` 和 `341095e` 每条指令耗时中位数分别为 33.66、28.70 和 27.53 纳秒。混合指令 BenchmarkDecodeLoop 分别为 46.20、50.48 和 46.66 纳秒。分开缓存查询和解码后，混合循环耗时已接近原值。

在 `341095e` 上另行采样启动前 6.5 亿步，前 6 亿次取指有 4,231,588 次未命中缓存。解释器用 16,533,707 次取指执行了 34,692,940 条成组指令。缓存查询占 CPU 样本的 12.8%，Fetch 及其调用的函数占 12.3%。入口脚本在这一阶段尚未保存卷。

一项未合入的实验在单个时间片内复用私有、不可写的可执行内存区间，命中缓存仍比较 15 字节。在本机 Windows 上关闭采样，固定一个逻辑处理器，轮换顺序各测 3 次 MySQL 启动前 6.5 亿条指令。`48bd2c0` 用时 23.95 至 24.72 秒，`341095e` 用时 24.18 至 26.50 秒，区间复用版用时 23.05 至 27.69 秒。各组时间重叠，尚无稳定收益支持向解释器暴露底层切片。

### 解释器采样

在 26 亿至 47 亿条指令之间，[`d9b9645` 的 Windows 对照](https://github.com/Sanjeever/lxnt/actions/runs/52426572297/job/162175795912)耗时 83.395 秒，期间 8 次卷保存合计 55 毫秒。`728aec5` 直接写入寄存器后，该区间耗时 67.694 秒，期间 7 次保存合计 52 毫秒。两次运行到达相同启动步骤。在本机 Windows 上单独重放 `d9b9645` 的 MySQL，使用空磁盘卷，保留相同镜像、入口、环境和 CPU 设置。网络超时后，诊断程序延长了镜像层下载时限。临时 Go overlay 在第 26 亿条指令开始采集 CPU 调用栈，每 65,521 步采样一次来宾指令地址和解码操作数，直到耗尽本次诊断的 47 亿条指令预算。子进程 74 停在 `0x7fffffb87310`。

32,048 个样本中，寄存器和立即数的 ADC 占 5,670 个，寄存器之间的 ADD 和 MOV 分别占 4,960 和 4,447 个。`executeData` 及其调用的函数占宿主 CPU 样本的 40.9%。临时基准对 4 KiB 页循环 5,000 次，覆盖加载、MUL、ADD、ADC、MOV 和循环分支。在 i5-10400 上交替各测 5 次，直接定位 64 位目标寄存器后，每条指令耗时中位数从 28.85 纳秒降至 24.13 纳秒。同次对照中，[混合指令循环](internal/cpu/decode_test.go)从 34.18 纳秒降至 33.09 纳秒。

### 启动测量

在 22 亿条指令采样点，[`6276dbe`](https://github.com/Sanjeever/lxnt/actions/runs/52424646328/job/162169301921) 耗时 211.790 秒，其中保存卷用时 74.907 秒。[`a56b5b9`](https://github.com/Sanjeever/lxnt/actions/runs/52426051204/job/162174050429) 耗时 147.499 秒，其中保存卷用时 83.097 秒。两次最后采样分别达到 42 亿和 59 亿条指令。两个数据库卷都有 110 个 performance_schema 定义、ca.pem 和 server-cert.pem，数据库均未完成初始化。托管运行器之间耗时差异很大。在同一台 i5-10400 上交替运行 [BenchmarkDecodeLoop](internal/cpu/decode_test.go)，每个版本测 5 次，每次处理 30,000 页，每页 1,793 条指令。填充缓存时校验前缀并在命中时只读复用指令后，每条指令耗时中位数从 49.66 纳秒降至 39.15 纳秒。

在本机 Windows 上为 `f2746b8` 加入临时计时 overlay，两次均遇到 `fsync() returned EIO, aborting`。第二次成功保存 578 次后，Windows 拒绝将临时文件重命名为 files.zip。MySQL 随后拒绝初始化非空目录。尚未确认占用文件的进程。[Windows 测试](internal/service/volume_windows_test.go)用读句柄复现了拒绝访问错误。短暂占用解除后，同步现在能完成。持续失败时保留上一版归档和缓存。

在本机用 `d9b9645` 重跑完整 Compose 检查，25 次替换被拒绝后均等待 1 毫秒，首次重试就成功。最后一次采样记录了 13,733 次保存和 27 亿条指令。两个容器均未重启。240 次检查结束时，卷内有 110 个 performance_schema 定义，尚无 ca.pem。临时计时 overlay 显示，前 1,000 次保存共写入 0.75 GB，构建和写入用时 3.64 秒，刷盘用时 1.70 秒，替换用时 1.60 秒。在 10 亿条指令采样点，保存总耗时从 9.368 秒（1,096 次）变为 9.224 秒（1,120 次）。两次运行期间本机负载有变化。

第一次运行中，MySQL 前 1,000 次保存共写入 1.71 GB。构建和写入归档耗时 3.38 秒，File.Sync 耗时 2.29 秒，替换耗时 1.38 秒。ZIP 原样存储了 10 个各 80 KiB 的预分配文件。同一台主机使用 Go 1.27.5，临时基准从含 53 个条目的快照恢复，每轮依次覆盖 mysql.ibd 中 60 个 16 KiB 页，每次写入后同步。两个版本交替各跑 3 轮。压缩门槛降至 64 KiB 并复用压缩器后，最终归档从 3,177,487 字节缩至 2,171,081 字节，单次保存耗时中位数从 26.65 毫秒降至 14.95 毫秒，分配量从 1.44 MB 降至 0.63 MB。每次成功同步仍[将完整替换归档刷盘](docs/architecture.zh-CN.md#本地-oci-镜像)。

在 macOS arm64 上单独运行固定 MySQL 镜像，正式服务首次报告 3306 端口就绪。诊断通过 Go overlay 统计指令和 fork 次数，在内存中保留卷快照。使用空卷和原始入口脚本，启动耗时约 817 秒。第 358 秒完成数据库文件初始化，第 394 秒临时服务启动成功，随后导入时区、创建 exampledb 和 exampleuser、授予权限，第 785 秒关停临时服务。观测到就绪日志后停止诊断，累计使用 19,214,605,393 条指令和 106 次 fork，卷数据达到 210,311,739 字节。原生 AIO、CAP_SYS_NICE 和创建 mysql.sock 符号链接仍有报错。这次重放未验证磁盘持久化、Compose、客户端连接 3306 或 WordPress。

Windows 使用 Docker CLI 27.5.1、Compose 2.40.1 和 Go 解释器，账户为 `elevated=false Users=true Administrators=false`。相对 `8bea44d`，管道启用 x86-64-v2 分派，并授权来宾 UID 0 [搜索镜像目录](docs/security.zh-CN.md#本地-docker-api)。对照显式申请 240 亿条指令、累计 112 次 fork、40 个线程、528 MiB 动态内存和 224 MiB 可写空间。脚本在失败时统计已提交的卷条目。镜像摘要、Compose 文件、就绪检查、宿主请求和恢复断言均保持原样。

运行 `gh workflow run wordpress-mysql.yml --ref main` 对照 Linux Docker 和 Windows LXNT。此前的 Adminer 验收重启同一个数据库容器。本次要替换两个服务的容器，并从两个命名卷恢复数据。

使用 Docker 的[原版 Compose 文件](https://github.com/docker-library/docs/blob/d3125a56d463b5274635f4b21f46b008628a0d61/wordpress/compose.yaml)。脚本固定 MySQL 8.0.46 和 WordPress 7.2.0 Apache 的 linux/amd64 清单和配置 ID。在空引擎中分别打上 `mysql:8.0` 和 `wordpress` 标签，执行 `docker compose up -d --pull never`。[宿主客户端](test/reference/wordpress.php)通过 127.0.0.1:8080 安装并登录 WordPress，上传文本文件，发表含附件链接的文章。匿名访问公开文章，逐字节核对附件。执行 `docker compose down` 后保留两个卷，再次启动，确认两个容器 ID 都已更换，写入前访问原链接读回内容。检查两个服务的日志，执行 `down -v`，确认资源清理并重新绑定 8080 端口。

### 数据库配置与时区导入

在 `32d8204` 上，[Windows](https://github.com/Sanjeever/lxnt/actions/runs/52331739176/job/161852944918) 截止时已保存 110 个 performance_schema 定义、ca.pem 和 server-cert.pem。macOS arm64 上从空卷启动了临时服务。使用 224 MiB 可写空间时，子进程 118 导入时区数据期间在 `0x17bfd92` 耗尽 120 亿条指令。内存卷已提交数据达到 203,119,603 字节，原 192 MiB 上限为 201,326,592 字节。

首次初始化实测用了 85 亿到 101 亿条指令。从初始化后的卷开始单独重放，运行到 mysqladmin 另用约 94 亿条。空卷启动时，第 84 次 fork 创建首个 SQL 客户端。快照重放中，导入管道结束后至外层 shell 退出前，另有 20 个辅助进程退出。对照现在允许 240 亿条指令和 112 次 fork，为关停和正式服务启动预留余量，允许使用更多 CPU 时间。默认仍为 2000 万条指令和 16 次 fork。改回 `--instructions 12000000000 --forks 96` 可复现先前上限。

在 `eae21f3` 上，[Windows 对照](https://github.com/Sanjeever/lxnt/actions/runs/52330379398/job/161848169592)截止时有 93 个 performance_schema 定义，尚无 ca.pem。macOS arm64 上从空内存卷重放 MySQL，运行到时区导入第 3310 行。InnoDB 在 mysql.ibd 偏移 26,214,400 处申请写入 1 MiB，写入 238,593 字节后达到 192 MiB 可写上限并返回 ENOSPC。MySQL 对 time_zone_transition 报错 1114，随后上游管道失去读端。容器还剩 586,026,765 条指令。

单独复现后续配置时，在 `mysqld --initialize-insecure` 成功退出时取卷快照。在同一固定镜像中以 999:999 加载 `/usr/local/bin/docker-entrypoint.sh`，依次执行 `docker_setup_env mysqld`、`docker_create_db_directories mysqld`、`docker_temp_server_start mysqld`、`mysql_socket_fix`、`docker_setup_db`、`docker_process_init_files /docker-entrypoint-initdb.d/*`、`mysql_expire_root_user` 和 `docker_temp_server_stop`，保留原环境和时区导入。本地诊断将可写上限设为 256 MiB，观测到 210,311,699 字节。对照显式申请 224 MiB，比 192 MiB 那轮每个容器多 32 MiB，保存时另需替换归档的空间。

这次快照重放完成了时区导入、创建 exampledb 和 exampleuser 以及授权。随后脚本报告 `Unable to shut down server`。单独重放临时服务启动和关停，发现 mysqladmin 连接成功后，对一个描述符调用带超时、无临时信号掩码的 ppoll，收到 ENOSYS。支持 [ppoll](test/reference/probes/ppoll.s) 后，同一诊断输出 `Received SHUTDOWN` 和 `Shutdown complete`，退出码为 0。

在 `264f7fd` 上，就绪检查截止时 [Windows 卷](https://github.com/Sanjeever/lxnt/actions/runs/52329100926/job/161843855397)内有 76 个 performance_schema 定义。macOS 单独重放时，MySQL 客户端读取首个数据包报错 2013。跟踪 Unix 域流两端发现，服务端接受连接后使用 MSG_DONTWAIT 发送 78 字节握手包，收到 ENOSYS。支持发送后，服务端读取客户端响应的四字节包头时遇到同一错误。收发均成功后，客户端执行请求，随后停在 `0x7fffff41c101` 的 MOVNTDQ。[基线探针](test/reference/probes/baseline.s)覆盖对齐写入和 SFENCE。

在 `c55badf` 上，[Windows 对照](https://github.com/Sanjeever/lxnt/actions/runs/52326750309/job/161835602769)保存了 110 个 performance_schema 定义和 ca.pem。[Linux 操作](https://github.com/Sanjeever/lxnt/actions/runs/52326750309/job/161835128436)通过。本地从空卷重放已到达 `Temporary server started`。PID 1 启动时区导入管道时，clone 连续五次返回 EAGAIN。随后写端停在 `guest pipe write requires SIGPIPE delivery`。使用 `--forks 96` 时，进程树内已有三个进程，第 81 次 fork 成功。第 84 次 fork 启动第一个 MySQL 客户端。改回 `--forks 80` 可复现之前的累计上限，同时存活的后代上限仍为 16 个。

客户端报告 `Failed to open required defaults file: /dev/fd/63`。在同一镜像内执行 `mysql --defaults-extra-file=<(true) --protocol=socket -uroot -hlocalhost --socket=/var/run/mysqld/mysqld.sock --comments --database=mysql` 可复现 newfstatat 返回 ENOENT。支持[管道元数据](test/reference/probes/pipe-path.s)后，newfstatat 成功，openat 返回 3。从初始化后的卷快照重放入口脚本的配置函数，随后遇到 `guest pipe read would block`。此时进程树内有六个进程，单线程客户端在已连接的 Unix 域流上调用 recvfrom，请求读取 16,384 字节。

在 `36bcc8a` 上，[Linux Docker 28.0.4 与 Compose 2.38.2](https://github.com/Sanjeever/lxnt/actions/runs/52323759776/job/161824823390) 在替换两个容器前后都验证了文章 `/?p=5` 和上传文件。[Windows Docker CLI 27.5.1 与 Compose 2.40.1](https://github.com/Sanjeever/lxnt/actions/runs/52323759776/job/161825317568) 使用 LXNT Go 解释器，账户为 `elevated=false Users=true Administrators=false`。Apache 已启动，第一次 InnoDB 初始化耗时 8.4 秒。检查 240 次后，两个容器仍在运行，均未重启。数据库卷有 110 个 performance_schema 定义、ca.pem 和 server-cert.pem。日志中未出现 3306 端口就绪信息。宿主安装、发布和替换容器后的读回仍待验证。

macOS arm64 上使用内存卷快照重放同一 MySQL 入口脚本，越过 CVTSD2SI 后，临时服务开始初始化 InnoDB。使用 `--dynamic-mib 336` 时，子进程 118 在 0x7fffe82cb000 对单页执行 mprotect 失败，mmap 也返回 ENOMEM。服务抛出 std::bad_alloc，随后崩溃报告程序在 IP 0x1b95ea1 读取 0x8 失败。剩余预算为 1,834,505,437 条指令。

### MySQL 初始化

将诊断上限提高到 512 MiB 后，临时服务完成了 InnoDB 初始化。三个线程调用 futex 操作 0x189 收到 ENOSYS，随后 glibc 中止并停在 HLT（`0x7fffff22e918`）。取初始化子进程退出时的卷快照，单独重放临时服务，复现同一错误。支持 [futex 实时时钟截止时间](test/reference/probes/futex-timeout.s)后，错误消失。使用 496 MiB 时，mmap 申请 20 MiB 加一页失败。使用 640 MiB 和 32 个线程时，clone 返回 EAGAIN。

独立重放以 999:999 运行 `mysqld --daemonize --skip-networking --default-time-zone=SYSTEM --socket=/var/run/mysqld/mysqld.sock`。使用 `--threads 40 --dynamic-mib 528 --writable-mib 192` 后，服务报告就绪，端口为 0，启动进程退出码为 0。重放观测到 38 个存活线程和 129,615 个动态页（506.3 MiB）。对照在此基础上预留两个线程和约 22 MiB。每个私有地址空间可比上一轮多用 192 MiB。默认仍为 16 个线程和 64 MiB。

在 `5c1c824` 上，[Windows](https://github.com/Sanjeever/lxnt/actions/runs/52322259090/job/161820226175) 仍在初始化数据库时达到就绪检查上限。卷内有 110 个 performance_schema 定义，上轮为 [58 个](https://github.com/Sanjeever/lxnt/actions/runs/52321766745/job/161818542830)，两轮均未保存 ca.pem。macOS 单独重放使用 336 MiB 动态内存和 192 MiB 可写空间，运行 10,091,311,425 条指令后，初始化进程退出。两个[时钟调用](test/reference/probes/cpu-time.s)均成功，随后子进程 116 在 `0x7fffff45bc44` 停在 CVTSD2SI RAX, X0。[扩展舍入探针](test/reference/probes/roundsd.s)在 [Windows](https://github.com/Sanjeever/lxnt/actions/runs/52323756099) 上输出的 2,176 字节与 Linux 一致。

临时服务禁用网络。按顺序检查 `Database files initialized`、临时服务启动与配置、正式服务监听 3306 端口。原有就绪循环在安装前检查日志 240 次。容器运行、X Plugin 监听 33060 或 InnoDB 初始化完成，均不足以确认宿主可以开始安装。

将动态内存和可写空间诊断上限分别设为 384 MiB 和 256 MiB 后，macOS 重放观测到 81,978 页，保存的卷数据最多 201,048,550 字节。初始化进程退出时已使用 10,000,425,922 条指令。入口脚本报告 `Database files initialized` 和 `Starting temporary server`。随后子进程 116 调用 clock_gettime(3) 失败 20,000,021 次，调用 times 失败 61,885,702 次，达到 11 分钟诊断时限。[MySQL 计时器校准](https://github.com/mysql/mysql-server/blob/mysql-8.0.46/mysys/my_rdtsc.cc#L709-L742)分别测量这两个时钟。下一轮对照将动态内存设为 336 MiB，比观测值多约 16 MiB，可写空间仍为 192 MiB。

在 `05c78f2` 上，[Linux Docker](https://github.com/Sanjeever/lxnt/actions/runs/52318881013/job/161808196434) 发布了文章 5 和附件，替换容器后成功读回。[Windows LXNT](https://github.com/Sanjeever/lxnt/actions/runs/52318881013/job/161808632657) 启动 Apache 并完成 InnoDB 初始化。检查 240 次后，两个容器仍在运行，均未重启。数据库卷有 110 个 performance_schema 定义和 ca.pem。入口脚本尚未报告数据库文件初始化完成，也没有 3306 端口就绪日志。宿主未执行安装操作。

macOS arm64 上使用内存卷快照和 `--dynamic-mib 320` 单独重放 MySQL，运行到 sys/sys_config.ibd。81,920 页中已占用 81,720 页，再申请 259 页失败。mprotect 和 mmap 均返回 ENOMEM。MySQL 报告申请 1,062,936 字节失败，退出码为 1，还剩 3,975,219,707 条指令。Windows 在就绪检查截止时尚未观察到这次分配。

在 Apple M4 上复用向量缓冲区后，MOVDQU 读取内存从每次分配 16 字节降至零分配。使用 CPU 采样和内存卷快照重放 MySQL 前 20 亿条指令，改动前后分别耗时 86.0 秒和 86.2 秒。复用缓冲区并将解码缓存增至 32,768 项和 65,536 项后，分别耗时 79.6 秒和 75.5 秒。各配置在本地运行一次，期间另有一个 MySQL 重放进程。在 `fffc807` 上，[扩大解码缓存](docs/execution-backends.zh-CN.md#后端决策)后，每棵长时间运行的进程树多占 8.25 MiB。

在 `21bb218` 上，[Windows](https://github.com/Sanjeever/lxnt/actions/runs/52316878247/job/161801740486) 保存了 110 个 performance_schema 定义、ca.pem 和 server-cert.pem，随后子进程 74 在 `0x7fffffb874f4` 耗尽 32 亿条指令。Apache 仍在运行。[上一次归档](https://github.com/Sanjeever/lxnt/actions/runs/52316604754/job/161800812233)有 28 个定义，尚无 CA 证书。失败日志在清理前统计已提交的 ZIP 条目，未同步的改动可能尚未写入归档。

在 macOS arm64 上单独用内存卷快照初始化固定 MySQL 镜像，创建日志表后在 `0x16b5590` 耗尽 80 亿条指令。下一轮对照为每个容器显式申请 120 亿条指令，允许子进程和重启使用更多 CPU 时间。默认仍为 2000 万条。改回 `--instructions 3200000000` 可复现 Windows 上限。本地重放还发现无超时的 rt_sigtimedwait 返回 ENOSYS。[信号等待探针](https://github.com/Sanjeever/lxnt/actions/runs/52318877470)已在 Linux 和 Windows 通过。

复用未变化的 64 KiB Deflate 块后，对 173 MiB 卷执行两次小范围覆盖写再同步保存的耗时下降。macOS arm64 上运行三轮 `BenchmarkVolumeSync/overwrite`，每轮 40 次，每次耗时从 11.47–11.70 毫秒降至 6.45–6.65 毫秒。归档从 2.47 MB 增至 2.49 MB。

### 先前上限与复现方法

在 `54d781e` 上，[Windows](https://github.com/Sanjeever/lxnt/actions/runs/52311259706/job/161782705073) 启动 Apache 并完成 InnoDB 初始化，随后 MySQL 在 mysql.ibd 偏移 10,485,760 处写入 1 MiB 失败。MySQL 报 EFAULT，子进程 73 随后在写地址 0x10 时出错。本地使用 `--dynamic-mib 288` 跟踪，mprotect 和 mmap 返回 ENOMEM，紧接着 pwrite64 收到空指针。提高诊断上限至 384 MiB 后，观测到分配量超过 288 MiB，MySQL 在四分钟诊断截止前已写入 performance_schema 文件。下一轮对照每个地址空间使用 320 MiB，默认仍为 64 MiB。

在 `2c1bab9` 上，[Windows](https://github.com/Sanjeever/lxnt/actions/runs/52310046487) 的 InnoDB 初始化耗时 10 秒，复用压缩条目前为 [63 秒](https://github.com/Sanjeever/lxnt/actions/runs/52309640366)。随后 MySQL 报 `Resource temporarily unavailable` 并中止。重启后的入口脚本耗尽指令预算。本地使用 `--threads 24` 重放，创建 mysql.ibd 后 clone 返回 EAGAIN。提高诊断上限后，运行到 25 个线程时停在 0x7fffff37c64f 的 PREFETCHNTA。下一轮对照使用 `--threads 32`。每个线程有独立解释器上下文，共享原有内存和指令预算。

在 `1fd99a9` 上，[Windows](https://github.com/Sanjeever/lxnt/actions/runs/52308493527) 完成 InnoDB 初始化，随后报告 `std::bad_alloc`。读取地址 0x8 的故障发生在生成崩溃报告时。本地使用 `--dynamic-mib 272` 重放，定位到 mprotect 和 mmap 返回 ENOMEM。将诊断上限设为 384 MiB 后，分配量达到 70,656 页（276 MiB），执行停在 PBLENDW。该次复测申请 288 MiB，比该观测值多 12 MiB。改回 272 可复现先前的预算。

在同一台 macOS arm64 主机上，前 864 次来宾卷同步保存累计耗时从全部重新压缩时的 79.2 秒降至[复用压缩条目](docs/architecture.zh-CN.md#本地-oci-镜像)后的 9.1 秒，压缩前的累计数据量分别为 139.2 GB 和 138.8 GB。两次使用同一固定 MySQL 镜像和 192 MiB 可写上限，期间调整了上述动态内存预算并补充 CPU 指令。这些数据来自本地同步保存诊断。

[144 MiB 对照](https://github.com/Sanjeever/lxnt/actions/runs/52307445237)写入 `#ib_redo29_tmp` 时，1 MiB 的请求写入 1,015,752 字节后停止。InnoDB 报 ENOSPC，之后重启发现数据目录已部分初始化。使用新管道和 `--writable-mib 144` 可复现。在 `8ad381c` 上，[Windows](https://github.com/Sanjeever/lxnt/actions/runs/52308253067) 使用 192 MiB 预算并对大文件启用快速压缩，InnoDB 在 74 秒后报告初始化完成。随后服务程序在 `0x1746bc9` 停在字节 CMPXCHG。此时存储引擎已初始化，数据库仍未完成配置或监听 3306 端口。

macOS arm64 重放同一初始化过程时，卷保存 864 次，来宾数据量最高 173,293,624 字节。在数据量同为 140,148,792 字节的四次保存中，未压缩时每次耗时 406–519 毫秒，使用 Deflate 快速压缩时为 72–77 毫秒。两种方式每次同步均刷盘并替换归档。提高预算后每容器最多多占用 48 MiB 内存，另需临时归档空间。旧版无法恢复压缩条目或更新过的卷根元数据。

[Windows 在 e46f8d8 上](https://github.com/Sanjeever/lxnt/actions/runs/52304354113)已启动 Apache 和 PHP，但 MySQL 的 find 无法遍历 `/var/lib/mysql-files`（999:999，权限 0750）。对照现在显式授权来宾 UID 0 [搜索镜像目录](docs/security.zh-CN.md#本地-docker-api)。移除 `--allow-image-search` 可复现拒绝访问。[MySQL 随后切换至 UID 999](https://github.com/Sanjeever/lxnt/actions/runs/52304765024) 并开始初始化。跟踪显示 openat 创建 `is_writable` 时标志为 0x1e8，返回 EINVAL。忽略未分配的位后，[InnoDB 开始初始化](https://github.com/Sanjeever/lxnt/actions/runs/52305106828)，先后停在 PBLENDVB 和 [CRC32](https://github.com/Sanjeever/lxnt/actions/runs/52305378885)。

[上限为 16 个线程时](https://github.com/Sanjeever/lxnt/actions/runs/52305759860)，mysqld 报 `Resource temporarily unavailable` 并中止。本地重放定位到 clone 返回 EAGAIN，提高上限后观测到 18 个存活线程。首次复测使用 `--threads 24` 预留六个名额，去掉该参数可恢复原来的 16 个。随后 [glibc 五次等待失败](https://github.com/Sanjeever/lxnt/actions/runs/52306449340)，进程停在 HLT。本地跟踪显示 futex 操作 0x89 返回 ENOSYS，其中一次距截止时间约一秒，另四次已经过期。支持限时等待后，接下来依次停在 [LOCK XOR](https://github.com/Sanjeever/lxnt/actions/runs/52306744175) 和 [PEXTRD](https://github.com/Sanjeever/lxnt/actions/runs/52306996762)。

Apache 等待数据库时曾耗尽 32 亿条指令。macOS arm64 上的 PID 1 反复调用无描述符、超时一秒的 pselect6，立即收到 ENOSYS。在启动后空闲阶段连续取五个一秒样本，支持 pselect6 后，每秒来宾指令数从约 3150 万至 3190 万降至 404。

在 `d7ae498` 上，[Windows 上的 MySQL 入口脚本](https://github.com/Sanjeever/lxnt/actions/runs/52301033567)执行到配置检查。服务程序为 56,730,048 字节的 ET_EXEC，超过 32 MiB 快照上限，还需要来宾 PT_INTERP。上限提高到 56 MiB 并支持固定地址加载后，[两端探针](https://github.com/Sanjeever/lxnt/actions/runs/52301616524)均退出 24。Windows 上的服务程序随后依次执行到 [PINSRQ](https://github.com/Sanjeever/lxnt/actions/runs/52301616605)、[ROUNDSD](https://github.com/Sanjeever/lxnt/actions/runs/52301770128)、[PINSRD](https://github.com/Sanjeever/lxnt/actions/runs/52302495457)、[PEXTRQ](https://github.com/Sanjeever/lxnt/actions/runs/52302830632)、[FWAIT](https://github.com/Sanjeever/lxnt/actions/runs/52303194030) 和 [PMOVSXDQ](https://github.com/Sanjeever/lxnt/actions/runs/52303534553)。

在 macOS arm64 上，WordPress 入口脚本生成配置时需要 /dev/urandom，清理 Apache PID 文件时需要 unlinkat。Apache 通过 dup3 重定向标准错误。PHP 在已占用 33,580 页时申请 32,768 个共享页，超过 57,344 页的限制。Apache 首次启动成功时，每个地址空间申请 272 MiB，比分配后的用量高约 13 MiB。fork 时可能复制私有页。改回 `--dynamic-mib 224` 可复现先前的预算。

使用 272 MiB 后，Apache 启动，但五个工作进程在阻塞 accept 时报 AH02179。回环请求等待 10 秒后超时。[修复 accept](https://github.com/Sanjeever/lxnt/actions/runs/52303805412) 后，两次请求 /license.txt 均返回 HTTP 200，内容与镜像中 19,903 字节逐字节一致。安装页遇到 LZCNT 编码，按原有 BSR 语义执行后，同一请求返回 HTTP 500，提示数据库连接失败。此诊断单独运行 WordPress，未启动 MySQL。Compose 验收仍未通过。

在 `8bea44d` 上，[文件系统探针](https://github.com/Sanjeever/lxnt/actions/runs/52271460854)通过。[Windows 上的 tar](https://github.com/Sanjeever/lxnt/actions/runs/52298330470/job/161739024455) 在 `./wp-admin/css/colors/blue` 和卷根报错。macOS arm64 重放定位到带 AT_SYMLINK_NOFOLLOW 的 fchownat 和 fchmodat2。处理这两个调用后，tar 剩余的错误来自对 `.` 执行的 utimensat、fchownat 和 fchmodat。在 `a750a3c` 上，[Windows](https://github.com/Sanjeever/lxnt/actions/runs/52300758088/job/161747226549) 完成 WordPress 复制，开始生成 wp-config.php。[Linux](https://github.com/Sanjeever/lxnt/actions/runs/52300758088/job/161746789312) 发布并回读了文章和附件，删除两个卷后重新绑定端口 8080。

Windows 对照现在显式使用 `--cpu-level x86-64-v2`。移除此选项可复现 glibc 最初的 CPU 检查失败。随后[内核版本检查](https://github.com/Sanjeever/lxnt/actions/runs/52298913119)将 `LXNT` 解析为零。镜像内 libc 的 ABI 注记指定 GNU/Linux 3.2.0。改用 `3.2.0-lxnt` 后，加载器先后执行到 [RDSSPQ](https://github.com/Sanjeever/lxnt/actions/runs/52299420836) 和 [BND JMP](https://github.com/Sanjeever/lxnt/actions/runs/52299721621)。在 `aad273f` 上，[MySQL](https://github.com/Sanjeever/lxnt/actions/runs/52300332418) 启动入口脚本，子进程 4 停在 PMAXSD。

WordPress 镜像层 `sha256:f37939a8c4abed368841b9676db5e59dba7914ebae987ae73eae61ba2c8e7dbb` 的 `usr/src/wordpress` 下有 4705 项，普通文件共 137,469,036 字节。首次完成复制时，每个卷申请 5120 项，每个容器申请 144 MiB 可写空间。在原参数位置改回 `--volume-entries 1024` 和 `--writable-mib 48` 即可对照先前限制。默认预算仍为 256 项和 16 MiB。

## 已验证

在 `3f8802b` 上，[Windows LXNT](https://github.com/Sanjeever/lxnt/actions/runs/52256593708/job/161600329617) 和 [Linux Docker](https://github.com/Sanjeever/lxnt/actions/runs/52256593708/job/161600110002) 使用原版上游项目从空卷启动。宿主通过 127.0.0.1:8080 上的 Adminer 登录 `db` 上的 PostgreSQL，提交并读回 `lxnt-adminer-19-restart`。执行 `docker compose restart db` 后，容器 ID 相同，启动时间改变。新的 Adminer 会话在写入前读回同一行。两端均检查服务日志，执行 `docker compose down -v`，确认项目容器、网络和匿名卷已移除，并重新绑定 8080 端口。[完整 CI](https://github.com/Sanjeever/lxnt/actions/runs/52256592813) 通过。

Windows 使用 Go 解释器、Docker CLI 27.5.1 和 Compose 2.40.1。管道进程报告 `elevated=false Users=true Administrators=false`。Linux 使用 Docker CLI 28.0.4 和 Compose 2.38.2。[脚本](test/reference/postgres-adminer.sh)核验上游文件、固定的 PostgreSQL 19.0 和 Adminer 6.3.2 清单、镜像 ID 和服务配置。执行 `gh workflow run postgres-adminer.yml --ref main` 可复现。[宿主客户端](test/reference/adminer.php)仍将每次请求限制在 15 秒内。

与[首次请求超时](https://github.com/Sanjeever/lxnt/actions/runs/52244960336)时相比，对照调整了两个显式 Windows 参数。[累计 64 次 fork](https://github.com/Sanjeever/lxnt/actions/runs/52251513579) 时，PostgreSQL 无法为连接创建进程。[26 亿条指令](https://github.com/Sanjeever/lxnt/actions/runs/52254943710)时，子进程 71 在事务请求后耗尽预算。通过时使用 `--forks 80 --instructions 3200000000`，同时存活的后代仍限 16 个，重启沿用剩余指令额度。默认仍为 16 次 fork、2000 万条指令。将脚本中相应选项改回即可复现旧设置。测试还需要启用大镜像、Intel 厂商标识、224 MiB 动态内存、48 MiB 可写文件空间和 1024 个卷条目。

在 i5-10400 和 Go 1.27.5 上，两次本机离线重放使用同一已初始化卷的副本，在事务请求期间采集 CPU 性能数据。减少复制并将解码缓存从 4096 项扩大至 16,384 项后，耗时从 48.8 秒降到 29.8 秒。两次均返回六条语句成功。另一次本机重放使用 120 秒诊断超时，数据库两次启动、处理请求及读回共消耗 582,166,632 条指令。结合此前初始化和建库测量，全程预计约需 31 亿条指令。更高的预算允许消耗更多 CPU 时间，长时间运行的每棵来宾进程树的解码表空间增至原来的四倍。

本次验证同一容器正常关闭后重启。容器替换和崩溃恢复仍未验证。Windows 关闭日志中出现 `could not flush dirty data: Function not implemented`，随后数据库完成检查点并正常关闭。其他警告涉及 touch、chmod 和 sched_getaffinity。请使用可信输入，遵守[隔离限制](docs/security.zh-CN.md)。

两次本机重放在读回前报 `The futex facility returned an unexpected error code.`。跟踪显示进程 33 使用操作码 0x109 等待，期望值为 0，未设超时。在 `608891f` 上，[共享 futex 探针](test/reference/probes/shared-futex.s)已在 [Linux 和 Windows](https://github.com/Sanjeever/lxnt/actions/runs/52257732721) 上完成 fork 后跨进程唤醒。[完整 Compose 对照](https://github.com/Sanjeever/lxnt/actions/runs/52257733511)再次通过，包括重启前后读回和资源清理。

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
