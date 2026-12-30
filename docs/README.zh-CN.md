# tsdo

一款本地优先的待办清单，支持命令行、终端界面和内置网页。每台设备保存追加式操作日志。已发布的 v0.1.4 使用 Tailscale 同步，开发版使用 Tailcat 免登录同步。

[English](../README.md) · [架构说明](architecture.md) · [同步协议](protocol.md) · [更新日志](../CHANGELOG.md)

## 开发版 T15

本版可以离线编辑待办、管理设备组并办理一次性普通邀请。切换前用原程序停止旧服务，每个状态目录使用独立的本机端口。升级沿用节点号和历史，保留旧 `tsnet/` 目录，不读取其中的登录材料。两种构建标签都通过 Tailcat 办理邀请、结果取回和同步。可用附近设备配对，或私下传递一次性邀请。下方另列已发布的 v0.1.4 用法。

```sh
go build -o tsdo .
./tsdo add "买牛奶"
./tsdo devices          # 仅查看，不建组
./tsdo devices create   # 本机成为唯一成员和首任管理设备
./tsdo devices invite   # 打印一次性邀请，请私下传递
./tsdo status
# 第二个副本使用独立目录和端口，标准输入只传邀请正文
second="$HOME/.tsdo-second"
./tsdo --state-dir "$second" --local-port 8423 devices join
./tsdo --state-dir "$second" --local-port 8423 devices recover  # 仅在加入中断时使用
```

在 TUI 按 `v`，或在网页点「添加设备」。TUI 按 `c` 建组，按 `j` 粘贴邀请，按 `i` 签发、`x` 取消未使用邀请。单成员组按 `e` 后用 `y` 确认结束、`n` 取消，按 `r` 刷新。CLI 只从标准输入读取邀请。在终端粘贴邀请正文后按回车，macOS 和 Linux 上再按 `Ctrl+D` 结束输入。邀请不接受命令行参数，也不会自动写入剪贴板。加入前会展示全部合并范围和无法收回的后果。本版已移除 `login` 命令，不再监听旧 tailnet。

<a id="nearby-pairing"></a>

**在附近配对**时，只选择你完全信任的设备。加入会双向合并全部清单、待办、删除记录、转交历史和机器信息。已交付的数据无法收回。

1. 管理设备运行 `tsdo devices nearby`，开启 5 分钟窗口。两台电脑都没有组时，先在要担任管理设备的一台运行 `tsdo devices create`。
2. 未入组设备运行 `tsdo devices nearby`，按管理设备上显示的临时编号选择对应序号。两台同名电脑也按编号区分。浏览本身不会建组。
3. 在管理设备运行 `tsdo devices approve`，逐位比对两屏上的 8 位核对码。仅在相同且确为本次申请时输入 `y`。遇到陌生申请或码不同，请在任一端运行 `tsdo devices cancel-nearby`。用 `tsdo devices` 检查最终名单。

TUI 两端按 `v` 后按 `n`，加入端用上下键选中编号并回车，管理端核对后按 `a`、`y` 批准。按 `z` 取消附近配对。网页在「添加设备 → 附近设备」中操作，管理端勾选「两屏核对码一致」后批准。关闭界面不会取消后台窗口。首次成功、取消、服务退出或到期即关窗。

附近发现使用 IPv4 mDNS。列表为空时可以改用 `devices invite` 和 `devices join`。开关附近窗口与签发、取消普通邀请相互独立。名单变更后，旧版本的未用邀请和待批申请失效。发现设备不代表隧道可用或已获授权。

**入组后**，双方核验签名名单和连接身份，再自动合并所有清单和历史。用 `tsdo status`、TUI 设备页或网页「添加设备」查看在线数。用 `tsdo sync`、TUI 的 `Ctrl+R` 或网页「立即同步」请求一轮补齐。后台默认每 5 秒重试，断网仍可编辑。首次配置与新建隧道需要可达的 DERP。首次配置保存隧道端口（`--sync-port` 默认 8421）和会合区域，`TSDO_TAILCAT_DERP_MAP_URL` 可指定可信的初始地图。旧版地址、端口覆盖和主机名前缀不参与找设备。测试使用本机 DERP/STUN。T05 前未签署连接信息的开发版多人组只能本地使用。

<a id="remove-device"></a>

**移除设备**。在管理设备上执行 `tsdo devices`，核对目标成员的短号。同名时也按短号区分，至少使用 8 位且须唯一。执行 `tsdo devices remove <成员短号>` 后核对并确认。在 TUI 按 `v`，用上下键选中成员，按 `d`，再按 `y` 确认或 `n` 取消。网页在「添加设备 → 当前成员」点对应行的「移除」。确认期间名单发生变更，需要重新核对。

