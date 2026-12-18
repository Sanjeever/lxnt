# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**Alpine 和 Redis 已在 Windows x64 通过验收。[里程碑 3 · 官方 nginx](docs/roadmap.zh-CN.md#官方镜像) 已能提供欢迎页。** 重载、优雅停止、移除、端口复用和只读挂载页面仍待验证。

## 从这里接续

1. [复现 nginx](docs/testing.zh-CN.md#在-windows-上验证官方-nginx)。对照主进程接收 HUP、工作进程替换及后续请求。信号处理器已能注册，运行器仍需将信号投递到来宾处理器。
2. 验证 QUIT 和退出码 0，将保存的日志与两个输出流比对，然后移除服务。在相同端口用只读挂载页面重复验证。

## 已验证

提交 `8f9afd1` 的[官方 nginx 1.28.0 Alpine 启动对照](https://github.com/Sanjeever/lxnt/actions/runs/50345703241)使用[固定的 linux/amd64 清单](test/reference/official-nginx.sh) `sha256:09ab424a8c788f8d0fe3a64429f6d19dfa526885c8609b748d0943a75dcb9f8c`。[Linux Docker](https://github.com/Sanjeever/lxnt/actions/runs/50345703241/job/155309592492) 和 [Windows LXNT](https://github.com/Sanjeever/lxnt/actions/runs/50345703241/job/155309816842) 保留原入口、命令和自动工作进程配置。两端在 127.0.0.1:18080 上各返回两次 HTTP 200，615 字节欢迎页逐字节相同，访问日志各两条。[上一次响应](https://github.com/Sanjeever/lxnt/actions/runs/50345382541)有响应头但没有正文，原因是 sendfile 拒绝向套接字发送文件。

Linux 启动四个工作进程，收到 QUIT 后退出 0。Windows 使用 Go 解释器、`--image-user` 和 1 亿条指令预算。启动一个工作进程，日志记录了尚未支持的 initgroups、PR_SET_DUMPABLE 和 eventfd 调用。清理时取消解释器，退出码 137。Windows 使用可信输入和 LXNT CLI。

提交 `9248561` 的[官方 Redis 7.2.11 Alpine 对照](https://github.com/Sanjeever/lxnt/actions/runs/50332521617)使用 `linux/amd64` 清单 `sha256:1cd18c9774579b583415e2a1ce464f183e5ed15203c5d8195dcfc6b9dc710cd1` 和原始启动命令 `docker-entrypoint.sh redis-server`。[Linux Docker](https://github.com/Sanjeever/lxnt/actions/runs/50332521617/job/155263671472) 和 [Windows LXNT](https://github.com/Sanjeever/lxnt/actions/runs/50332521617/job/155263837738) 的 SET、GET、SAVE 和 SHUTDOWN NOSAVE 结果一致。两端各执行两次，均核对日志、退出码 0 和移除结果。替代容器复用 `127.0.0.1:16379` 和 `/data` 卷，加载一个键，读回覆盖前已保存的 `LXNT`。

按[测试说明](docs/testing.zh-CN.md#在-windows-上验证官方-redis)使用[固定脚本](test/reference/official-redis.sh)复现。Windows 使用 Go 解释器和归来宾用户所有的私有卷，每个容器预算 1 亿条指令。两次运行的标准错误均为空。Redis 日志记录了 IPv6 不可用、客户端上限降为 992 和缓存回收未实现。[此前 SAVE 失败](https://github.com/Sanjeever/lxnt/actions/runs/50332181391)源于挂载卷沿用底层镜像目录权限。Windows 验收使用 LXNT CLI，Docker 客户端工作流待验证。

提交 `e1d3637` 的[官方 Alpine 3.22.8 对照](https://github.com/Sanjeever/lxnt/actions/runs/50326282292)使用[固定脚本](test/reference/official-alpine.sh)和 `linux/amd64` 清单 `sha256:9db2934886712d877c932e07249c75a59e6ca27adfbccc05261987a17bef2d63`。[Linux](https://github.com/Sanjeever/lxnt/actions/runs/50326282292/job/155241915522) 和 [Windows](https://github.com/Sanjeever/lxnt/actions/runs/50326282292/job/155242033048) 用相同标准输入启动原始 `/bin/sh`，输出系统信息、根目录列表和管道经 `/tmp/lxnt-check` 写入的 `LXNT`，退出 37。新容器确认文件不存在，退出 0。两次运行的标准输出和标准错误均逐字节一致，Windows 诊断为空。

[推送回归](https://github.com/Sanjeever/lxnt/actions/runs/50326528479)再次通过两项检查。使用 `official-alpine` 产物和 `bash test/reference/official-alpine.sh lxnt` [复现](docs/testing.zh-CN.md#在-windows-上验证官方-alpine)。`run` 默认预算现为 200 万条指令。给 CLI 加上 `--instructions 1000000` 可复现[此前第 6 个子进程耗尽预算](https://github.com/Sanjeever/lxnt/actions/runs/50325903544)的问题。

提交 `8a7a88d` 的 [Redis](https://github.com/Sanjeever/lxnt/actions/runs/50332920757) 和 [Alpine](https://github.com/Sanjeever/lxnt/actions/runs/50332920846) 推送回归及[完整 CI](https://github.com/Sanjeever/lxnt/actions/runs/50332920793) 均在 Ubuntu 24.04 和 [Windows Server 2025 x64](https://github.com/Sanjeever/lxnt/actions/runs/50332920793/job/155265283178) 通过，Windows 使用 LXNT 的 Go 解释器。macOS arm64 本地验证对比了 30 个参考用例并交叉编译 Windows 程序。以下检查使用可信输入。LXNT [尚无沙箱](docs/security.zh-CN.md)。

- [Alpine 3.22.8 minirootfs](test/reference/guests.json) 提供 musl 和 BusyBox。[显式指定解释器的管道用例](internal/runner/apps_test.go)把 `LXNT\n` 写入 `result.bin`，退出状态为 37。
- [双层测试镜像](docs/testing.zh-CN.md#本地-oci-镜像)多次运行均从全新状态启动，退出状态为 28。[Redis 恢复用例](internal/runner/redis_test.go)使用[四份 ELF 组装的镜像](internal/runner/image_test.go)，从卷中读回 `saved`。
- [Compose](docs/testing.zh-CN.md#docker-cli) 在宿主侧发现测试服务。来宾 DNS 和跨容器通信仍未验证。[BuildKit](docs/testing.zh-CN.md#buildkit)、[便携 CLI](docs/testing.zh-CN.md#便携-cli)、[客户端探测](docs/testing.zh-CN.md#python-客户端)和[性能测量](docs/performance.zh-CN.md)的适用范围见各自记录。
