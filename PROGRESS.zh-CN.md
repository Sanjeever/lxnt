# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**里程碑 1 已通过。[里程碑 2 · 在 Windows x64 上运行官方 Redis](docs/roadmap.zh-CN.md#官方镜像) 待首次对照。** 现有 Redis 测试使用项目自制镜像。仍需验证 `redis:alpine` 原始入口启动、回环端口请求、日志、正常停止、移除、端口复用和卷恢复。后续依次验收官方 nginx 和 Docker 工作流。

## 从这里接续

1. 固定官方 `redis:alpine` 版本及其 `linux/amd64` 清单摘要。参照 [Alpine 对照工作流](.github/workflows/official-alpine.yml)保留原始配置和镜像层。
2. 在 Linux 和 Windows 上发布回环端口，用原始启动配置运行镜像。记录首条诊断或客户端结果，再选择修复方向。

## 已验证

提交 `e1d3637` 的[官方 Alpine 3.22.8 对照](https://github.com/Sanjeever/lxnt/actions/runs/50326282292)使用[固定脚本](test/reference/official-alpine.sh)和 `linux/amd64` 清单 `sha256:9db2934886712d877c932e07249c75a59e6ca27adfbccc05261987a17bef2d63`。[Linux](https://github.com/Sanjeever/lxnt/actions/runs/50326282292/job/155241915522) 和 [Windows](https://github.com/Sanjeever/lxnt/actions/runs/50326282292/job/155242033048) 用相同标准输入启动原始 `/bin/sh`，输出系统信息、根目录列表和管道经 `/tmp/lxnt-check` 写入的 `LXNT`，退出 37。新容器确认文件不存在，退出 0。两次运行的标准输出和标准错误均逐字节一致，Windows 诊断为空。

[推送回归](https://github.com/Sanjeever/lxnt/actions/runs/50326528479)再次通过两项检查。使用 `official-alpine` 产物和 `bash test/reference/official-alpine.sh lxnt` [复现](docs/testing.zh-CN.md#在-windows-上验证官方-alpine)。`run` 默认预算现为 200 万条指令。给 CLI 加上 `--instructions 1000000` 可复现[此前第 6 个子进程耗尽预算](https://github.com/Sanjeever/lxnt/actions/runs/50325903544)的问题。

[提交 e1d3637 的完整 CI](https://github.com/Sanjeever/lxnt/actions/runs/50326282582) 在 Ubuntu 24.04 和 [Windows Server 2025 x64](https://github.com/Sanjeever/lxnt/actions/runs/50326282582/job/155242148910) 通过，Windows 使用 LXNT 的 Go 解释器。macOS arm64 本地验证对比了 30 个参考用例并交叉编译 Windows 程序。以下检查使用可信输入。LXNT [尚无沙箱](docs/security.zh-CN.md)。

- [Alpine 3.22.8 minirootfs](test/reference/guests.json) 提供 musl 和 BusyBox。[显式指定解释器的管道用例](internal/runner/apps_test.go)把 `LXNT\n` 写入 `result.bin`，退出状态为 37。
- [双层测试镜像](docs/testing.zh-CN.md#本地-oci-镜像)多次运行均从全新状态启动，退出状态为 28。[Redis 恢复用例](internal/runner/redis_test.go)使用[四份 ELF 组装的镜像](internal/runner/image_test.go)，从卷中读回 `saved`。
- [Compose](docs/testing.zh-CN.md#docker-cli) 在宿主侧发现测试服务。来宾 DNS 和跨容器通信仍未验证。[BuildKit](docs/testing.zh-CN.md#buildkit)、[便携 CLI](docs/testing.zh-CN.md#便携-cli)、[客户端探测](docs/testing.zh-CN.md#python-客户端)和[性能测量](docs/performance.zh-CN.md)的适用范围见各自记录。
