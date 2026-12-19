# 测试策略

[English](testing.md) · [首页](../README.zh-CN.md)

## macOS 本地开发

在仓库根目录执行 `./verify.sh`，需要 Git、Go 1.23.12 或更高版本、Bash、unzip、shasum 和 jq。脚本核对 ELF 输入清单和摘要，运行单元测试，将本机 CLI 和运行器结果与仓库内的 Linux 参考用例对比，覆盖本地 OCI 镜像。遇到跳过的测试或缺少必要对比时会失败。通过后交叉编译 Windows amd64 CLI 和测试程序，退出时清理 `.tmp/` 下本次生成的临时文件。

`verify.sh` 或 [macOS 工作流](../.github/workflows/macos.yml)本身变化时，工作流会复跑本地检查。需要独立宿主验证时可执行 `gh workflow run macos.yml --ref main`。Windows 作业执行完整应用测试、命名管道、Docker 客户端和 BuildKit 对比。便携包由独立作业验证。按[开发流程](development.zh-CN.md#批量推送与跟进-ci)跟进推送 SHA 对应的全部适用作业。

## Windows 本地开发

在可信的 Windows x64 工作区使用 PowerShell 和 Go 1.23.12 或更高版本。日常开发安装 Git 和 Go 即可。Go 下载过依赖后，标准验证可离线运行，无需 Linux 虚拟机、WSL、SSH 或 GitHub 账号。

| 命令 | 验证范围 |
| --- | --- |
| `.\verify.ps1 -Quick` | 迭代时运行单元测试，跳过参考结果和 CLI 对比。 |
| `.\verify.ps1` | 构建 `.tmp/lxnt.exe`，执行单元测试，比较运行器和 CLI 与 Linux 上的 30 个 ELF 用例，含双层 OCI 镜像，检查异常输入。 |
| `.\verify.ps1 -Full` | 加测 10 个静态 BusyBox、14 个 Alpine 用例、Docker CLI 和 Compose 资源查询。 |
| `.\verify.ps1 -Benchmark` | 在标准验证后加测解释器和 CLI 启动性能，可与 `-Full` 同用。 |
| `.\verify.ps1 -BuildKitLayouts .tmp/linux/buildkit` | 使用 Windows CLI 运行两份外部 [BuildKit](#buildkit) 产物，可与 `-Full` 同用。 |
| `.\verify.ps1 -Portable` | 构建并测试 Windows x64 便携包 `.tmp/lxnt-windows-amd64.zip`，可与 `-Full` 同用。 |

用 `-Verbose` 查看各项测试。验证期间脚本会设置 `CGO_ENABLED=0`、`LXNT_REFERENCE` 和 `LXNT_CLI`，结束后恢复原有环境。直接执行 `go test ./...` 可能跳过对比。标准和完整验证遇到输入过期、测试跳过或缺少必要结果时会失败。

[参考快照](../test/reference)包含项目自行构建的 ELF 和 Linux 原始观测结果。首批数据来自 [ELF](https://github.com/Sanjeever/lxnt/actions/runs/50196228798)、[BusyBox](https://github.com/Sanjeever/lxnt/actions/runs/50087312491) 和 [Alpine](https://github.com/Sanjeever/lxnt/actions/runs/50196719926) 工作流。每个 ZIP 的 `inputs.sha256` 记录 Linux 脚本和对应汇编源码或来宾版本配置的摘要，统一用 LF 换行。ELF 包内的 `build.txt` 记录源码提交、Linux 宿主和 binutils 版本。修改 Go 代码时可复用输入一致的快照。新增 ABI 用例需要真实 Linux 观测结果。

## GitHub Actions 上的 Linux 基准

向 `main` 推送或提交拉取请求时，涉及 Go 源码或模块文件、测试、验证入口、Git 属性或[工作流](../.github/workflows/linux-reference.yml)本身的变更会触发验证。三个 Ubuntu 24.04 任务执行 [Linux 脚本](../test/reference)，与 BuildKit 作业并行。Windows 使用新基准、BuildKit 镜像和便携打包选项运行完整验证，并逐文件核对仓库快照，排除随每次运行变化的 `build.txt`。手动触发还会测量启动性能。

修改测试程序、输入或构建命令时，先跑针对性测试。通过 PR 或在 fork 中获授权的分支上手动触发。使用产物前核对源码、运行 SHA、Linux 任务日志和产物内容。快照过期可能导致 Windows 任务失败，此时 Linux 任务可能已上传有效结果。14 天内用 GitHub CLI 下载指定运行，或把各产物分别解压到新目录下对应的同名子目录。

```powershell
gh workflow run linux-reference.yml --ref <branch> -R <owner>/lxnt
gh run list --workflow linux-reference.yml -R <owner>/lxnt
gh run download <run-id> -R <owner>/lxnt -D .tmp/linux-<run-id>
.\verify.ps1 -RefreshReference .tmp/linux-<run-id>
.\verify.ps1 -Full
```

运行前替换尖括号内的占位符。刷新目录可以单独包含 `elf/`，也可以同时包含 `elf/`、`busybox/` 和 `alpine/`。脚本先用当前代码验证下载结果，再替换有变化的 ZIP。审查变更并随源码一起提交。禁止用 LXNT 输出生成预期结果。确认更新后的版本通过新一轮 CI。

## 在 Windows 上验证官方 Alpine

[Windows 验收脚本](../test/ordinary-user.ps1)在一次性 GitHub 运行器上创建临时本地用户。`lxntcheck` 构建在每条命令执行前检查自身进程令牌。用户 SID 必须匹配该账户，进程须未提权，Users 组已启用且 Administrators 组未启用。作业单独打印结果，与来宾输出分开。常规构建不包含此检查。

Alpine 脚本保留默认来宾 1000:1000 的测试，再用 `--image-user` 以来宾 0:0 重跑两组输入。Linux 检查固定镜像的 User 设置为空。

[官方 Alpine 对照工作流](../.github/workflows/official-alpine.yml)在推送到 main 或提交 PR 时检查 Go 代码、模块文件、Git 属性、对照脚本及其工作流的变更。用 `gh run list --workflow official-alpine.yml --commit <sha>` 匹配运行。手动触发时执行 `gh workflow run official-alpine.yml --ref main`。核对两个作业和首条诊断。Linux 参考工作流另有独立的 minirootfs 测试。

[脚本](../test/reference/official-alpine.sh)用 Skopeo 复制固定的 linux/amd64 清单，校验摘要，在 Linux 上运行两次原镜像。Windows 使用同一份镜像布局和标准输入字节，采用 `run` 默认预算。出现运行时诊断或标准输出、标准错误、退出码任一差异时，对比失败。两份产物分别保留 Linux 输入和结果、Windows 实测记录，保存 14 天。

本地复现时，用 `gh run download <id> -n official-alpine -D .tmp/official-alpine` 下载到新目录，再执行 `bash test/reference/official-alpine.sh lxnt`。每次运行在 `.tmp/lxnt-alpine/` 下新建结果目录。macOS 实测用于诊断。

## 在 Windows 上验证官方 Redis

Windows 作业在同一临时普通账户下运行两个容器。脚本完成默认来宾测试后，用 `--image-user` 和新卷重复验证。单独复现第二组可执行 `bash test/reference/official-redis.sh lxnt --image-user`。

[Redis 对照工作流](../.github/workflows/official-redis.yml)在推送到 main 或提交 PR 时检查 Go 代码、模块文件、Git 属性、对照脚本及其工作流的变更。手动触发时执行 `gh workflow run official-redis.yml --ref main`。

[脚本](../test/reference/official-redis.sh)使用官方 Redis 7.2.11 Alpine 的 linux/amd64 清单、原始启动配置和独立卷。两端都需要回环端口 16379 空闲。[宿主客户端](../test/reference/redis-client.go)检查 SET、GET、SAVE 和 SHUTDOWN NOSAVE。写入未保存的新值后，在同一端口启动替代容器，必须读回已保存的值。每次运行都检查就绪、退出码 0 和移除结果。保存的日志须与进程输出流一致，并包含停机记录和对应的保存或恢复一个键的记录。

用 `gh run download <id> -n official-redis -D .tmp/official-redis` 下载到新目录，再运行 `bash test/reference/official-redis.sh lxnt`，每个容器的预算为 1 亿条指令。在 `.tmp/lxnt-redis/` 下查看输出流、退出码和独立诊断。

## 在 Windows 上验证官方 nginx

向 main 推送或提交 PR 时，若涉及 Go、模块文件、Git 属性、工作流或脚本，会运行[nginx 对照](../.github/workflows/official-nginx.yml)。手动触发时执行 `gh workflow run official-nginx.yml --ref main`。[脚本](../test/reference/official-nginx.sh)使用官方 nginx 1.28.0 Alpine 的 linux/amd64 镜像，保留原入口、命令和自动工作进程配置。Windows 用 `--image-user` 匹配 Docker 默认的来宾 UID 0。移除此选项可复现根用户所属缓存目录的权限错误。

两端都需要回环端口 18080 空闲。每个容器在 HUP 前处理两次请求，替换工作进程后再处理一次。检查 HTTP 200、页面内容一致、访问日志字节数匹配、QUIT 优雅停机、工作进程和主进程正常退出、保存的日志与两路输出一致，以及移除结果。第二个容器复用端口，在 `/usr/share/nginx/html/index.html` 只读挂载文件。

用 `gh run download <id> -n official-nginx -D .tmp/official-nginx` 下载到新目录。执行 `bash test/reference/official-nginx.sh lxnt full` 检查两个容器，再执行 `bash test/reference/official-nginx.sh lxnt startup` 单独检查取消执行（退出码 137）。在 `.tmp/lxnt-nginx/` 下查看输出流、退出码和独立诊断。

## 本地 OCI 镜像

[Linux 参考脚本](../test/reference/elf.sh)将 [oci.s](../test/fixtures/oci.s) 编译产物和旧文件 `state` 放入 gzip 层，再用 tar 层中的 whiteout 删除 `state`。Linux 在没有 `state` 的工作目录中用相同参数和环境直接运行 ELF。Windows 比对镜像内外的 ELF，复用同一份已加载镜像运行两次，再通过 CLI 运行两次。每次都应确认 `state` 不存在，创建文件并写入环境变量值，读回后输出 `OK`，退出 28。CI 递归比较镜像目录内的全部文件，包括固定摘要的清单。

## 静态 BusyBox

Linux 作业按 `guests.json` 的摘要缓存 BusyBox 可执行文件。每次执行前均核对固定的 SHA-256，包括缓存命中时。摘要不匹配会导致作业失败。每次运行都重新生成观测结果和输入摘要。

完整验证首次运行时下载[固定版本的来宾程序](../test/reference/guests.json)，缓存在 `.tmp/guests/`，每次运行均核对 SHA-256。Alpine 用 Windows 自带的 `tar.exe` 解压。第三方可执行文件保留在 Git 仓库之外。Linux 使用空环境和非 root 用户跟踪 BusyBox 1.35.0，要求系统中不存在 `/etc/busybox.conf`。比较普通、无参数和 UTF-8 的 echo，二进制输入、EOF、缺失文件、空目录，以及逆序载入两个文件后的拼接与目录排序。

HTTP 用例对同一请求和文件运行 BusyBox `httpd -i -h .`。Linux 使用标准流。Windows 通过真实回环连接发送请求，在进程退出后重新绑定端口。两端分别检查 Date、Last-Modified 和 ETag 中的时间及大小。其余响应字节、标准错误和退出状态须一致。

## Alpine 用户空间

Linux 显式调用 Alpine 3.22.8 的 musl，记录两个 ELF 的摘要。Windows 核对摘要，比较三组 echo 和 `sh -c 'printf "LXNT\n" && exit 37'` 的标准输出、标准错误、退出状态和独立诊断。运行器单独检查 musl 的两次 RELRO 请求、只读页及各保护区后紧邻的可写字节。双子进程管道检查 `printf`、`read`、重定向到标准错误、恢复标准输出和退出状态 37。文件重定向用例由子进程截断文件，父进程追加内容并读回 `LXNT!\n`。

外部管道的第二个子进程执行 musl，加载 BusyBox `cat`。Linux 在工作目录创建硬链接，让两端在单层根目录执行相同命令。CLI 应退出 37，两个输出流和诊断均为空。运行器逐字节比对 Linux 的 `result.bin`。另一个由[参考脚本](../test/reference/alpine.sh)构建的 PIE 通过 PLT 调用 `./libadd.so` 中的 `add_seven(20)`，退出 27。

Redis 用例使用固定摘要的 Alpine 3.21 Redis 7.2.11 APK，搭配 Alpine 3.22.8 的加载器和 OpenSSL 库。两端均校验四份 ELF 摘要。完整验证后可用下列命令查询版本。指令预算为两千万条，Windows 测试超时为 15 秒。服务运行另行验证。

```powershell
$root = '.tmp/guests/alpine'
.\.tmp\lxnt.exe exec --instructions 20000000 --executable "$root/usr/lib/libcrypto.so.3" --executable "$root/usr/lib/libssl.so.3" --executable "$root/usr/bin/redis-server" "$root/lib/ld-musl-x86_64.so.1" --library-path . ./redis-server --version
```

[Alpine 作业](../test/reference/alpine.sh)启动 Redis 回环服务，检查 SET 和 GET，保存 `LXNT`，改写为 `saved` 后再次保存。随后写入 `unsaved` 并执行 SHUTDOWN NOSAVE。新服务必须读到 `saved`，关闭后释放端口。跟踪日志记录两次 RDB 替换过程。

[Windows CLI 用例](../internal/runner/redis_test.go)通过 musl 运行同一服务端，使用 `--publish 0:16379`，待服务经历空闲轮询后用三个独立连接发送 SET、GET 和 SHUTDOWN NOSAVE。检查原始响应、EOF、退出状态 0 和端口重新绑定。此用例禁用持久化。完整验证后可沿用上文的 `$root` 启动服务。

```powershell
.\.tmp\lxnt.exe exec --instructions 20000000 --publish 0:16379 --executable "$root/usr/lib/libcrypto.so.3" --executable "$root/usr/lib/libssl.so.3" --executable "$root/usr/bin/redis-server" "$root/lib/ld-musl-x86_64.so.1" --library-path . ./redis-server --bind 127.0.0.1 --port 16379 --save '' --appendonly no
```

完整验证还会用已校验的服务端、加载器和两份 OpenSSL 库[组装单层 Redis OCI 镜像](../internal/runner/image_test.go)。测试先核对固定的清单摘要，再通过 `lxnt run` 重复三次连接验证。镜像保存在本机来宾缓存中，采用专用的单层根目录布局，未从镜像仓库拉取。

[持久化用例](../internal/runner/redis_test.go)复用同一镜像并指定新卷 `--volume`。重现 Linux 的两次保存后，在关机前确认卷中只有一个非空的 `dump.rdb`，随后写入未保存的值。执行 SHUTDOWN NOSAVE 后，第二个 CLI 进程在任何新写入前必须读到 `saved`。两个进程均须以 0 退出并释放端口。自动快照、AOF 和断电恢复仍待验证。

生命周期用例用独立的 `--state` 和 `--volume` 目录启动同一 Redis 镜像。核对摘要、地址和预算，保存 `LXNT` 后覆盖同一键。在 Windows 上保持读句柄打开，阻止替换卷归档。SAVE 须返回 `-ERR`，GET 仍须返回 `unsaved`，卷目录不能残留临时归档。

测试读取运行日志，并确认运行期间拒绝移除。请求宿主取消执行后，检查 CLI 状态 137 和保存的日志字节，移除状态目录，再重新绑定端口。新进程复用保留的卷，必须读到 `LXNT`。双层镜像用例另行验证来宾退出 28 和单条指令预算耗尽时的失败。

卷用例在 OCI 镜像中运行 Alpine 管道，移除服务状态，再次启动后覆盖 `result.bin` 并耗尽指令预算。第三次运行通过 BusyBox `cat` 读取已保存的数据，与 Linux 管道结果逐字节比对。

### Redis 保存中断

本机 Windows 探针在运行器调用真实卷保存函数、第三次成功替换归档后关闭停止通道。第一次 SAVE 先提交临时 RDB，再提交最终文件名。第二次 SAVE 在文件同步后、改名前中断。重新打开的卷包含 106 字节的 `dump.rdb` 和 109 字节的 `temp-1.rdb`。重启 Redis 读到先前保存的 `previous`，再次 SAVE 后卷中只剩一个 `dump.rdb`。此受控中断探针未纳入常规验证，未模拟断电。

## Docker CLI

[Windows 脚本](../test/reference/official-docker.sh)在同一个临时普通账户下运行管道服务、Docker CLI、Compose 和 Redis 客户端。服务启动时核验自身的 Windows 进程令牌。

执行 `gh workflow run docker-pull.yml --ref main` 触发[官方镜像工作流](../.github/workflows/docker-pull.yml)。Windows 使用 Docker CLI 27.5.1、Compose 2.40.1 和新的 LXNT 管道，每容器一亿条指令。Windows 从 Linux 作业下载输入和对照结果，无需下载 OCI 布局。API 启动者授权三个清单引用、一个卷目录和只读测试页面。

1. 确认初始镜像列表为空。从 Docker Hub 拉取三个镜像，逐一按摘要检查。
2. 执行两次 Alpine `docker run --rm -i`。与 Linux 逐一比较两路输出和退出码，要求最终容器列表为空。
3. 在 127.0.0.1:16379 上复用同一个卷[运行两次 Redis](../test/reference/official-redis.sh)。对比两端宿主客户端的回复，验证容器移除和卷清理。
4. 在 127.0.0.1:18080 上[运行两次 nginx](../test/reference/official-nginx.sh)，包括挂载页面。发送 HUP 和 QUIT，逐次对照 Linux 的 HTTP 响应正文，核对日志并移除两个容器。
5. 用已拉取的镜像[通过 Compose 启动 Redis 和 nginx](../test/reference/official-compose.sh)。在项目网络内运行 Alpine shell，用 `nc redis 6379` 发送 PING 和 QUIT，用 wget 获取 `http://nginx/`。核对两个服务的日志，要求 `compose down -v` 后项目容器和网络列表均为空。

完整验证将[官方 Windows 压缩包](https://download.docker.com/win/static/stable/x86_64/docker-27.5.1.zip)下载到 `.tmp/docker-client`。验证器核对压缩包和解压出的客户端 SHA-256，使用临时配置运行 Docker CLI 27.5.1（9f9e405）。[测试](../internal/runner/docker_test.go)创建并选中上下文，按 [API 1.47 定义](https://github.com/moby/moby/blob/v27.5.1/api/swagger.yaml) 核对 `docker version`，再于 API 进程退出后重新绑定端口。无需安装 Docker 或运行 Docker 守护进程。

验证器每次核对 [Compose 2.40.1 Windows 插件](https://github.com/docker/compose/releases/tag/v2.40.1)的 SHA-256。临时 Docker 配置指定此插件。Compose 解析[两个服务](../test/compose.yaml)，两者均固定到本地组装的 Redis 清单摘要。选中无关服务时，`ps --all --quiet` 应为空。只读接口应允许 `up --no-build --pull never --detach` 查询网络，在创建网络时拒绝请求。

使用 `api --pipe --image` 时，Compose 创建默认网络和两个容器。Docker 查询两个容器的 created 状态，按项目标签筛选网络。后台启动后，测试分别检查两份 Redis 就绪日志，通过 `compose port` 按服务名查询地址，在同名键下写入不同值。测试拒绝移除运行中的服务，停止 `cache` 并核对退出码 137、保留的日志和 `queue` 的 GET 结果。执行 `compose down` 后，容器和网络列表都应为空，两个端口均可复用。这项示例验证宿主侧服务发现。

`docker ps` 应列出运行中的 Redis 和分配的宿主端口，停止后不再显示。添加 `-a` 后应显示已退出的 `hello` 服务，按不匹配的项目标签筛选后应为空。未支持的筛选条件明确返回错误。

客户端按名称和完整 ID 查询 `hello` 服务，核对清单引用、配置摘要、退出状态 42 和运行标志。查询未知名称和复用同一目录的新服务均须失败。

`docker logs demo` 的标准输出应为 `LXNT\n`，标准错误应为 `ok\n`。[多路复用响应](https://github.com/moby/moby/blob/v27.5.1/client/container_logs.go)先发送保存的标准输出，再发送标准错误。只读 `--state` 接口拒绝 `--follow`。暂不支持还原两路时序、时间戳和正数行数筛选。客户端验证 `--tail 1` 会被拒绝。

### 跟随日志

使用 `docker logs --tail 0 --follow lxnt-demo-queue-1` 从新输出开始读取。LXNT 在发送响应头前记录两路日志的读取位置。未指定 `--follow` 或容器已退出时，`--tail 0` 返回空响应。

[Compose 测试](../internal/runner/docker_test.go)通过私有管道运行 `docker logs --follow lxnt-demo-queue-1`，读取已保存的 Redis 就绪消息。测试发出 `SAVE`，收到错误日志后再发送 `SHUTDOWN NOSAVE`。镜像会话未挂载卷，文件同步失败，Redis 返回 `-ERR`。客户端应收到关机消息，读到 EOF 并以 0 退出，标准错误为空。标准输出须与重新读取的快照逐字节一致。

[HTTP 测试](../internal/dockerapi/logs_test.go)检查空闲后两路二进制帧和断连后的处理函数退出。[服务测试](../internal/service/execution_test.go)覆盖独立读者、输出阻塞、取消和退出时写入的最后一段数据。每个读者分别记录所选流的读取位置，两路日志共用原有的 16 MiB 配额。

### 会话事件

使用 `api --pipe` 时，在创建网络前运行 `docker --context lxnt events --filter type=network`。应收到网络 ID 相同的 `create` 和 `destroy`。[事件流测试](../internal/dockerapi/events_test.go)覆盖空闲后的实时推送、客户端断连、回放和读取阻塞。支持 `type` 和 `event` 过滤器以及最多九位小数的 Unix 时间戳。指定时间范围时从本次会话最近 256 条事件中回放。读者落后超过此范围时连接断开。只读 `--state` 接口没有事件流。

Compose 清理后，[Docker CLI 测试](../internal/runner/docker_test.go)通过私有管道回放本次会话。每个服务的 `create`、`start`、`die` 和 `destroy` 都应保留相同的 ID 和 Compose 标签。宿主取消 `cache` 时退出码为 137，向 `queue` 发送 Redis 命令 `SHUTDOWN NOSAVE` 时退出码为 0。网络应各有一次 `create` 和 `destroy`。独立 API 测试检查执行失败（125）和立即移除。

`label` 过滤器匹配事件属性。[Compose 2.40.1](https://github.com/docker/compose/blob/v2.40.1/pkg/compose/events.go)按项目标签请求事件，在客户端筛选服务。使用 `compose events --json` 限时回放 `queue` 时，项目 `lxnt-demo` 返回四条记录，其他项目返回空结果。这两种情况下，客户端均在流结束时向标准错误输出 `EOF` 并以 1 退出。测试分别检查标准输出、标准错误和退出码。需要限时回放并正常退出时使用 `docker events`。

### 等待容器退出

Docker CLI 测试在停止任一服务前启动 `docker wait lxnt-demo-cache-1 lxnt-demo-queue-1`。标准输出应按参数顺序分两行返回 137 和 0，标准错误为空。[API 测试](../internal/dockerapi/wait_test.go)覆盖 `not-running`、`next-exit` 和 `removed`、客户端取消、名称复用和执行错误。已创建但未启动的容器满足非运行条件。等待它下一次退出时，退出或移除均会结束等待。会话不支持重启，容器退出后新发起的 `next-exit` 需等到容器被移除。

## Python 客户端

本机 Redis 会话中，`queue.logs(stream=True)` 读到就绪消息后关闭订阅，Redis 仍响应 PING。用 `stderr=False` 重新订阅，同时以 `tail=0` 开启另一路订阅。前者回放启动日志，随后两者收到相同的 SAVE 错误和关机输出。同时订阅的标准错误流结束时为空。完整输出与 `queue.logs()` 逐字节相同。执行 `compose logs --follow --no-color --no-log-prefix queue` 时，Compose 2.40.1 在相同内容后追加回车、清行转义序列和 `queue-1 exited with code 0`，退出码为 0，标准错误为空。

本机 Windows 使用 Python 3.12 和 Docker SDK for Python 7.1.0，通过 `api --pipe --state` 访问已退出的双层 OCI 示例。`docker.DockerClient` 将管道地址作为 `base_url` 并指定 `version="auto"`，协商 API 1.47。探测、版本、容器查询、运行中和全部容器列表、退出码 28 和日志字节 `OK` 均通过验证。[Go 回归测试](../internal/dockerapi/api_test.go)覆盖 SDK 显式发送的默认查询参数。常规验证无需 Python 客户端。

使用 `api --pipe --image` 创建 Redis 项目后，对 queue 的容器 ID 调用 `client.api.wait`。启动前，`not-running` 返回 0。并发等待的 `next-exit` 和 `removed` 分别在 Redis 退出和 Compose 清理后返回 0。回放 `client.events` 时设置 `since=0`、有限的 `until`、`decode=True`，用[数组过滤器](https://github.com/docker/docker-py/blob/7.1.0/docker/utils/utils.py)指定容器类型、四个动作和 `com.docker.compose.service=queue`，得到该 ID 的四条事件。排查空事件流时需检查 HTTP 状态。过滤器被拒绝时，该客户端返回空迭代器。

Compose 创建容器后，`client.containers.list(all=True, filters={"label": "com.docker.compose.project=lxnt-demo"})` 查到两个容器。再加上 queue 服务标签后，结果中只有它的 ID。`client.networks.list` 用相同项目过滤器查到一个网络。换用其他项目时，两份列表均为空。`client.images.list(filters={"dangling": False})` 返回固定镜像的配置 ID，改为 `True` 后结果为空。

## IDE 客户端库

Windows 上的[微软共享容器客户端](https://github.com/microsoft/vscode-containers/tree/72b669ea2ae9e49afaae681098da183dc472dd5a/packages/vscode-container-client) 1.1.0 能解析版本、引擎信息、容器列表和无挂载服务的详情。该库将前台服务列表中的裸清单摘要解析成镜像标签。

在 VS Code 1.151.0 的独立配置中，[Container Tools](https://marketplace.visualstudio.com/items?itemName=ms-azuretools.vscode-containers) 2.5.3 通过 Docker CLI 27.5.1 和临时上下文连接 `api --pipe --state`。运行双层示例时指定 `--state`，用 `--bind` 挂载参考文件 `sample.bin`，用 `--volume` 指定新卷。刷新容器列表，执行 Inspect 并选择已退出的服务。只读 JSON 中的容器 ID、镜像 ID、退出码 28、只读文件 `/sample.bin` 和位于 `/` 的可写卷均符合预期。每个绑定文件单独列出目标，隐藏宿主源路径。缺少完整挂载信息的旧记录省略 `Mounts`。附加和调试仍待验证。

用 `--pipe --image` 加载固定 Redis 镜像，刷新镜像列表，对按摘要引用的镜像执行 Inspect。编辑器打开的 JSON 包含预期配置 ID 和清单引用。CLI 测试检查 `dangling=false`、Compose 创建前后的容器数和镜像层解压后的 9,082,880 字节。仅选择服务状态时，镜像列表为空。OCI 缺少创建时间时，Docker CLI 显示零值日期，保留时间间隔为空。

验证[自动刷新](https://github.com/microsoft/vscode-containers/blob/72b669ea2ae9e49afaae681098da183dc472dd5a/extensions/vscode-containers/src/tree/RefreshManager.ts)时，打开容器视图，关闭分组并显示容器名、State 和 Status。扩展启动了时间窗口为五分钟的 `docker events`。空闲 14 秒后，在另一终端依次执行 Compose create、后台 up、stop cache 和 down。无需手动刷新，两个 Redis 条目先后显示已创建、运行中。cache 退出码为 137，queue 仍在运行。down 后两个条目消失。本机在六秒内观察到这四次变化，早于一分钟的定时轮询。

## BuildKit

[工作流](../.github/workflows/linux-reference.yml)在新建的[外部 Linux 工作节点](architecture.zh-CN.md#外部镜像构建)上构建两次 [scratch Dockerfile](../test/buildkit/Dockerfile)。作业核对仓库内 hello ELF 的摘要，将时间戳固定为 Unix 纪元起点，检查第二次 COPY 命中缓存并比较清单摘要。Windows 核对两个镜像的固定清单摘要、用户、命令和 ELF 字节。两次 CLI 运行的标准输出、标准错误和退出码 42 均须与 Linux 一致。

使用 `gh run download <run-id> -n buildkit -D .tmp/linux/buildkit` 将可信运行的 `buildkit` 产物下载到新目录。将该目录传给 `-BuildKitLayouts`。常规离线检查沿用仓库内的基准 ZIP。

## 便携 CLI

`-Portable` 测试关闭 CGO 并移除本机构建路径的可执行文件，再与项目许可证和依赖声明一起打包。[便携测试](../test/portable.ps1)解压到路径含空格的新目录，清空各子进程的 PATH。直接运行双层镜像和加 `--state` 运行时，均须输出 `OK`、标准错误为空、退出码为 28。后续独立进程核对清单摘要、状态和退出码，读回相同日志并移除服务。测试确认状态目录已消失，再移除三个安装文件，要求安装目录为空才能删除。

使用 `-Full -Portable` 时，安装后的程序还会在移除服务前启动 `api --pipe --state`。[固定版本的 Docker CLI](../test/docker-client.ps1) 使用隔离配置和空 PATH，直接连接输出的管道。容器 ID、镜像 ID、退出码 28 和日志字节须与本地 CLI 一致。测试结束 API 进程，再移除服务并卸载。ZIP 中不含 Docker，单独使用 `-Portable` 无需下载 Docker。

CI 在另一台 Windows Server 2025 托管运行器上重复管道测试，无需检出代码或配置 Go。该运行器单独下载并校验 Docker CLI 27.5.1。测试产物保留一天。运行器预装了工具，全新消费版 Windows 环境、签名和升级行为仍待验证。

### 单文件运行

在 Windows 10.0.26100 x64 上使用 Go 1.27.5 和 `-Portable` 从干净提交 `807002e` 构建，ZIP 为 6,970,075 字节，内含 12,235,264 字节的可执行文件、`LICENSE` 和 `THIRD-PARTY.txt`。分发时保留两份声明。Go 解释器内置于可执行文件中，可信 OCI 布局由用户另外提供。

本机验证时，将 `lxnt.exe` 单独解压到空目录，以该目录为工作目录并清空子进程 PATH。运行双层示例，将 `--state` 指向目录外，再为该服务启动 `api --pipe --state`，使用 Docker CLI 27.5.1 读取日志。来宾输出和日志均为 `OK`，来宾退出码为 28。结束 API 后，`rm` 成功移除服务。安装目录中仍只有一个文件。

`go version -m` 显示 `CGO_ENABLED=0` 和 `-trimpath=true`。LLVM 的 `llvm-objdump -p` 列出的静态 DLL 导入仅有 `kernel32.dll`。读取日志后，API 进程还加载了其他 DLL。此时进程模块列表中的 12 个 DLL 均来自 Windows System32。该结果对应这台宿主上的本次请求。

## 差分测试

1. 构建一次 x86-64 测试程序，记录源码版本、构建命令、工具链和 Linux 宿主版本。
2. 在 Linux 上运行，按原始字节分别捕获标准输出和标准错误，记录退出状态或终止信号。
3. 将同一份产物传到 Windows，记录 Windows 版本和执行后端。复现与该测试有关的参数、环境、输入和工作目录。
4. 比较结果。记录差异字节的位置，能定位时保留首个结果不同的系统调用。运行器诊断与两个输出流分开。超时视为失败。

对不确定值编写明确断言。例如，在一次执行中，两次读取同一进程的 PID 应得到相同结果。禁止通过整体规范化输出掩盖差异。

## 测试层次

- 单元测试覆盖寄存器解码、地址边界、错误转换和描述符归属。
- 差分测试覆盖真实 Linux 行为，兼顾成功和失败场景。
- 应用测试固定镜像摘要，验证用户能观察到的操作，例如 Redis 写入后读回。
- 基准测试记录 CPU、宿主版本、后端和样本数。分开测量冷启动和热启动。说明对照组，报告延迟分布、峰值内存和吞吐量。

参考 [Linux Test Project](https://github.com/linux-test-project/ltp) 和 [gVisor 系统调用测试](https://github.com/google/gvisor/tree/master/test/syscalls/linux)筛选用例。记录前置条件和跳过的项目。未经 Windows 实测的用例在该平台上仍属未验证。
