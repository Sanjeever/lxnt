# LXNT

[English](README.md)

LXNT（Linux on Windows NT）旨在让 Windows 成为 Linux 容器的一等运行平台。长期产品目标是为开发者提供 Windows 原生的 Docker Desktop 替代方案，无需 WSL、虚拟机或 Linux 内核即可运行现有 Linux 工作负载。

**Windows x64 验证结果** · [Docker CLI 27.5.1](https://github.com/Sanjeever/lxnt/actions/runs/50363693009) 已通过 LXNT 拉取并运行固定摘要的 Alpine、Redis 和 nginx 官方镜像。Compose 2.40.1 启动了两个服务，Alpine 在私有网络中按服务名访问了它们。验证范围和限制见[开发进度](PROGRESS.zh-CN.md)。

在 Docker 的 [PostgreSQL 与 Adminer Compose 项目](docs/roadmap.zh-CN.md#现有项目)中，[Windows 验收](https://github.com/Sanjeever/lxnt/actions/runs/52256593708/job/161600329617)通过 Adminer 提交一行数据，执行 `docker compose restart db` 后在新会话中读回。测试显式指定资源额度，验证了同一容器正常关闭后重启。

[Linux 和 Windows CI](https://github.com/Sanjeever/lxnt/actions/runs/50274338294) 已验证 Docker CLI 27.5.1 和 Compose 2.40.1 用项目自制镜像运行[两个 Redis 服务](#运行双服务-compose-示例)、[外部 BuildKit 冷热构建产物](docs/testing.zh-CN.md#buildkit)和[便携 CLI](docs/testing.zh-CN.md#便携-cli)。请使用可信程序。LXNT 尚无[沙箱](docs/security.zh-CN.md)。

## 运行基准程序

在 Windows x64 上安装 Git 和 Go 1.23.12 或更高版本，即可用 PowerShell 执行[本地验证](docs/testing.zh-CN.md)。仓库已包含 Linux 测试程序。用 `-Quick` 运行单元测试，用 `-Full` 加测 BusyBox、Alpine、Docker CLI 和 Compose。加 `-Portable` 生成 `.tmp/lxnt-windows-amd64.zip`。解压到新目录后直接运行 `lxnt.exe`，用完移除该目录。

```powershell
.\verify.ps1
Expand-Archive test/reference/elf.zip .tmp/example -Force
.\.tmp\lxnt.exe exec .tmp/example/hello
$LASTEXITCODE
```

实验选项 `--interpreter <路径>` 可为带 PT_INTERP 的位置无关可执行文件显式提供解释器。已验证的范围见[开发进度](PROGRESS.zh-CN.md)。

在 ELF 路径前添加 `--file <路径>`，按文件名把指定普通文件的只读副本放入来宾根目录。默认目录为空。该选项可重复使用，导入快照最多 256 项，合计最多 16 MiB。来宾可在内存中另建总计 16 MiB 的文件。根目录最多容纳 4096 个不同文件名，含导入文件。父子进程共享这些文件，运行结束后丢弃。

ELF 路径后的参数按顺序传给来宾。预期标准输出为 `LXNT`，标准错误为 `ok`，退出状态为 42。宿主出错时返回 125，诊断默认写入标准错误。将 `LXNT_DIAGNOSTICS` 设为新文件路径可单独保存诊断，也能区分来宾主动返回 125 的情况。

[Phase 0 实施计划](docs/phase-0.zh-CN.md)定义了测试程序和验收标准。

使用 `--executable <路径>` 按文件名导入可信程序，供来宾调用 `execve`。该选项与 `--file` 共用快照配额。来宾路径不会触发宿主文件查找。

进程树共享指令预算，`exec` 默认 100 万条，`run` 默认 200 万条。两个命令均可通过 `--instructions <条数>` 为可信负载指定 1 至 100,000,000 条指令。

## 处理一次回环连接

执行 `.\verify.ps1 -Full` 后，以 inetd 模式运行固定版本的 BusyBox HTTP 服务。CLI 会输出回环地址，30 秒内访问 `http://<地址>/README.md`。单个连接通过来宾标准输入输出收发数据。其他本机进程也能抢先连接，请使用公开数据。

```powershell
.\.tmp\lxnt.exe exec --listen 0 --file README.md .tmp/guests/busybox httpd -i -h .
```

## 映射来宾监听端口

使用 `exec --publish 0:16379` 将来宾端口 16379 映射到宿主 127.0.0.1 的空闲端口。来宾开始监听时，CLI 在诊断流输出地址。其他本机客户端也能连接，请使用受控宿主和临时数据。[Redis 用例](docs/testing.zh-CN.md#alpine-用户空间)验证写入、读取、关闭和端口复用。

## 运行本地 OCI 示例

`run` 默认使用来宾 1000:1000。对可信镜像可用 `--image-user` 按镜像指定的身份运行。空用户、`0` 或 `0:0` 对应来宾 0:0，`1000` 和 `1000:1000` 对应 1000:1000。镜像指定单独的用户名时，LXNT 从合并后镜像内的 `/etc/passwd` 和 `/etc/group` 解析 UID、主组 GID 和附加组。两者均须为普通文件，每个文件最多 1 MiB。该选项用于来宾权限检查，宿主权限和快照只读限制保持不变。

按上文解压参考文件后，运行这份可信的双层 Linux amd64 镜像。每次运行输出 `OK`，退出 28。详见[镜像限制](docs/architecture.zh-CN.md#本地-oci-镜像)。

```powershell
.\.tmp\lxnt.exe run --digest sha256:d68a82180f2cba5d3c92c67a16555defb24a863cca4e54450855f44f6c5676b1 .tmp/example/image
$LASTEXITCODE
```

完整验证会在本地生成固定摘要的 Redis 7.2.11 OCI 镜像。以下命令映射一个回环端口并禁用持久化。使用本机 Redis 客户端连接诊断流输出的地址，结束时执行 `SHUTDOWN NOSAVE`。

```powershell
.\.tmp\lxnt.exe run --instructions 20000000 --publish 0:16379 --digest sha256:3803408132f8826fc04620c149ce6c42fb228f6a35f50d4c203278adba84ce89 .tmp/guests/redis-oci
```

使用 `run --bind <路径>` 挂载可信普通文件或由普通文件组成的单层目录。默认按文件名只读挂载到来宾根目录，拒绝同名覆盖，挂载与镜像共享 16 MiB 和 256 个文件名的上限。

加上 `--bind-target /来宾绝对路径` 可用一个不超过 16 MiB 的只读宿主文件覆盖镜像中已有的不可执行普通文件。镜像配额独立计算。两种方式都可读取宿主原地修改后的内容，均拒绝链接、执行和内存映射挂载文件。

添加 `--volume .tmp/data` 可跨次运行保留镜像声明的卷目录中的文件和子目录，未声明时保留来宾根目录的直属文件。首次使用时指定新目录，后续运行复用该路径。每个卷由单个进程独占，最多容纳 256 个条目，文件数据上限为 16 MiB。来宾自行退出时保存更改，包括退出码非零的情况。来宾成功调用 `fsync` 或 `fdatasync` 时保存整个卷。宿主取消或执行故障会丢弃上次保存后的更改。移除服务后仍保留[卷](docs/architecture.zh-CN.md#本地-oci-镜像)。

要保留 Redis 快照，在上例的 `run` 后加 `--volume .tmp/redis-data`，依次发送 `SET lxnt-key saved`、`SAVE` 和 `SHUTDOWN NOSAVE`。用同一命令和卷重新启动，连接新输出的地址，发送 `GET lxnt-key`。[重启测试](docs/testing.zh-CN.md#alpine-用户空间)验证读取的是最后一次显式保存的值。自动快照和 AOF 均已禁用。

## 管理前台服务

在 Redis 示例的 `run` 后加上 `--state .tmp/redis`。请在可信的私有目录下指定一个新目录。保持该终端打开，在仓库根目录另开终端执行以下命令。

```powershell
.\.tmp\lxnt.exe inspect .tmp/redis
.\.tmp\lxnt.exe logs .tmp/redis
.\.tmp\lxnt.exe stop .tmp/redis
.\.tmp\lxnt.exe inspect .tmp/redis
.\.tmp\lxnt.exe rm .tmp/redis
```

前台进程管理来宾和端口。来宾标准输入为空，标准输出和标准错误分别保存在磁盘上，直到移除状态目录。`stop` 取消执行并等待清理，前台 CLI 返回 137，状态为 `stopped`。要让 Redis 自行关闭，可改用 `SHUTDOWN NOSAVE`。来宾正常退出时记录 `exited` 和退出码。退出后没有常驻守护进程。

对于已注册信号处理器的服务，`lxnt signal HUP <状态目录>` 或 `lxnt signal QUIT <状态目录>` 会将信号请求排入来宾 PID 1 的队列。通过服务日志和退出码核对处理结果。

两路日志默认共享 16 MiB 配额。使用 `--state` 时可通过 `--log-limit <字节数>` 设置正整数上限。写入下一块数据会超限时停止执行，返回 125。此前的内容可通过 `logs` 读取。`inspect` 显示指令和日志预算以及执行错误。

## 验证 Docker 上下文

从空镜像存储开始时，用可信的 linux/amd64 清单运行 `lxnt api --pipe --allow-pull docker.io/library/<名称>@sha256:<摘要> ...`。将 Docker CLI 指向输出的管道地址，用同一组引用执行 `docker pull` 和 `docker run`。会话在内存中保留已校验镜像，退出时释放。[官方镜像检查](docs/testing.zh-CN.md#docker-cli)覆盖 Redis 恢复、nginx 重载、只读页面和 Compose 清理。

在 Windows 上运行 `.\.tmp\lxnt.exe api --pipe`，创建限当前账户访问的随机命名管道。将输出的 `npipe:////./pipe/lxnt-...` 地址用作上下文的宿主地址。可加 `--state .tmp/redis` 选中服务。前台进程退出后移除该上下文。

运行 `lxnt api --pipe --image <名称>@sha256:<摘要> <镜像目录>` 后，用 `docker --context lxnt image ls --digests` 列出镜像，用同一引用或配置摘要执行 `docker --context lxnt image inspect`。接口在输出地址前校验并加载本地镜像。名称是会话别名，加载过程无需访问镜像仓库。

在前台运行 `.\.tmp\lxnt.exe api --listen 0`。另开终端，将输出的 `tcp://127.0.0.1:<端口>` 地址填入 `docker context create lxnt --docker host=<地址>`，再执行 `docker --context lxnt version`。在第一个终端按 Ctrl+C 关闭接口，执行 `docker context rm lxnt` 移除测试上下文。

使用 `api --listen 0 --state .tmp/redis` 后，可通过 `docker --context lxnt ps -a` 查看列表，通过 `docker --context lxnt container inspect redis` 查询服务，通过 `docker --context lxnt logs redis` 读取日志。服务名称取状态目录名，复用目录后接口仍绑定原容器 ID。[已验证范围](docs/testing.zh-CN.md#docker-cli)包括 Docker CLI 27.5.1 的探测、版本查询、容器列表、标签筛选、部分 inspect 字段和日志快照。其他 API 请求会失败。回环接口没有身份验证，请在受控宿主上使用非敏感数据。

## 运行双服务 Compose 示例

执行 `.\verify.ps1 -Full` 后，在仓库根目录启动会话。

```powershell
$ref = 'lxnt/redis@sha256:3803408132f8826fc04620c149ce6c42fb228f6a35f50d4c203278adba84ce89'
.\.tmp\lxnt.exe api --pipe --image $ref .tmp/guests/redis-oci
```

在另一个提供 Docker CLI 27.5.1 和 Compose 2.40.1 的终端执行以下命令，将 `<endpoint>` 替换为输出的管道地址。

```powershell
docker context create lxnt --docker 'host=<endpoint>'
docker --context lxnt compose -f test/compose.yaml up --no-build --pull never --detach
docker --context lxnt compose -f test/compose.yaml logs
docker --context lxnt compose -f test/compose.yaml port cache 16379
docker --context lxnt compose -f test/compose.yaml port queue 16379
docker --context lxnt compose -f test/compose.yaml down
docker context rm lxnt
```

看到两个服务的就绪日志后再查询端口。每个服务分配独立的回环端口。其他本机进程可访问这两个没有身份验证的 Redis 实例。这个预载示例在宿主侧发现服务。[官方镜像 Compose 项目](test/official-compose.yaml)使用私有连接和每个来宾 `/etc/hosts` 中的服务名快照。按 Ctrl+C 停止 API。详见[会话限制](docs/security.zh-CN.md#本地-docker-api)。

## Coding Agent 任务提示词

**已获授权的维护者日常开发**

在 Windows x64 或 macOS 上用 Codex 打开仓库根目录，在一个会话中启动以下目标。主 Agent 自主[协调并行开发](docs/development.zh-CN.md#并行开发)、选择[本地检查](docs/testing.zh-CN.md)并跟进 Windows 和 Linux 作业。首次在 macOS 上使用时，配置好 Git 推送权限和 `gh` 的 Actions 访问权限。

```text
/goal 按 AGENTS.md 自主核实并持续推进 LXNT 路线图首个未通过的验收项。按需将独立工作委派给子 Agent，用 Git worktree 隔离并行修改，集成后验证。提交已验证的改动，推送 main 并跟进 CI。
```

**独立审查（只读）**

```text
阅读 AGENTS.md、愿景和路线图。根据近期差异、测试输入、断言和运行日志，
独立判断首个未通过的验收项，再核对 PROGRESS.md。指出方向偏移、
验收弱化和缺乏依据的结论。引用证据，区分假设，说明下一步具体行动及原因。
不修改文件、不提交、不推送。
```

**贡献一项改动**

```text
按 AGENTS.md 选择路线图首个未通过的验收项所必需的一项改动。
在贡献分支上补充针对性测试，实现改动并验证。整理适合拉取请求的变更摘要、
验证证据和剩余缺口。由我决定何时推送和提交拉取请求。
```

<details>
<summary>审查修复或排查阻碍验收的性能问题</summary>

**审查并修复**

```text
对照当前里程碑的验收条件和 Linux ABI，独立审查现有实现。
重点寻找错误处理、内存边界和资源生命周期方面的反例。
复现并修复已确认的缺陷，补充回归测试，报告证据和未测试的路径。
```

**性能优化**

```text
先验证性能是否阻碍当前路线图验收。若确实阻碍验收，按 docs/performance.md
测量基准并验证一项优化。在相同条件下比较结果，重新检查正确性。
保留有实测收益的改动，报告结果和代价。
```

</details>

## 项目导航

| 问题 | 文档 |
| --- | --- |
| LXNT 希望支持哪些工作负载？ | [项目愿景](docs/vision.zh-CN.md) |
| Linux 请求如何交给 Windows 处理？ | [系统架构](docs/architecture.zh-CN.md) |
| 如何执行来宾指令？ | [执行后端](docs/execution-backends.zh-CN.md) |
| 系统调用要保留哪些行为？ | [Linux ABI](docs/linux-abi.zh-CN.md) |
| 如何验证兼容性？ | [测试策略](docs/testing.zh-CN.md) · [兼容性证据](docs/compatibility.zh-CN.md) |
| 性能如何测量？ | [性能目标](docs/performance.zh-CN.md) |
| 当前可以信任哪些输入？ | [安全边界](docs/security.zh-CN.md) |
| 接下来要运行哪些工作负载？ | [路线图](docs/roadmap.zh-CN.md) |

参与开发前请阅读 [AGENTS.md 中文版](AGENTS.zh-CN.md)。

## 致谢

感谢以下项目的开发者探索运行 Linux 程序的不同路径，并公开分享他们的成果。

- [Foreign Linux](https://github.com/wishstudio/flinux) 展示了如何通过动态二进制翻译和系统调用模拟，在 Windows 用户态运行 Linux 二进制程序。
- [gVisor](https://github.com/google/gvisor) 启发我们将用 Go 实现的 Linux 语义与执行来宾代码的平台分开设计。
- [WSL 1 团队](https://learn.microsoft.com/en-us/previous-versions/windows/desktop/cmdline/wsl-architectural-overview) 公开介绍了 Windows NT 如何处理 Linux 系统调用，以及实现 `fork` 时遇到的难题。
- [Go x86asm](https://pkg.go.dev/golang.org/x/arch/x86/x86asm) 为首版解释器提供指令解码。

## 许可证

[MIT](LICENSE)