每台设备收到新名单后立即断开目标。尚未收到名单的成员仍可能和对方同步。移除无法收回已交付的数据，留组成员以后仍能转交已收到的修改，原始来源不变。

<a id="roster-confirmations"></a>

**名单确认**。在管理设备上运行 `tsdo devices`，或打开网页「添加设备 → 名单确认」。展开记录可看被移除的短号、移除版本和每台留组设备的确认情况。TUI 按 `v`、`h` 打开，左右键切换记录，上下键查看成员，`r` 刷新，Esc 返回。

例如，第 6 版移除 C，B 从第 5 版直接采用第 8 版。B 保存名单、执行移除并签名后，其他成员也能代转确认。管理端核实后，B 这一行显示「已确认（第 8 版）」。暂停待办同步不影响代转。「尚未收到确认」表示结果未知，B 可能已经执行。在线或已同步都不能代替确认。只核对移除时已在组内、现在仍保留同一成员身份的对端。

**本机退组**。仅连接失败时显示「无法连接，成员资格未确认」，核实移除证明后才显示「已被移除」。两种情况下仍能离线编辑，也能用 `tsdo devices leave` 退组。TUI 按 `v`、`l` 后确认，网页点「本机退组」。退组会停止包括名单在内的全部原组联系，保留本地历史和原副本证明，管理设备的名单不变。

<a id="rejoin"></a>

**用原目录回到原组**。主动退组或已核实被移除后，可以继续在原目录编辑。重新配对会双向合并完整历史，包括离组期间的修改、删除和恢复。

