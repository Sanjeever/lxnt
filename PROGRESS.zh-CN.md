# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**进行中 · [WordPress 与 MySQL](test/reference/wordpress-mysql.sh)。** 首个上游 Compose 项目和四项官方镜像验收均已在 Windows x64 普通账户下通过。

## 从这里接续

最新一批改动支持 mkdirat、通过描述符修改权限和归属、utimensat，并提高可显式授权的卷预算。Windows amd64 本机在 `$env:GOFLAGS='-p=1'` 下执行 `.\verify.ps1 -Full` 通过。接续时先检查本次推送的 CI，核对 Linux 和 Windows 的 directory-fd、fd-owner、file-time 探针。再执行 `gh workflow run wordpress-mysql.yml --ref main`。完整应用对照需要手动触发，这批改动尚未运行。检查 tar 首个剩余错误，确认是否还需更新卷根目录自身的元数据。MySQL 的 glibc 检查仍待解决。

在 `aa184d5` 上，[Linux 和 Windows](https://github.com/Sanjeever/lxnt/actions/runs/52269497638) 的标量、向量和 PCMPISTRI 探针输出一致。[WordPress](https://github.com/Sanjeever/lxnt/actions/runs/52269499600/job/161643128774) 越过 PCMPGTW 进入 tar 解包。本机 Windows 重放记录到以下调用返回 ENOSYS，包括为 `./wp-admin` 调用 mkdirat、对描述符 3 调用 utimensat、用 fchown 设置 33:33 和用 fchmod 设置 0644。MySQL 仍要求 x86-64-v2。

WordPress 镜像层 `sha256:f37939a8c4abed368841b9676db5e59dba7914ebae987ae73eae61ba2c8e7dbb` 的 `usr/src/wordpress` 下有 4705 项，普通文件共 137,469,036 字节。Windows 对照现为每个卷申请 5120 项，为每个容器申请 144 MiB 可写空间。在原参数位置改回 `--volume-entries 1024` 和 `--writable-mib 48` 即可对照先前限制。默认预算仍为 256 项和 16 MiB。

在 `5c8cac1` 上，[Windows](https://github.com/Sanjeever/lxnt/actions/runs/52265912280/job/161631328026) 创建了两个命名卷并按原配置启动两个容器。管道启动者显式授权八个环境变量名和两个卷。MySQL 的 `/usr/bin/env` 本身也是脚本，启动时未通过 ELF 文件头检查。WordPress 进入初始化复制阶段，子进程 6 写满管道后停止。

在 `d699d93` 上，支持[嵌套解释器](https://github.com/Sanjeever/lxnt/actions/runs/52267074979)后 MySQL 进入 glibc，报告 [`Fatal glibc error: CPU does not support x86-64-v2`](https://github.com/Sanjeever/lxnt/actions/runs/52267076151) 并以 127 退出。在 `e6129fd` 上，支持[阻塞写入](https://github.com/Sanjeever/lxnt/actions/runs/52268222028)后，[WordPress](https://github.com/Sanjeever/lxnt/actions/runs/52268223533) 推进到子进程 7 的 `0x55550002248c: PCMPGTW X5, X3`。两个服务都未就绪。

在 `bc79a74` 上，[Linux Docker 28.0.4 与 Compose 2.38.2](https://github.com/Sanjeever/lxnt/actions/runs/52261249528/job/161615389700) 在替换前后都读回 `/?p=5` 和 `lxnt-upload.txt`，并通过清理检查。[Windows Docker CLI 27.5.1 与 Compose 2.40.1](https://github.com/Sanjeever/lxnt/actions/runs/52261249528/job/161615713184) 拉取 MySQL 时停在 `apply layer 0: unsupported layer entry "dev/console" (type 51)`。管道进程报告 `elevated=false Users=true Administrators=false`。就绪检查现已区分 MySQL 的 3306 端口和 X Plugin 的 33060 端口，Linux 日志中两者都有。

遮住设备条目并调整[镜像上限](docs/architecture.zh-CN.md)后，[Windows](https://github.com/Sanjeever/lxnt/actions/runs/52262325417) 拉取 MySQL 成功，但拒绝本地标签 `mysql:8.0`。支持[数字版本标签](https://github.com/Sanjeever/lxnt/actions/runs/52263572610)后，WordPress 导入停在 `/var/www/html` 下的四个预置目录。Windows 离线导入合并各层后，MySQL 有 25,455 个条目，WordPress 有 20,723 个。

在 `07fa62c` 上，[Windows](https://github.com/Sanjeever/lxnt/actions/runs/52264396304/job/161626194252) 成功拉取两个镜像、打标签、检查镜像并创建网络。Compose 创建 `lxnt-wp_wordpress` 时停在 `expected an anonymous local volume without options`。项目需要两个独立的命名卷，分别由对应服务独占，移除容器后能够复用。[Linux](https://github.com/Sanjeever/lxnt/actions/runs/52264396304/job/161625802437) 在收紧端口检查后再次通过。

运行 `gh workflow run wordpress-mysql.yml --ref main` 对照 Linux Docker 和 Windows LXNT。此前的 Adminer 验收重启同一个数据库容器。本次要替换两个服务的容器，并从两个命名卷恢复数据。

使用 Docker 的[原版 Compose 文件](https://github.com/docker-library/docs/blob/d3125a56d463b5274635f4b21f46b008628a0d61/wordpress/compose.yaml)。脚本固定 MySQL 8.0.46 和 WordPress 7.2.0 Apache 的 linux/amd64 清单和配置 ID。在空引擎中分别打上 `mysql:8.0` 和 `wordpress` 标签，执行 `docker compose up -d --pull never`。[宿主客户端](test/reference/wordpress.php)通过 127.0.0.1:8080 安装并登录 WordPress，上传文本文件，发表含附件链接的文章。匿名访问公开文章，逐字节核对附件。执行 `docker compose down` 后保留两个卷，再次启动，确认两个容器 ID 都已更换，写入前访问原链接读回内容。检查两个服务的日志，执行 `down -v`，确认资源清理并重新绑定 8080 端口。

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
