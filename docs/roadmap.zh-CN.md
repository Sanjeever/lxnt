# 路线图

[English](roadmap.md) · [首页](../README.zh-CN.md)

## 官方镜像

以普通用户身份在 Windows x64 上运行现有 Linux 工作负载，无需 WSL、虚拟机或 Linux 内核。表中首个仍有验收缺口的里程碑就是当前目标。该行全部检查均有可复现的端到端证据且通过[必要验证](development.zh-CN.md#验证与提交)后，自动按顺序进入下一项。

| 里程碑 | Windows 验收条件 |
| --- | --- |
| 1. Alpine | 通过标准输入向镜像默认 shell 传入命令。读取 `/etc/os-release`，列出根目录，在 `/tmp` 下通过管道写入并读回文件，与 Linux 对比输出和退出状态。新建容器，确认文件不存在。 |
| 2. Redis | 用 `redis:alpine` 原始入口和命令启动服务。宿主客户端通过映射到回环地址的端口执行 `SET` 和 `GET`。检查日志、正常停止、移除和端口复用。将数据保存到卷，换用新容器读回已保存的值。 |
| 3. nginx | 保留 `nginx:alpine` 原始入口、命令和主进程与工作进程配置。多次请求均返回 HTTP 200 和预期页面，核对访问日志、配置重载、优雅停止、移除和端口复用。再挂载只读页面，核对响应内容。 |
| 4. Docker 工作流 | 将原版 Docker CLI 指向 LXNT。从空镜像库拉取三个镜像，通过 `docker run` 重复上述检查。用 `docker compose up` 启动服务，从 Alpine 通过服务名访问它们，再检查日志、`docker compose down` 和资源清理。 |

每个官方镜像固定版本和 `linux/amd64` 清单摘要。Linux 和 Windows 使用相同镜像、原始启动配置和输入作对照。前三个里程碑允许使用保留原始清单、配置和镜像层的本地 OCI 布局。仓库拉取和 Docker CLI 单独记录验收结果。

提取二进制、使用定制或重打包镜像、覆盖入口、让 nginx 单进程运行以及局部测试均可用于诊断，不能据此通过验收。禁止为通过验收改用更简单的输入、省略失败用例或放宽比较。确需更新输入时，保留原失败的复现能力，重新验证受影响的检查。

检查项具备运行条件后纳入自动化测试。通过标准输入向两端的 Alpine 默认 shell 传入以下内容，比较标准输出、标准错误和退出状态（37）。再在两端各启动一个新容器，传入 `test ! -e /tmp/lxnt-check`，要求退出状态为 0。

```sh
set -e
cat /etc/os-release
ls /
printf 'LXNT\n' | cat > /tmp/lxnt-check
cat /tmp/lxnt-check
exit 37
```

保留已有工作负载的回归测试。分发与集成阻碍当前工作流时再继续推进。

## 现有项目

四项官方镜像验收通过后，在[相同产品约束](vision.zh-CN.md)下复现已有 Linux 项目。先取得 Linux 结果，再根据 Windows 上首个可复现的差异决定下一项修复。持续推进到完整用户操作通过，再按[选题规则](../AGENTS.zh-CN.md#持续开发中的任务选择)接续下一个项目。

首个对照项目采用 Docker 维护的 [PostgreSQL 与 Adminer Compose 项目](https://github.com/docker-library/docs/blob/62b61480e2ee79e7e000a41a00a1700ba98f5286/postgres/compose.yaml)。宿主访问 Web 应用，应用再通过 Compose 网络访问数据库。此前的 Alpine 探针从网络内部访问两个相互独立的服务。

用原版 Docker CLI 和 Compose 运行未经修改的上游文件。两端各用隔离的测试镜像库，按下列官方 `linux/amd64` 清单摘要拉取镜像，再按上游文件中的名称添加本地标签。核实实际使用的镜像。启动前配置测试引擎，将端口发布限制在回环地址。遵守[安全边界](security.zh-CN.md)，使用一次性测试数据。

| 服务 | 镜像版本 | 清单摘要 |
| --- | --- | --- |
| `db` | postgres 19.0 | `sha256:daf0de86e8e4383cbd4ed02785a77d0e86968feb0610c6e928720394a5d1f372` |
| `adminer` | adminer 6.3.2 | `sha256:ef2a70227480e583703dd78f3b2bdc47d2a74053599c3110e36e11c889028248` |

1. 从空数据目录执行 `docker compose up -d --pull never`，由原始入口初始化 PostgreSQL。保留环境变量、共享内存设置、重启策略和端口映射。
2. 从宿主访问 `127.0.0.1:8080` 上的 Adminer，登录地址为 `db` 的 PostgreSQL，通过 Adminer 提交一行可区分的记录并读回。看到登录页或直接执行 SQL 均不足以证明这条链路可用。
3. 执行 `docker compose restart db`，通过 Adminer 重新连接，在再次写入前读回已提交的记录。此步骤验证同一容器重启。另行报告替换容器和崩溃恢复的结果。
4. 核对两个服务的日志。执行 `docker compose down -v`，确认项目容器、网络及挂载的匿名卷已移除，宿主端口可复用。

## 原型阶段

阶段 0–7 已通过特定测试程序验证下列能力。阶段 8 暂停，保留[已验证成果](../PROGRESS.zh-CN.md#已验证)，优先推进官方镜像。

| 阶段 | 目标 | 验收依据 |
| --- | --- | --- |
| 0 | [首个 ELF](phase-0.zh-CN.md) | 在 Linux 和 Windows 运行同一个单线程测试程序。核对两个输出流、退出状态和错误场景，记录后端限制。 |
| 1 | 静态 BusyBox | 在受控根目录下运行 `echo`、`cat` 和 `ls` 等选定命令。与 Linux 对比输出字节、错误和文件元数据。 |
| 2 | Alpine 用户空间 | 加载 musl 和共享库。执行含子进程和重定向的 shell 管道，验证退出状态。 |
| 3 | OCI 镜像 | 解析固定摘要的 [OCI 镜像](https://github.com/opencontainers/image-spec)，校验镜像层，处理 whiteout 删除标记，运行镜像指定命令。验证各次运行的可写状态相互独立。 |
| 4 | 网络服务 | 响应本地 HTTP 请求，再启动 Redis，写入并读回一个键，关闭服务并确认端口释放。单独验证持久化。 |
| 5 | 容器工作流 | 启动、检查、停止和移除服务。验证日志、目录挂载、卷、端口映射、资源限制和清理，确认 CLI 空闲时无需守护进程。 |
| 6 | Docker 客户端 | 在原版 Docker CLI 中选择 LXNT 上下文。运行版本固定的双服务 Compose 项目，检查服务发现和日志，再销毁环境。记录客户端和 API 版本。 |
| 7 | 镜像构建 | 用输入固定的 Dockerfile 构建镜像，运行产物，再用热缓存重复构建。评估 BuildKit 并注明外部工作节点依赖。 |
| 8 | 分发与集成 | 在干净的 Windows 宿主上安装、运行受支持的项目并完整卸载。围绕同一引擎评估单文件分发、LXNT Desktop、IDE 和 SDK 客户端。 |

## 性能与隔离

当[执行开销](execution-backends.zh-CN.md)限制目标工作负载时进行测量。研究 DBT 时保留解释器作为对照。扩大信任范围前审查[隔离能力](security.zh-CN.md)。官方镜像通过兼容性验收也不能证明具备沙箱能力。
