# LXNT 开发进度

[English](PROGRESS.md) · [路线图](docs/roadmap.zh-CN.md) · [开发流程](docs/development.zh-CN.md)

**里程碑 1 · [在 Windows x64 上运行官方 Alpine](docs/roadmap.zh-CN.md#官方镜像) 阻塞在 shell 启动前。** [提交 eaf3e41 的对照运行](https://github.com/Sanjeever/lxnt/actions/runs/50319884941)使用 [Alpine 3.22.8](test/reference/official-alpine.sh)，固定 `linux/amd64` 清单摘要为 `sha256:9db2934886712d877c932e07249c75a59e6ca27adfbccc05261987a17bef2d63`。

[Linux](https://github.com/Sanjeever/lxnt/actions/runs/50319884941/job/155219651673) 输出系统信息、根目录列表和 `LXNT` 后退出 37，新容器退出 0。[Windows 两次运行](https://github.com/Sanjeever/lxnt/actions/runs/50319884941/job/155219753253)均退出 125，来宾标准输出和标准错误为空，运行时诊断相同。

```text
lxnt: execution failed: expected an explicit executable path in the guest root, got "/bin/sh"
```

macOS arm64 使用 Linux 产物复现了相同的路径错误。两项 Windows 检查均未通过。官方 Redis、nginx 和 Docker 工作流仍待验证。

## 从这里接续

1. 取运行 `50319884941` 的 `official-alpine` 产物，执行 `bash test/reference/official-alpine.sh lxnt` [复现问题](docs/testing.zh-CN.md#在-windows-上验证官方-alpine)。产物过期时执行 `gh workflow run official-alpine.yml --ref main` 并核对 SHA。
2. 将失败缩减为 OCI 回归测试。[命令校验](internal/oci/process.go)在[镜像层组装](internal/oci/layer.go)前拒绝多级路径。镜像配置指定 `/bin/sh`，镜像层包含 `bin/sh -> /bin/busybox`。在来宾根目录内解析路径，保留原命令，禁止访问宿主路径。
3. 每次修复后，针对推送版本重跑专项对照，核对两次运行。常规 CI 使用另一份 [minirootfs](test/reference/alpine.sh)。

## 已验证

[提交 f8a9855 的 CI](https://github.com/Sanjeever/lxnt/actions/runs/50319476320) 在 Ubuntu 24.04、[macOS](https://github.com/Sanjeever/lxnt/actions/runs/50319476320/job/155218219903) 和 [Windows Server 2025 x64](https://github.com/Sanjeever/lxnt/actions/runs/50319476320/job/155218365568) 通过。macOS 对比了 30 个参考用例并交叉编译 Windows 程序。Windows 使用 LXNT 的 Go 解释器运行完整测试。以下结果是可信输入的回归基准。LXNT [尚无沙箱](docs/security.zh-CN.md)。

- [Alpine 3.22.8 minirootfs](test/reference/guests.json) 提供 musl 和 BusyBox。[显式指定解释器的管道用例](internal/runner/apps_test.go)把 `LXNT\n` 写入 `result.bin`，退出状态为 37。
- [双层测试镜像](docs/testing.zh-CN.md#本地-oci-镜像)多次运行均从全新状态启动，退出状态为 28。[Redis 恢复用例](internal/runner/redis_test.go)使用[四份 ELF 组装的镜像](internal/runner/image_test.go)，从卷中读回 `saved`。
- [Compose](docs/testing.zh-CN.md#docker-cli) 在宿主侧发现测试服务。来宾 DNS 和跨容器通信仍未验证。[BuildKit](docs/testing.zh-CN.md#buildkit)、[便携 CLI](docs/testing.zh-CN.md#便携-cli)、[客户端探测](docs/testing.zh-CN.md#python-客户端)和[性能测量](docs/performance.zh-CN.md)的适用范围见各自记录。
