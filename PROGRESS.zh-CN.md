# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**里程碑 1 · [在 Windows x64 上运行官方 Alpine](docs/roadmap.zh-CN.md#官方镜像)。** 首要缺口是固定官方镜像并取得可比的运行结果。仓库尚未固定 Alpine 的 `linux/amd64` 清单摘要，缺少对应的 Linux 基准和该镜像在 Windows 上的诊断。暂无官方镜像失败尝试记录或待跟进的相关 CI。

**待验证**。加载原镜像，通过标准输入驱动默认 shell，对照 Linux 核对系统信息、根目录列表、管道输出和退出状态 37，再确认文件在新容器中不存在。官方 Redis、nginx 和后续 Docker 工作流均未验证。

## 从这里接续

1. 在 Linux 参考运行器执行 `docker buildx imagetools inspect docker.io/library/alpine:3.22`。记录版本和 **linux/amd64 平台清单摘要**，与多平台索引摘要区分。现有 [Alpine 作业](test/reference/alpine.sh)从 minirootfs 提取文件，重跑无法取得这份基准。
2. 将该摘要赋给 `$digest`，执行两次 `docker run --rm -i docker.io/library/alpine@$digest`，分别传入[路线图的两段输入](docs/roadmap.zh-CN.md#官方镜像)。保存各次标准输出、标准错误和退出状态。准备保留原始清单、配置和镜像层的本地 OCI 布局，核对摘要。
3. 在 Windows 上用 `.\verify.ps1` 构建。将同一摘要赋给 `$digest`，逐项用相同的标准输入字节执行 `.\.tmp\lxnt.exe run --digest $digest .tmp/alpine-oci`。每次将 `LXNT_DIAGNOSTICS` 指向新路径，单独保存[运行时诊断](cmd/lxnt/main.go)。记录首个失败原文，据此确定排查哪一层。

**代码推断**。[清单解析](internal/oci/layout.go)先于[命令校验](internal/oci/process.go)，后者拒绝 `/bin/sh` 等路径。[镜像层组装](internal/oci/layer.go)要求普通文件直接位于根目录，并限制权限和属主。

**技术假设**。命令校验可能在组装前就阻止启动。实际首个失败仍待固定镜像后复现。

## 已验证

[提交 3a6a1cd 的 CI](https://github.com/Sanjeever/lxnt/actions/runs/50274338294) 在 Ubuntu 24.04 和 [Windows Server 2025 x64](https://github.com/Sanjeever/lxnt/actions/runs/50274338294/job/155064501337) 通过，Windows 使用 LXNT 的 Go 解释器。以下结果是可信输入的回归基准。LXNT [尚无沙箱](docs/security.zh-CN.md)。

- [Alpine 3.22.8 minirootfs](test/reference/guests.json) 提供 musl 和 BusyBox。[显式指定解释器的管道用例](internal/runner/apps_test.go)把 `LXNT\n` 写入 `result.bin`，退出状态为 37。
- [双层测试镜像](docs/testing.zh-CN.md#本地-oci-镜像)多次运行均从全新状态启动，退出状态为 28。[Redis 恢复用例](internal/runner/redis_test.go)使用[四份 ELF 组装的镜像](internal/runner/image_test.go)，从卷中读回 `saved`。
- [Compose](docs/testing.zh-CN.md#docker-cli) 在宿主侧发现测试服务。来宾 DNS 和跨容器通信仍未验证。[BuildKit](docs/testing.zh-CN.md#buildkit)、[便携 CLI](docs/testing.zh-CN.md#便携-cli)、[客户端探测](docs/testing.zh-CN.md#python-客户端)和[性能测量](docs/performance.zh-CN.md)的适用范围见各自记录。
