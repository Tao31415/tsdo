# tsdo

基于 Tailscale 的多设备同步待办清单。单一 Go 二进制，提供 CLI、终端 TUI 和极简 Web UI，无需中心服务器：每台设备保存自己的 append-only 操作日志，并直接同步给 tailnet 上的其他设备。

[English](README.md) · [架构说明](docs/architecture.md) · [同步协议](docs/protocol.md) · [更新日志](CHANGELOG.md)

## 特性

- 类似 opencode 的双进程架构：后台 **server** 持有状态并负责同步；**UI** 进程（CLI / TUI / Web）通过本地 API 接入。
- Local-first：离线可用，重新联网后自动合并。
- 操作日志 append-only + 字段级 HLC 最后写入获胜（LWW），配合向量时钟做反熵同步，无需手动解决冲突。
- 两种构建变体：
  - **full**（默认）：内嵌 `tsnet` 节点，无需系统安装 Tailscale；首次运行打印登录 URL（也可设置 `TS_AUTHKEY`）。
  - **lite**（`-tags lite`）：依赖已安装并登录的 `tailscaled`，通过 LocalAPI 访问，二进制更小。
- Web UI 便于测试，支持 SSE 实时更新；所有操作也有一次性 CLI 命令，方便脚本调用。
- 每条操作记录产生它的机器信息：Tailscale IP、主机名、账号、平台与本地用户名。TUI 按 `n`、Web UI 的「节点」面板可查看所有已知机器及每条待办的最后修改来源及对端同步延迟（`rtt_us` / `rtt_ms`）。

## 安装

```sh
curl -fsSL https://raw.githubusercontent.com/Tao31415/tsdo/main/install.sh | sh
```

脚本安装到 `$HOME/.local/bin`（可用 `TSDO_INSTALL_DIR` 覆盖），并在有 `checksums.txt` 时校验下载内容。使用 `TSDO_UPDATE_REPO=owner/repo` 指向自己的仓库，`TSDO_VERSION=v1.2.3` 固定版本。`install.sh --lite` 选择依赖系统 Tailscale 的轻量版本。

从源码构建（Go 1.27+）：

```sh
go build -o tsdo .                 # full：内嵌 tsnet
go build -tags lite -o tsdo-lite . # lite：使用系统 tailscaled
```

## 快速开始

```sh
tsdo login                 # full 版本：打开打印出的 URL 加入 tailnet
tsdo add "买牛奶" -p 1 --due 2026-12-20
tsdo ls                    # 列出未完成待办
tsdo done <id>             # 标记完成；`done -u <id>` 取消完成
tsdo                       # 打开交互式 TUI（等价于 `tsdo tui`）
tsdo web                   # 打印/打开 Web UI
tsdo status                # 查看节点、同步与登录状态
```

在第二台设备运行 `tsdo`（同一个 tailnet），待办会在一个同步周期（默认 5 秒）内出现，无需额外配置或云端账号。

## 命令

| 命令 | 说明 |
| --- | --- |
| `tsdo` / `tsdo tui` | 交互式终端 UI（实时更新） |
| `tsdo server` | 前台运行持有状态的服务进程 |
| `tsdo login` | 等待 tailnet 登录并打印认证 URL |
| `tsdo add <标题...>` | 新增待办（`-l/--list`、`-n/--notes`、`-p/--priority`、`-d/--due`） |
| `tsdo ls` | 列出待办（`-a` 包含已完成，`-l` 按列表过滤） |
| `tsdo done <id>` | 标记完成（`-u` 标记未完成） |
| `tsdo edit <id>` | 修改标题/备注/截止日期/优先级/列表 |
| `tsdo rm <id>` / `tsdo restore <id>` | 删除 / 恢复待办 |
| `tsdo list {ls,create,rename,rm}` | 管理列表 |
| `tsdo web` | 打开 Web UI（`--no-open` 只打印 URL） |
| `tsdo status` | 节点、tailnet 与同步对端状态 |
| `tsdo sync` | 立即触发一次同步 |
| `tsdo doctor` | 校验本地操作日志（只读） |
| `tsdo version` | 版本、commit、构建时间、Go 版本、传输模式 |
| `tsdo info` | 本地配置、路径和节点 ID（无需启动服务） |
| `tsdo stop` | 优雅停止本地服务进程 |
| `tsdo update` | 更新到最新版本（`--check`、`--force`、`--version vX.Y.Z`） |
| `tsdo uninstall` | 停止服务并删除本地数据（`--yes`、`--keep-data`） |

全局参数：`--state-dir`、`--hostname`、`--local-port`、`--sync-port`、`--sync-interval`、`-v/--verbose`。

## 配置

环境变量（命令行参数优先）：

| 变量 | 默认值 | 含义 |
| --- | --- | --- |
| `TSDO_STATE_DIR` | `<用户配置目录>/tsdo` | 状态、操作日志与 tsnet 密钥 |
| `TSDO_LOCAL_PORT` | `8420` | 本地回环 API 端口 |
| `TSDO_SYNC_PORT` | `8421` | tailnet 同步端口 |
| `TSDO_SYNC_INTERVAL` | `5s` | 反熵同步间隔 |
| `TSDO_HOSTNAME` | `tsdo-<机器名>` | tailnet 主机名 |
| `TSDO_UPDATE_REPO` | 构建时的 `Repo` | `update` / `install.sh` 使用的 GitHub 仓库 |
| `TS_AUTHKEY` | — | full 版本可选的 Tailscale auth key |
| `TSDO_BANNER` | 显示 | TUI 启动 banner；设为 `0` 关闭 |

高级同步覆盖项（主要用于同机多系统，如 Windows + WSL 镜像网络）：`TSDO_PEER_PREFIX`（允许的 peer 主机名前缀，逗号分隔，替代 `tsdo-*`）、`TSDO_PEER_HOST`（固定 peer 主机）、`TSDO_PEER_PORT`（固定 peer 端口）、`TSDO_SYNC_BIND`（同步监听地址，替代 Tailscale IP）。

## 同步原理

每次修改都会追加一条 op（节点号:序号、HLC、目标、字段）到本地日志。各设备周期性拉取对端的向量时钟差集并推送自己缺少的 op；本地变更还会立即推送。op 按字段用 HLC 合并，因此并发修改最终收敛到一致状态；删除通过墓碑记录，可恢复。详见 [docs/protocol.md](docs/protocol.md)。

## 开发

```sh
make check          # 格式检查 + vet + 测试 + 两种构建
make test           # go test ./...
make release-local  # 交叉编译 6 个产物 + dist/checksums.txt
```

`.github/workflows/ci.yml` 在 push/PR 时运行检查；`release.yml` 构建 linux-x86_64 / macos-arm64 / windows-x86_64 三种平台 × 两种变体，并在 tag push 时创建 draft release（可通过 workflow dispatch 调整）。

## 许可

MIT — 见 [LICENSE](LICENSE)。
