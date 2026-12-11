# tsdo

基于 Tailscale 的多设备同步待办清单。单一 Go 二进制，无需中心服务器：每台设备保存 append-only 操作日志，并直接同步给 tailnet 上的其他设备。

[English](../README.md) · [架构说明](architecture.md) · [同步协议](protocol.md) · [更新日志](../CHANGELOG.md)

## 特性

- CLI、Bubble Tea TUI 和内置 Web UI。后台 **server** 持有状态，UI 进程通过本地 API 接入。
- Local-first：离线可用，重新联网后自动合并；删除通过墓碑记录，可恢复。
- 操作日志 append-only + 字段级 HLC 最后写入获胜（LWW）+ 向量时钟反熵同步，无需手动解决冲突。
- **full** 变体内嵌 `tsnet` 节点（无需系统安装 Tailscale）；**lite** 依赖已登录的 `tailscaled`，二进制更小。
- 每条操作记录机器信息：Tailscale IP、主机名、账号、平台与本地用户名。TUI 按 `n`、Web「节点」面板可查看机器列表、待办最后修改来源和对端延迟。
- CLI、TUI 与 Web UI 均支持中英双语。语言自动跟随系统 locale（`LANG`/`LC_*`），也可用 `--lang` / `TSDO_LANG` 指定；Web UI 按 `navigator.language` 自动识别并提供界面内切换。时间统一以 UTC 存储，并按各设备本地时区展示。

## 安装

```sh
curl -fsSL https://raw.githubusercontent.com/Tao31415/tsdo/main/install.sh | sh
```

默认安装到 `$HOME/.local/bin`。可用 `TSDO_INSTALL_DIR` 指定目录、`TSDO_VERSION=vX.Y.Z` 固定版本、`TSDO_UPDATE_REPO=owner/repo` 指向 fork；`install.sh --lite` 选择轻量变体。下载在有 `checksums.txt` 时自动校验。

从源码构建（Go 1.27+）：

```sh
go build -o tsdo .                  # full
go build -tags lite -o tsdo-lite .  # lite
```

## 快速开始

```sh
tsdo login                 # full 版本：打开打印出的 URL
tsdo add "买牛奶" -p 1 --due 2026-12-20
tsdo ls                    # 列出未完成待办
tsdo done <id>             # 用 -u 取消完成
tsdo                       # 打开 TUI（别名：tsdo tui）
tsdo web                   # 打印/打开 Web UI
```

在另一台同 tailnet 的设备上运行 `tsdo`，待办会在一个 5 秒同步周期内出现。无需云端账号或额外配置。

## 命令

| 命令 | 说明 |
| --- | --- |
| `tsdo` / `tsdo tui` | 交互式 TUI（实时更新） |
| `add`、`ls`、`done`、`edit`、`rm`、`restore` | 待办增删改查（`done -u` 取消完成） |
| `list {ls,create,rename,rm}` | 管理列表 |
| `login`、`status`、`sync` | tailnet 登录、对端状态、立即同步 |
| `web` | 打开 Web UI（`--no-open` 只打印 URL） |
| `server` | 前台运行持有状态的服务进程 |
| `doctor` | 校验本地操作日志（只读） |
| `version`、`info` | 构建信息；本地配置与路径 |
| `stop`、`update`、`uninstall` | 服务与生命周期管理 |

全局参数：`--state-dir`、`--hostname`、`--local-port`、`--sync-port`、`--sync-interval`、`--lang`、`-v/--verbose`。

TUI 快捷键：`j/k` 移动、`space` 完成、`a` 添加待办、`A` 新建列表、`e` 编辑、`d` 删除、`0`–`3` 优先级、`h/l` 切换列表、`/` 过滤、`n` 机器、`ctrl+r` 同步、`q` 退出。TUI 语言在启动时通过 `--lang` / `TSDO_LANG` 选择；Web UI 有界面内中/EN 切换按钮。

## 配置

环境变量（命令行参数优先）：

| 变量 | 默认值 | 含义 |
| --- | --- | --- |
| `TSDO_STATE_DIR` | `<用户配置目录>/tsdo` | 状态、操作日志、tsnet 密钥 |
| `TSDO_LOCAL_PORT` | `8420` | 本地回环 API 端口 |
| `TSDO_SYNC_PORT` | `8421` | tailnet 同步端口 |
| `TSDO_SYNC_INTERVAL` | `5s` | 反熵同步间隔 |
| `TSDO_HOSTNAME` | `tsdo-<机器名>` | tailnet 主机名 |
| `TSDO_LANG` | — | 输出语言 `en`/`zh`（否则从 `LANG`/`LC_*` 检测）；`--lang` 优先 |
| `TSDO_UPDATE_REPO` | 构建时的 `Repo` | `update` / `install.sh` 使用的仓库 |
| `TS_AUTHKEY` | — | full 变体可选的 auth key |

同机多系统（如 WSL 镜像网络）可用 `TSDO_PEER_PREFIX`、`TSDO_PEER_HOST`、`TSDO_PEER_PORT`、`TSDO_SYNC_BIND` 覆盖 peer 发现与监听地址。

## 同步原理

每次修改追加一条 op（节点号:序号、HLC、目标、字段）。各设备拉取对端的向量时钟差集并推送缺失的 op，本地变更也会立即推送；字段按 HLC 合并，并发修改最终收敛。详见 [同步协议](protocol.md)。

### 新设备首次同步

全新设备的 op 日志为空，历史数据全部从 peer 拉取。加入前请确认：

- **主机名前缀** — 发现机制只认 `tsdo-` 开头的 tailnet 主机名（默认的 `tsdo-<机器名>` 符合）。若用 `TSDO_HOSTNAME` 改成了其他名字（`tao`、`mac` 等），需在**所有**节点上统一设置 `TSDO_PEER_PREFIX`，否则互相发现不了。
- **至少一台可达的 peer** — 历史数据冗余在每台节点的 op 日志里，有一台在线即可。所有节点须使用相同同步端口（默认 `8421`）；同机或同一网络命名空间的两个实例用 `TSDO_PEER_HOST` / `TSDO_PEER_PORT` / `TSDO_SYNC_BIND` 覆盖。每轮最多拉 500 条 op、间隔 5 秒，数据量大时需多轮才能追平。
- **时钟基本准确** — HLC 比接收方时间超前 5 分钟以上的 op 会被拒绝并警告，各设备请保持 NTP 校时。

## 日期与时间

- `--due` 接受 `YYYY-MM-DD`（按 **UTC 午夜**处理）或任意 RFC3339 时间（如 `2026-12-20T09:30:00+08:00`）。值会被规范化并**以 UTC 存储**，因此各设备保存的是同一绝对时刻。
- 时间字段（`due`、`created_at`）按**查看方本地时区**展示：Web 用浏览器时区，CLI/TUI 用主机时区。`Inbox` 列表名仅在展示时翻译（中文显示 `收件箱`），存储名保持 `Inbox` 不变。
- 语言与时区只用于展示，不写入同步的操作日志，因此不同设备的语言/时区差异不会造成同步冲突。

## 开发

```sh
make check          # 格式检查 + vet + 测试 + 两种构建
make test
make release-local  # 交叉编译 6 个产物 + dist/checksums.txt
```

push/PR 触发 CI；tag push 构建并发布 release（可通过 workflow dispatch 调整）。

## 许可

MIT — 见 [LICENSE](../LICENSE)。
