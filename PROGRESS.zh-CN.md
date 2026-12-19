# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**当前验收项 · [PostgreSQL 与 Adminer](docs/roadmap.zh-CN.md#现有项目)。** 四项官方镜像验收均已在 Windows x64 普通账户下通过。

## 从这里接续

在 `d62e3e8` 上，[Windows](https://github.com/Sanjeever/lxnt/actions/runs/50501229689) 输出 `running bootstrap script ... ok`，进入引导后初始化。[上一次运行](https://github.com/Sanjeever/lxnt/actions/runs/50500824128)无法启用 10 秒 SIGALRM 计时器。[计时器探针已在 Linux 和 Windows 通过](https://github.com/Sanjeever/lxnt/actions/runs/50501229075)，postgres --single 现停在 `guest child 39: instruction limit reached at 0x7fffff893d38`，预算为八亿条指令。Adminer 仍无法监听 [::]:8080。

在 macOS arm64 上单独重放相同 PostgreSQL 镜像，使用全新卷，临时上限为 12 亿条指令。计时器到期后，来宾重新设置计时器。解释器约在第 8.85 亿条指令处遇到 UNPCKLPS。应用 `bd7cf65` 后，同一重放约在第 9.01 亿条指令处停在 `guest child 39: unsupported prefix at 0x7fffffe167b0: PINSRW X0, [RCX], 0x0`。指令字节以 `66 0f c4 01 00` 开头。耗时 62.79 秒，RSS 峰值 1,314,897,920 字节。这次重放使用 Go 解释器，未经过 Compose。

`bd7cf65` 已通过本地 `./verify.sh`。接续时先用 `gh run list --commit "$(git rev-parse origin/main)"` 检查包含该提交的推送，再运行下方对照。UNPCKLPS 的 Windows 验证待完成。仓库当前八亿条指令的预算会让本地重放在该指令之前停止。下一步在 Windows 建立能覆盖 PINSRW 位置的可比运行，验证插入 16 位内存操作数时保留其他分量。保留原有 SQL、重启和清理检查。

运行 `gh workflow run postgres-adminer.yml --ref main` 发起[对照](.github/workflows/postgres-adminer.yml)。[脚本](test/reference/postgres-adminer.sh)使用上游原版 Compose 文件和固定清单的 PostgreSQL 19.0、Adminer 6.3.2。[宿主客户端](test/reference/adminer.php)通过 127.0.0.1:8080 上的 Adminer 提交 SQL，重启同一数据库容器后建立新会话读回数据。

[Linux Docker](https://github.com/Sanjeever/lxnt/actions/runs/50450208897/job/155666391532) 在 `docker compose restart db` 前后都读到 `lxnt-adminer-19-restart`。容器 ID 不变，启动时间变化。服务日志、匿名卷清理和端口复用检查均通过。Windows 尚未达到数据库就绪、Adminer 登录和重启读回步骤。

Windows x64 上的 LXNT Go 解释器以普通账户运行（`elevated=false Users=true Administrators=false`）。Docker CLI 27.5.1 和 Compose 2.40.1 从[拒绝 usr/bin/chage](https://github.com/Sanjeever/lxnt/actions/runs/50451369159) 推进到两个镜像都能拉取、打标签、检查和启动。set-ID 文件保留元数据并禁止执行。检查确认重启策略、数据库环境、私有 128 MiB /dev/shm、/var/lib/postgresql 上的[匿名卷](https://github.com/Sanjeever/lxnt/actions/runs/50486920347)和回环端口映射。管道所有者显式授权 POSTGRES_PASSWORD 和固定 Adminer 清单的端口转发。

[一次运行](https://github.com/Sanjeever/lxnt/actions/runs/50494817384)报告 `modified guest signal context is unsupported`。本地在 initdb 前也发生过一次。若再次出现，记录来宾信号和 ucontext 中变化的字段。PHP 通过 OPcache 加锁后报告 `Failed to listen on [::]:8080 (reason: php_network_getaddresses: getaddrinfo for :: failed: Name has no usable address)`。本地跟踪显示 socket(AF_INET6, SOCK_DGRAM, 0) 返回 EAFNOSUPPORT。宿主入口保持为 IPv4 回环地址。

对照显式指定 `--forks 48 --dynamic-mib 224 --writable-mib 32 --volume-entries 512`。在 192 MiB 下，分配 159,858,688 字节共享内存失败。缩小缓冲区重试用完引导前最后两次 fork。在 224 MiB 下，[32 次 fork 的对照](https://github.com/Sanjeever/lxnt/actions/runs/50497250457)运行到 WAL 初始化。延长本地运行后，约用 7.02 亿条指令完成引导，第 33 次 fork 返回 EAGAIN。累计上限改为 48 次后，同时存活的后代仍限 16 个。本地运行到计时器失败时 RSS 峰值为 1,218,347,008 字节。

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
