# 安全边界

[English](security.md) · [首页](../README.zh-CN.md)

**Phase 0 面向本地构建的可信测试程序。** 假设运行时出错时，程序可能影响当前用户的文件和进程。测试环境应避开凭据和敏感数据。LXNT 当前不提供沙箱。

## 首个原型

- 限制输入大小、来宾内存和执行时间。映射前检查段范围和算术运算。[Go ELF 包](https://pkg.go.dev/debug/elf)说明了处理恶意输入时的局限。
- 显式提供输出流。初始来宾接口不开放宿主路径、继承句柄、凭据和网络访问。
- 执行后端必须接管系统调用事件。遇到无法处理的执行故障时中止，报告时与普通来宾退出分开。

## 回环连接

显式传入 `exec --listen <端口>` 后，CLI 在 `127.0.0.1` 接受一个 IPv4 连接。端口 0 由宿主选择空闲端口。CLI 在标准输出打印地址，最多等待 30 秒，接受连接后关闭监听，连接读写期限为 30 秒。来宾通过标准输入输出使用该连接，无法主动创建宿主套接字。任意本机客户端均可抢先发送请求，请在受控主机上使用可信客户端和公开数据。

## 映射来宾套接字

来宾 TCP 流默认局限于同一次执行。使用 `--publish 宿主端口:来宾端口` 后，当来宾监听指定端口时，宿主在 127.0.0.1 建立一个映射。宿主端口 0 表示选择空闲端口。来宾无法指定外部地址或向宿主服务发起连接。`--listen` 与 `--publish` 互斥。进程退出或执行失败时关闭监听和连接。就绪通知使用有界队列，宿主阻塞读写期限为 30 秒。当前原型尚未模拟 TCP 拥塞控制和宿主非阻塞写入的背压。

## 本地 Docker API

用 `lxnt api --pipe --allow-pull docker.io/library/<名称>@sha256:<摘要> ...` 授权下载可信的 linux/amd64 清单。连接该管道的任意客户端都能请求这些镜像。LXNT 申请匿名拉取令牌，忽略客户端仓库凭据，HTTPS 重定向时移除授权头。每次拉取限时两分钟，同一时间允许一次拉取。镜像限额按授权引用分别计算。

`api --pipe` 每次创建新的 Windows 命名管道，通过[受保护的访问控制列表](https://learn.microsoft.com/en-us/windows/win32/ipc/named-pipe-security-and-access-rights)授权进程用户 SID。[go-winio](https://github.com/microsoft/go-winio/blob/v0.6.2/pipe.go) 拒绝远程客户端。同一账户下的其他进程也可以连接。[Windows 测试](../cmd/lxnt/pipe_windows_test.go)读取实际管道 ACL。尚未使用第二个账户实测跨账户访问。

使用 `--pipe --image` 时，客户端最多并发运行所选可信镜像的两个实例，沿用镜像原始命令。每个容器限两千万条指令，标准输出和标准错误共享 16 MiB 额度。状态和日志保留在内存中，移除容器或退出 API 进程时释放。停止操作取消解释器执行，不投递来宾信号。再次运行需重建容器。接口拒绝覆盖命令、挂载宿主路径和特权执行。

`api --listen` 在 IPv4 回环地址提供无身份验证的 HTTP 接口。指定 `--state` 后，任何本机客户端都可读取该服务的元数据、错误和两路输出。请使用私有状态目录和可丢弃的公开数据。请求名称用于匹配选中的服务，不参与宿主路径解析。使用完毕后请结束 API 进程。

## 接受不可信输入前

分别审查解析器、镜像解包、路径解析、来宾代码执行和每项宿主操作。验证畸形输入能安全失败，来宾无法访问未经授权的宿主资源。审查范围还应包含资源耗尽和清理行为。

评估用 [AppContainer](https://learn.microsoft.com/en-us/windows/security/book/application-security-application-isolation) 限制访问，用 [Job Objects](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects) 统计、限制和清理进程。通过负向测试和独立审查确认实际策略后，再声明隔离能力。
