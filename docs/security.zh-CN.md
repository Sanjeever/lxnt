# 安全边界

[English](security.md) · [首页](../README.zh-CN.md)

**Phase 0 面向本地构建的可信测试程序。** 假设运行时出错时，程序可能影响当前用户的文件和进程。测试环境应避开凭据和敏感数据。LXNT 当前不提供沙箱。

## 首个原型

- 限制输入大小、来宾内存和执行时间。映射前检查段范围和算术运算。[Go ELF 包](https://pkg.go.dev/debug/elf)说明了处理恶意输入时的局限。
- 显式提供输出流。初始来宾接口不开放宿主路径、继承句柄、凭据和网络访问。
- 执行后端必须接管系统调用事件。遇到无法处理的执行故障时中止，报告时与普通来宾退出分开。

## 回环连接

显式传入 `exec --listen <端口>` 后，CLI 在 `127.0.0.1` 接受一个 IPv4 连接。端口 0 由宿主选择空闲端口。CLI 在标准输出打印地址，最多等待 30 秒，接受连接后关闭监听，连接读写期限为 30 秒。来宾通过标准输入输出使用该连接，无法主动创建宿主套接字。任意本机客户端均可抢先发送请求，请在受控主机上使用可信客户端和公开数据。

## 接受不可信输入前

分别审查解析器、镜像解包、路径解析、来宾代码执行和每项宿主操作。验证畸形输入能安全失败，来宾无法访问未经授权的宿主资源。审查范围还应包含资源耗尽和清理行为。

评估用 [AppContainer](https://learn.microsoft.com/en-us/windows/security/book/application-security-application-isolation) 限制访问，用 [Job Objects](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects) 统计、限制和清理进程。通过负向测试和独立审查确认实际策略后，再声明隔离能力。