1. 管理设备先用 `tsdo devices` 核对名单。旧身份仍在时，请[指定旧身份进行替换](#replace-device)。已经移除时，使用普通邀请或[附近配对](#nearby-pairing)。
2. 在原目录执行 `tsdo devices join`，从标准输入粘贴邀请。也可以在 TUI 按 `v`、`j`，或在网页「添加设备」中粘贴邀请后点「重新加入原组」。选择附近配对时仍要比对两屏核对码并由管理设备批准。
3. 用 `tsdo devices` 核对新的成员短号。原始来源和操作序号延续，旧身份的名单确认不会转给新身份。若仍暂停，请核对[暂停设置](#pause-sync)。

中断后用 `tsdo devices recover` 取回本次结果。放弃申请会保留原组限制。重试前请管理设备核对是否已登记。要加入其他现有组，或遇到原副本证明缺失、来源冲突时，请**保留原目录，另用空目录和独立的本机端口加入**。

<a id="transfer-admin"></a>

**转交管理权**。先把组内各端升级到支持转交的版本。让 A 和 B 同时在线，按成员短号核对设备。A 确认发起后，立即关闭附近窗口、作废未用邀请和待批请求，暂停增删成员。已有成员继续同步。

| 操作 | CLI | TUI 设备页 | 网页 |
| --- | --- | --- | --- |
| A 发起 | `tsdo devices transfer <成员短号>` | 选中 B，按 `t`、`y` | 在 B 旁点「转交管理权」并确认 |
| B 决定 | `tsdo devices accept-transfer` 或 `tsdo devices decline-transfer` | `t` 接任或 `f` 拒绝，再按 `y` | 点「接任」或「拒绝接任」并确认 |
| A 交出前取消 | `tsdo devices cancel-transfer` | 按 `t`、`y` | 点「取消转交」并确认 |

取消后旧邀请和请求仍然失效。正式交出后请保留双方目录，重连自动续办。A 不能自行收回权限。B 接任后，A 继续以普通成员同步，其他成员上线后自动跟进。原签发端只在原 24 小时剩余期限内交付同一次申请的结果。

**首次入组未收到结果，原签发端已退组或不可达**。先在申请端用 `tsdo devices` 或设备页查看待取回的成员短号，让 B 核对名单。若登记仍在，核对无误后在申请端确认放弃本次申请，再由 B [指定这条登记进行替换](#replace-device)，申请端使用原目录。普通邀请不能覆盖这条登记。若已收到结果、仅待确认，直接用 `tsdo devices recover` 补确认。

<a id="replace-device"></a>

**替换仍在名单上的旧身份**。申请端使用原目录。管理设备按成员短号核对目标，同名设备也要分别核对。任选一条路径。

| 路径 | 管理设备的操作 |
| --- | --- |
| 远程 | 运行 `tsdo devices replace <成员短号>`，确认要替换的身份。TUI 按 `v` 后选中成员，按 `b`、`y`。网页在成员旁点「替换」，确认「签发替换邀请」。私下发送 5 分钟内有效的邀请，原目录正确兑换后直接生效。 |
| 附近 | [开窗并在申请端选中该窗口](#nearby-pairing)，比对两屏核对码。管理设备运行 `tsdo devices approve-replacement <成员短号>` 并确认。TUI 用上下键选中旧成员，再按 `b`、`y`。网页先选旧成员，再勾选「两屏核对码一致」并确认「批准替换」。 |

用 `tsdo devices cancel-invite` 取消未用邀请，用 `tsdo devices cancel-nearby` 关闭附近窗口。普通邀请或普通批准不能重复登记。换了目录、旧身份已移除或已被替换时，申请会被拒绝，请重新核对名单。替换成功只升一版，成员数不变。各端收到新名单后断开旧身份，原副本的暂停设置保留，需要时手动恢复。

<a id="pause-sync"></a>

**暂停与恢复**。在需要暂停的本机副本运行 `tsdo devices`，按成员短号区分同名设备。短号至少 8 位，并且要能唯一确定名单中的另一台设备。

```sh
tsdo devices pause <成员短号>    # 暂停与这台设备直接收发
tsdo devices pause all           # 再暂停本机的全部待办同步
tsdo devices resume all          # 解除全局暂停，保留逐台暂停
tsdo devices resume <成员短号>   # 解除这台设备的单独暂停
```

在 TUI 按 `v`，用上下键选中其他成员，按 `p` 暂停或恢复该设备，按 `g` 切换全局暂停。网页在「添加设备 → 当前成员」操作。两层设置各自保存，重启后仍生效。

仅暂停 C 时，其他成员仍能转交 C 的修改。全局暂停期间，本机不收发待办，手动同步也不能绕过。可以继续本地编辑、核验和更新名单。此时单独恢复 C，须等解除全局暂停后，才会与仍有资格的 C 补齐历史。

**管理设备离线时**，已获授权的成员可以直接同步。如果你离线时管理设备批准了另一台电脑，新成员可以在首次联系时带来签名名单。核验通过后无需重新配对。只有管理设备能签发邀请。用 `tsdo devices`、`tsdo status` 或网页「添加设备」查看当前成员、连接状态和操作来源。在 TUI 按 `v` 看成员，按上下键滚动，回到主界面按 `n` 看当前来源，按 `o` 逐条查看操作当时的机器快照。CLI 可用 `tsdo origins [id]`，网页中待办后的来源标记可点击。同名设备用成员短号和节点号区分。未写过操作的新成员也在名单中。其他设备转交来的历史来源可能从未直连过本机。

**出现来源冲突时**，请保留原目录，另用空目录加入。原目录仍可本地编辑，尚未同步的内容请单独核对。原地升级沿用来源节点号。复制目录或回滚旧备份可能复用操作序号，无法保证发现所有克隆。

**加入中断后**，保留双方原目录，使用原目录重启签发服务。在申请端运行 `tsdo devices recover`，或在 TUI 设备页按 `u`，或在网页点「取回入组结果」。已入组但确认未送达时，同一操作只重试收件确认。无需重新粘贴邀请。

未用邀请默认 5 分钟到期，签发服务重启即作废。已兑换的结果跨重启保留，确认收到或兑换成功满 24 小时即清理。过期仍未收到时，请联系管理设备核对登记后再重配。如决定停止取回，在申请端确认 `tsdo devices cancel-join`，或在待取回的 TUI 设备页按 `x` 再按 `y`，或在网页确认「放弃本次申请」。本机放弃不会删除签发端的登记。

请妥善保管 `group.json`、`group/replica.key` 和 `tailcat.json`，勿分享或手动删除。任一文件损坏仍可本地编辑，请保留原目录，用兼容版本检查记录后重试。`uninstall --keep-data` 只停服务。`uninstall --yes` 不能代替结束组，也不能跳过停服和状态检查。

## 已发布的 v0.1.4

### 特性

- CLI、Bubble Tea TUI 和内置 Web UI。后台 **server** 持有状态，UI 进程通过本地 API 接入。
- Local-first：离线可用，重新联网后自动合并；删除通过墓碑记录，可恢复。
- 操作日志 append-only + 字段级 HLC 最后写入获胜（LWW）+ 向量时钟反熵同步，无需手动解决冲突。
- **full** 变体内嵌 `tsnet` 节点（无需系统安装 Tailscale）；**lite** 依赖已登录的 `tailscaled`，二进制更小。
- 每条操作记录当时的机器信息：局域网地址、主机名、旧账号、平台、本地用户名、同步隧道 IP、名单验证隧道 IP 和公网候选地址。TUI 按 `n`、Web「节点」面板可查看机器列表、待办最后修改来源和对端延迟。
- CLI、TUI 与 Web UI 均支持中英双语。语言自动跟随系统 locale（`LANG`/`LC_*`），也可用 `--lang` / `TSDO_LANG` 指定；Web UI 按 `navigator.language` 自动识别并提供界面内切换。时间统一以 UTC 存储，并按各设备本地时区展示。

### 安装

```sh
curl -fsSL https://raw.githubusercontent.com/Tao31415/tsdo/main/install.sh | sh
```

默认安装到 `$HOME/.local/bin`。可用 `TSDO_INSTALL_DIR` 指定目录、`TSDO_VERSION=vX.Y.Z` 固定版本、`TSDO_UPDATE_REPO=owner/repo` 指向 fork；`install.sh --lite` 选择轻量变体。下载在有 `checksums.txt` 时自动校验。

从源码构建开发版请看[开发版 T15](#开发版-t15)。

### 快速开始

```sh
tsdo login                 # full 版本：打开打印出的 URL
tsdo add "买牛奶" -p 1 --due 2026-12-20
tsdo ls                    # 列出未完成待办
tsdo done <id>             # 用 -u 取消完成
tsdo                       # 打开 TUI（别名：tsdo tui）
tsdo web                   # 打印/打开 Web UI
```

在第二台设备上，full 版用 `tsdo login`、lite 版用系统 Tailscale 客户端加入同一个 tailnet，然后运行 `tsdo`。默认每 5 秒同步一次，历史较多时可能需要多个周期。无需另行注册 tsdo 账号。

### 命令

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

### 配置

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

### 同步原理

每次修改追加一条 op（节点号:序号、HLC、目标、字段）。各设备拉取对端的向量时钟差集并推送缺失的 op，本地变更也会立即推送；字段按 HLC 合并，并发修改最终收敛。详见 [同步协议](protocol.md)。

#### 新设备首次同步

全新设备的 op 日志为空，历史数据全部从 peer 拉取。加入前请确认：

- **主机名前缀** — 发现机制只认 `tsdo-` 开头的 tailnet 主机名（默认的 `tsdo-<机器名>` 符合）。若用 `TSDO_HOSTNAME` 改成了其他名字（`tao`、`mac` 等），需在**所有**节点上统一设置 `TSDO_PEER_PREFIX`，否则互相发现不了。
- **至少一台可达的 peer** — 历史数据冗余在每台节点的 op 日志里，有一台在线即可。所有节点须使用相同同步端口（默认 `8421`）；同机或同一网络命名空间的两个实例用 `TSDO_PEER_HOST` / `TSDO_PEER_PORT` / `TSDO_SYNC_BIND` 覆盖。每轮最多拉 500 条 op、间隔 5 秒，数据量大时需多轮才能追平。
- **时钟基本准确** — HLC 比接收方时间超前 5 分钟以上的 op 会被拒绝并警告，各设备请保持 NTP 校时。

### 日期与时间

- `--due` 接受 `YYYY-MM-DD`（按 **UTC 午夜**处理）或任意 RFC3339 时间（如 `2026-12-20T09:30:00+08:00`）。值会被规范化并**以 UTC 存储**，因此各设备保存的是同一绝对时刻。
- 时间字段（`due`、`created_at`）按**查看方本地时区**展示：Web 用浏览器时区，CLI/TUI 用主机时区。`Inbox` 列表名仅在展示时翻译（中文显示 `收件箱`），存储名保持 `Inbox` 不变。
- 语言与时区只用于展示，不写入同步的操作日志，因此不同设备的语言/时区差异不会造成同步冲突。

## 开发

服务重启后请重新打开 TUI 或再次运行 `tsdo web`。本机 HTTP 脚本写入或访问设备组都需要[实例前缀](protocol.md#local-instance-binding)。另见[现有架构](architecture.md)、[同步协议](protocol.md)和[已确认的免登录同步设计](tailcat.md)。

```sh
make check          # 格式检查 + vet + 测试 + 两种构建
make test
make release-local  # 交叉编译 6 个产物 + dist/checksums.txt
```

push/PR 触发 CI；tag push 构建并发布 release（可通过 workflow dispatch 调整）。

## 许可

MIT — 见 [LICENSE](../LICENSE)。
