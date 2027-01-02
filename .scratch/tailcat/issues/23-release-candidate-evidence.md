# T23 发布候选复核记录

**[rc.3 实机验收](#s50-rc3)（2027-01-02）**　Windows 11、Ubuntu 24.04 均完成 v0.1.4 原版 full 公开下载原地升级、lite 缺件后另装。首次中英文诊断 8/8、立即停服 24/24 通过。每台重启后两副本双向新增，两个来源都连续至 8。Latest 仍为 v0.1.4。[复验包和命令](#s50-rc3-replay)单独绑定 `70212b2`。S50 仍待验。

**rc.1 与开发版**　[macOS](#s50-public-rc1) 和 [Windows、Ubuntu](#s50-public-native) 均完成 rc.1 公开源双路径升级。Windows 首次离线诊断与 Ubuntu 立即停服存在反例。[两项修复的开发版](#s50-development)先在两台实机回归，后续以 rc.3 原程序单独验证。

**此前进度**　[Windows 11 和 Ubuntu 24.04 实机](#s50-native-results)用留存包运行 `TestS50Native`，两台均通过，输入未变，测试目录及进程已复核清理。当时 rc.1 尚未公开，发布源返回 404。[同批程序在 macOS 上的实机复验](#s50-native-batch)包括旧 lite 独立程序位置、访问探针、三端交互和真实发布源检查。

**rc.1 批次**　[合并后正式验收材料](#t23-materials)对应 `5361f5f`。下文各历史批次保留各自的提交、程序与测试结果。S50 仍待验。

[受管理安装与清理](#s50-managed)和[逐场景映射](23-scenario-matrix.md#scenario-tests)对应交接时的实测批次。[内嵌网页空白修正后的单独复验](#s50-managed-recheck)列出变更后的文件绑定与实测范围。各节只对应当时的构建和环境。

2027-01-01，macOS arm64，Go 1.27.5。基线 `f1159d9` 之后有未提交实现。本次使用隔离目录、合成数据、模拟发布源和本机回环。未访问真实发布源、操作日常安装、生成正式验收声明或创建发布草稿。[S50](../acceptance.md#record-s50) 仍待验。

## 本地复现

在仓库根目录使用本次专用的空输出目录。下列命令不修改版本库历史。临时文件不作为后续发布凭据。

```sh
export GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local
root="$(mktemp -d)"
export DIST="$root/release" TSDO_REMINDER_DIR="$root/client" TSDO_STATE_DIR="$root/replica"
make release-local
make verify-local
(cd "$DIST" && shasum -a 256 -c checksums.txt)
TSDO_TEST_CANDIDATE="$DIST" go test -race -count=1 -run '^Test(ReleaseCandidate|Installer)' ./test
make release-local DIST="$root/again"
cmp "$DIST/checksums.txt" "$root/again/checksums.txt"
cmp "$DIST.candidate.json" "$root/again.candidate.json"
```

## 已实测与边界

| 设计 | 验证方法 | 本地结果 | 留待实测 |
|---|---|---|---|
| Q317–318、Q334–335 | `TestUninstallScope`、`TestUninstallScopeChanges`、`TestUninstallSibling`、`TestUninstallDuringShutdown` | 子副本持锁、目录替换、别名、未知内容和安装材料均拒绝。并列目录独立，旧登录目录不进入 | 真实 Windows 重解析点、挂载边界和断电 |
| Q295–298、Q329–330、Q334 | `TestUninstallClientLoss`、`TestUninstallServerLoss`、`TestUninstallLossRecheck` | 中英文提示覆盖服务端部分完成、仅本地线索、旧代次提醒、静音、结束与重试，普通确认无法代答。原动作变化会中止 | 历史代次的正式换代链和缺失范围 |
| Q305–309、Q341 | `TestUpdateMetadata`、`TestUpdateLargeVersions`、`TestUpdateCommand` | 仅获取元数据。拒绝草稿、默认 RC、错误标签和附件，精确比较大整数。区分新版、同版和回退 | 真实来源及旧程序行为 |
| Q324–326、Q342–344 | `TestUpdateManaged`、`TestCapabilityFloor` | 合成 Go 程序及真实文件锁。换源须访问前确认。共享运行锁阻止替换。保存原件、离线续办、损坏后指定原件或授权重取通过 | 实际旧版升级、跨系统锁、故障注入、正式转换能力 |
| Q327、Q345 | `make release-local`、`make verify-local`、`TestReleaseCandidate` | Linux x86_64、macOS arm64、Windows x86_64 各一个 full 程序和一份清单。检查内嵌信息、三份实际字节和校验。安装器及候选共 13 项通过，仅执行 macOS 程序 | 干净提交、完整 53 条可核实结论、正式验收与草稿阶段 |
| Q328、Q346 | [交接中的分阶段验证](../../../HANDOFF.md) | 四套全仓各 19 个有测试的包、851 项通过。候选测试在指定目录后单独执行 | 逐项补全前期决策的正式候选矩阵 |

本轮两次独立构建的清单和外置记录逐字节一致。另行加入一个 lite 别名、改变 Windows 程序末尾、改变清单和改变候选记录，每次单独复核均失败，恢复原件后通过。未提供完整审批依据时拒绝草稿前检查。本机两份临时构建已清理。

## 后续正式验收所需文件

`internal/releasecmd` 将标签、完整提交、工作树状态、工具链、各平台构建参数和脚本及四个文件的长度、SHA-256 写入 `<DIST>.candidate.json`。程序通过 `-trimpath`、`-buildvcs=false` 和 `CGO_ENABLED=0` 构建，使用提交时间。工作树有未提交改动时，记录仅供本地复核。

草稿前另需人工复核的 `acceptance.json`，包含 `Tag`、`Commit`、`CandidateSHA256` 和 `Scenarios`。后者以 S01 至 S53 为键，每条分别记录 `Result`、`Environment`、`Command` 和 `Evidence`。验收记录本身的 SHA-256 需独立确认。工具只核验文件绑定、结构与通过字段，现场证据仍须人工复核。不得预填未通过项。工作流只消费已审阅的 `reviewed-candidate` 包，内含 `dist/`、`dist.candidate.json` 和 `acceptance.json`。当前没有生成该审批包。脚本入口固定到源码提交，附件只有三个程序和校验清单。

## 本机开发阶段的缺口（历史）

维护、离网只读、首次授权转换、封存、历史接纳和完整意图恢复已在隔离副本回归。更新后的四套全仓每套 958 项通过，候选测试另需指定产物。上文的候选记录早于本轮代码和能力变更，不能沿用为新候选证明。后续的异常材料授权换代、旧代次查询及运行期保护见下文。之后使用独立原件走旧 full 原地升级和旧 lite 手动重装，逐条核对原历史、离线修改、旧登录材料无读取及重新配对收敛。没有相应外部网络条件时保留 S30、S39 的原缺口。当前记录不改变任何场景结果。


## 换代与离网复核

[53 条场景的复验矩阵](23-scenario-matrix.md)保留原验收范围，逐项列出核对重点和反例。下列本机测试使用隔离副本。

- `TestResetChain`、`TestResetRejects`、`TestResetInterruptions`、`TestResetChainCorruption` 覆盖原生与升级副本、连续换代、旧拒绝、可信步骤、未完成首次转换、证据缺失、目录和文件替换、换代四阶段续办和拒绝回退。
- `TestResetSubmissionsCommand` 走真实本机后台。中英文 CLI 复核确认后变化、跨代同 ID、只读详情、未绑定写入、旧代次结束与重试、卸载损失。TUI 模型及 Web 正式处理器的模拟页面另测两种语言，未以此证明浏览器和伪终端验收。
- `TestOfflineProtectionRuntime` 分别改动控制资料、本机和远端来源，另加意外来源。健康检查发现异常后在线上下文关闭，本机快照仍可读。测试不证明此前已经发出的字节可以撤回。
- `TestRecoveryControl` 覆盖上一稳定头与待办意图共存，以及确认后同字节替换。程序实体由启动时观察到的文件和后续复核绑定。启动前所有依据被整体替换或回退仍可能无法识别。

### 本轮隔离构建

2027-01-01 在 macOS arm64 上，使用上文复现步骤的第一次构建、核验、逐文件检查及指定候选测试。此次没有复做第二份构建对比。当前提交为 `f1159d92a1a966e49c6cc3466f90d121c75aa6b3`，工作树有未提交改动。标签 `v0.2.0-rc.1`。三平台均使用 `CGO_ENABLED=0`、`-trimpath` 和 `-buildvcs=false`，使用提交时间，工具链为 Go 1.27.5。外置记录与临时包只供本地复核，不沿用为后续受验文件。

| 文件 | 字节数 | SHA-256 |
| --- | ---: | --- |
| `checksums.txt` | 257 | `ae189ea1f1085f976eb170ac81c72e00e959a2adb07d871bb2bc66a299400d65` |
| `tsdo-linux-x86_64` | 26067104 | `4a937fd223a1e58a8662116e37e16009bb888639db00fa45abcb9e58a0befb57` |
| `tsdo-macos-arm64` | 24116178 | `9a6ece05b598d850231bc28e441c19cc20290af1fe54efc871a34bdd2170985e` |
| `tsdo-windows-x86_64.exe` | 26199040 | `00c92934e38d2bf8ef97555313f64c56e2f86ce59aef64879d7bcf45cab05247` |
| `install.sh` | 8516 | `ce47e7e9308b6b9f93d43d39a25207fbcad5b3bf421394dd278bad79dbcf6c20` |

安装脚本单列用于核对源码，不是第五个附件。三平台程序字节与清单通过，指定候选的安装和发行测试共 13 项通过。只运行 macOS 程序。Linux 和 Windows amd64 主程序及各 13 个测试程序交叉编译通过，未在目标系统运行。

四套全仓最终各 1,007 项通过。首次普通测试在跨虚拟时钟环境中读取通知通道失败，已修正并回归。首次竞态测试在 `TestTailcatRemoveIdleAndRedial` 出现一次授权拨号失败，单项连续四次、完整竞态重跑均通过，原因仍待确认。具体命令及未测范围见[交接](../../../HANDOFF.md)。


<a id="s50-local"></a>
## 旧标签与候选的本机演练

2027-01-01，macOS arm64，Go 1.27.5。两端分别使用全新的隔离副本，所有邀请只在进程内传递。没有访问公开发布源，没有使用用户目录中的程序或登录材料。S50 仍待验。

### 复现旧版路径

在仓库根目录运行。需要本地完整的 `v0.1.4` 标签及两版离线依赖。脚本核对提交，在独立临时目录解包，用旧版 Makefile 分别构建两种旧程序。仅支持已验证的 macOS arm64 沙箱。若缺少环境，脚本失败退出。

```sh
export GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local GOWORK=off
root="$(mktemp -d)"
export DIST="$root/rc" TSDO_TEST_CANDIDATE="$root/rc"
export TSDO_STATE_DIR="$root/state" TSDO_REMINDER_DIR="$root/client"
make release-local verify-local
(cd "$DIST" && shasum -a 256 -c checksums.txt)
sh test/testdata/s50.sh
go test -race -count=1 -run '^Test(ReleaseCandidate|Installer)' ./test
```

[脚本](../../../test/testdata/s50.sh)最后执行 `go test -race -count=1 -tags s50 -timeout=240s -run '^TestS50Legacy$' ./test`。竞态检测针对 Go 测试进程。两端运行候选的实际字节。脚本另建并清理旧程序临时目录，外部指定的候选和记录留给调用者核对。

| 来源 | 具体使用方式 | 证据边界 |
| --- | --- | --- |
| 本地 `v0.1.4`，提交 `6cb6db9f6575f60bc426ed81ad1d11472bc357ec` | 原标签的 `make release-local` 以标签版本、完整提交和提交时间构建，三平台六份旧程序逐一通过清单校验。演练另用 `make build-all` 构建本机 full 和 lite | 两个本机原标签程序都实际运行了 version、旧后台、编辑与删除。没有独立下载或验证当年发布附件 |
| [单独编译的旧版测试驱动](../../../test/testdata/s50legacy/main.go) | 旧 Core 为双方创建合成账号、文档示例地址及共有历史，旧版 ReceiveOps 交换原操作。另用旧 Cobra 入口、真实编译变体与封闭 HTTP 响应实测自替换和缺少 lite | 旧后台没有登录。共有历史没有经过旧网络。CLI 适配程序与未修改的后台程序分开 |
| 旧版 update.Run | 指定真实旧程序副本为目标，验证只查元数据、下载损坏和 lite 无匹配文件均不替换，正常 full 原地替换后逐字节核对。两端已先退出，独立驱动里的停服回调只做断言 | 不依赖旧 CLI 尽力停服。模拟发布响应不证明线上发布源可用 |
| [本地候选联测](../../../test/s50_darwin_test.go) | lite 独立核验后手动替换临时程序，沿用原数据目录。两端经过相同保护、转换、写入、配对和重启 | macOS 实跑，本机回环 DERP/STUN。未验证外平台运行、真实断电或跨网升级 |

### 观察与反例

1. 两端各有清单与两条待办，每端最初都有双方各 3 条操作。停止交换后，各自通过原版服务修改一条、删除另一条。此时本机来源 5 条，对方 3 条。合成登录文件由测试父进程设置。沙箱中的普通读取在两种策略下均被操作系统拒绝。旧后台没有出站权限，新后台只能访问回环。检查旧目录文件内容未变。禁止成功读取与审计全部访问尝试是不同证据。
2. 候选首次打开旧目录时健康状态为 `upgradeRequired`。中英文 CLI 能列出未同步修改，拒绝新增与建组。两种语言拒绝确认、在确认提示出现时终止命令，都未发布转换授权。原只读服务仍能回应。明确确认后服务退出，格式切换为 2。原节点、创建时间与每份日志的原字节保留，再次 `--resume` 没有重复转换。旧 full、lite 再打开各自的已转换副本都在解析 `state.json` 时停止。
3. 每端离线新增 1 条待办后强制结束**测试后台**，从各自原目录重启仍未入组。明确建组，发出邀请但尚未兑换时双方尚未合并。兑换后及再次正常重启后，两端均为第 2 版名单、2 个成员、2 个清单、4 条可见待办和 2 条删除记录。两个来源各 6 条连续操作。逐条核对操作、原始来源、CRLF 备注、完成状态及清单归属。只有各自新操作带本机回执，查到的本机提交各 1 笔。
4. 中断点位于**确认前**和**成功写入后**。尚未验证发布中途断电、真实磁盘故障、系统自动重启、旧网络访问尝试审计或 Windows 替换。不能用本轮的程序退出代替这些分支。

### 中英文交互复验

在单独的旧标签合成副本上，用下表同批 macOS 程序运行。临时驱动只在本机使用，以下是可手工复核的步骤。先选择有两张非默认清单和一条已删除待办的旧目录，每次指定同一目录和端口。

- 以 `--lang en` 和 `--lang zh` 分别打开 `tui`，在 118×32 伪终端查看只读提示。按 **B**、**Enter** 核对已删除项，按 **r** 后返回。首次两种语言都显示了不可用的待核对和恢复快捷键，详情缺少升级指引。另用模型复现保护期间确认旧草稿仍可能派发命令。修复后列表与详情保留升级提示，不再显示这些动作，保护期间无新增操作。显式转换后，清单无默认项时按 **Tab** 选择，再按 **B**、**d** 查看提交历史和已删除项。首次驱动误以为多清单会自动选中，修正选择后两种语言均通过。
- 离线 Playwright CLI 0.1.27 驱动 Chromium，英文 1120×800、中文 390×800。打开本机 Web，选择原清单，检查只读提示、隐藏新增入口和已删除详情。试用完成、编辑、删除、同步和新增快捷键，合计没有发写请求。转换后两种语言分别新增一条，核对历史、已删除项和恢复入口。刷新后两条仍可见，业务日志增加 2 行。此处未验证多设备浏览器重启与所有提交恢复分支。

### 本轮文件绑定

候选 `v0.2.0-rc.1`，基线 `f1159d92a1a966e49c6cc3466f90d121c75aa6b3`，未提交工作树，提交时间 `2026-12-31T14:34:12+08:00`。沿用上文构建参数。脚本单列，不作为发布附件。本轮重建后核验三平台文件清单和本机程序。此前字节记录仅作历史参考。

| 文件 | 字节数 | SHA-256 |
| --- | ---: | --- |
| `checksums.txt` | 257 | `cbf932402dcbcf673e002b459ee6897c3573c38fa8bf68ca09bc6eda2aaf975b` |
| `install.sh` | 8516 | `ce47e7e9308b6b9f93d43d39a25207fbcad5b3bf421394dd278bad79dbcf6c20` |
| `tsdo-linux-x86_64` | 26071200 | `2d2be45db6e95db4ab10e538544ab9e9d1fb26e753bce26beb8d435e81b0bab5` |
| `tsdo-macos-arm64` | 24116194 | `b8dea87a04b45f589b5ba00e4ad679260847866d3485344e126d059adf9e8bff` |
| `tsdo-windows-x86_64.exe` | 26205184 | `3eccd001b4dccc87075c6a9a527e595f40640877501292d73743bcde2dab41ac` |

### 本轮门禁与未验项

`TestTailcatRemoveIdleAndRedial` 在核验后拨号失败时只报告阶段、错误类别和耗时。未改变连接逻辑、凭据、等待时限或重试次数。定向竞态连续 10 次通过，仍未查明上轮偶发失败的原因。候选与安装测试 13 项、五包定向竞态 133 项、Web 16 项通过。

`make check` 通过。依次执行以下四套回归，每套 19 个有测试的包、1,009 项测试和子测试通过，另有 8 包无测试。耗时约 207、206、241、233 秒。未见数据竞争。全仓回归没有设置候选目录，因此各跳过 TestReleaseCandidate，已按上文命令另跑。旧标签演练需要单独执行。

```sh
unset TSDO_TEST_CANDIDATE
go test -json -count=1 -timeout=480s ./...
go test -json -count=1 -tags lite -timeout=480s ./...
go test -json -count=1 -race -timeout=600s ./...
go test -json -count=1 -race -tags lite -timeout=600s ./...
```

两种常规标签及加上 `s50 s15 s30 s39 s49 s39switch` 的两套 vet、模块核验、整理差异、格式、脚本语法、ShellCheck 0.12.0 和差异检查均通过。Linux 与 Windows amd64 各交叉编译 cmd、tui、netx、test 四个测试程序，未运行。macOS 的 S50 沙箱测试不在这四个外平台程序里。临时构建不作为发布凭据，最终候选仍须绑定干净提交和实际文件，核查原始发布程序及全部未测分支。未更新原验收状态。

<a id="s50-clients"></a>
## 候选三端交错与写入中断

2027-01-01，macOS arm64。使用 Go 1.27.5、Node 26.15.0、系统 Python 3、Playwright Core 1.66.1 及其本机 Chromium。只在本次专用目录使用合成数据、真实磁盘、回环服务和隔离浏览器配置。CLI、TUI 和 Web 后台运行下表中的 macOS 程序。测试进程有竞态检测，候选程序按发布参数构建。未取得当年的原始发布附件或正式受验提交，S50 仍待验。

### 本机复现命令

使用普通用户和全新的临时目录。需要 macOS arm64 的 `sandbox-exec`、支持 `Promise.withResolvers` 的 Node、Python 3 以及已经安装且版本匹配的 Playwright Core 与 Chromium。默认由 Node 解析 `playwright-core`。如果使用单独的离线安装，请把 `TSDO_PLAYWRIGHT_CORE` 设为该包的绝对路径。浏览器缓存默认在 `$HOME/Library/Caches/ms-playwright`，可显式设置 `PLAYWRIGHT_BROWSERS_PATH`。脚本不下载安装软件。启动参数及错误报告仅用临时夹具和阶段名。

```sh
export GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local GOWORK=off
root="$(mktemp -d)"
export DIST="$root/rc" TSDO_TEST_CANDIDATE="$root/rc"
export TSDO_STATE_DIR="$root/state" TSDO_REMINDER_DIR="$root/client"
make release-local verify-local
(cd "$DIST" && shasum -a 256 -c checksums.txt)
sh test/testdata/s50clients.sh
sh test/testdata/s50.sh
go test -race -count=1 -run '^Test(ReleaseCandidate|Installer)' ./test
unset TSDO_TEST_CANDIDATE
go test -race -count=1 -run '^Test(Submission|TwoWindows|CleanBefore|OfflineHistory|OfflineDevices|LocalBusiness|Uninstall|ResetSubmissions)' ./internal/reminder ./internal/apiclient ./internal/tui ./internal/api ./cmd ./internal/proc
```

[客户端入口](../../../test/testdata/s50clients.sh)先复核候选，再跑 [Go 联测](../../../test/s50_clients_darwin_test.go)、[伪终端驱动](../../../test/testdata/s50tty.py)和[浏览器驱动](../../../test/testdata/s50web.cjs)。每个场景分别执行 en 与 zh。种子通过独立的本机 API 创建 Inbox、已删除待办和一笔第 1 版的整笔未执行记录。仅在夹具内存中观察未来时钟，系统时钟未动。候选从相同目录重开。服务器和原始文件的观察独立于界面提示。

### 同一批文件的正反例

| 入口 | 本机结果 | 证据边界 |
| --- | --- | --- |
| TestS50Shared | CLI 发送时已持久标记可能发出。分别在交付前及成功写入后丢回复。无结果时仍有提醒。CLI 和 140×32 伪终端共享静音及清理，确认期间另一进程清掉原项，旧结束确认不能新建控制结果。停服后可静音及恢复。换端口重开，按原 ID 和代次查到成功，清掉本端残留。TUI 用 Ctrl+F 补原文后明确续办成功 | 回环代理主动断开连接。未模拟真实网络故障或其他操作系统用户 |
| TestS50Browser | 同源双页在真实 IndexedDB 事务中止、准备完成、发送标记完成三个位置交错。中止或先清理时无 POST，标记后须按新状态重新确认。已清理项不能由旧结束按钮重建。成功丢回复后，CLI 可查同一结果，浏览器仍保留自己的静音项。原端口换副本仅能管理本端提醒。换端口和独立浏览器配置初始为空，能精确查证。原配置重启后才在本端对账清理 | 首次提交经页面处理器发送。测试只延迟事务完成通知或截断指定 HTTP，重启用正常关闭的 Chromium 进程。英文 1120×800，中文 390×800 |
| TestS50Browser 的 unresolved、resume、reconcile | 第 1 版未执行的旧查询不能清掉未核实的重试。另页请求结束后丢包，旧页再确认重试被拦。独立配置仍能按原计划授权续办，未继承另一存储的结束动作。原配置重开查到第 2 版已完成才清掉两项动作。TUI 与网页都保留 BOM、CRLF、单个 CR、末尾 LF、显式优先级 0 和等价时区。网页普通换行不符时无发送 | 原始拒绝由夹具本机服务产生。此处的结束请求在到达服务之前被截断。未模拟所有多设备执行顺序 |
| TestS50Interrupted | 服务就绪后把选定夹具日志暂设只读，分别阻止业务行和控制行追加。确认未决意图、原控制前缀和新增业务行数 0 或 1 后强制终止测试后台，再恢复文件权限。重开离网只读，普通启动没有补行。控制行故障时实际检查 CLI、TUI 和网页只读。未进入维护及拒绝确认均不能修复。明确维护恢复只增加一条控制结果，业务字节保持不变。无同行回执时显示恢复后尚未发现，提醒保留到明确结束。有同行回执时查到原成功，无重复待办 | 这是操作系统写入失败后终止进程。没有在内核写入或刷盘期间断电，也没有证明所有物理损坏均可检测 |
| TestS50Limits | CLI 与网页分别通过文件输入验证规范化业务恰好 1 MiB 及多 1 字节。两笔成功的正文逐字相同，超限无提醒、无控制记录。网页首页 20 条、次页 1 条，回首页后另一页新增，旧游标拒绝，刷新后次页 2 条 | 2 MiB 整包、TUI 超大输入以及只改变展示进度的分页反例没有在此项候选交互中全部覆盖 |
| TestS50Uninstall | 已静音且服务查无依据的动作触发独立损失确认，普通 --yes 不代答。目录内有另一个副本时拒绝删除并保持服务运行。仅停服成功，移至并列目录后独立确认删除合成父副本，子副本身份及外部提醒保留。离线清理提醒没有重建已删除副本 | 未操作真实用户数据，未验证 Windows 重解析点、外部用户和不同文件系统 |

### 首次失败及修复

- 旧候选在中英文都接受了已被另一进程清掉的本地记录对应的结束确认，网页同源双页也未拦住旧按钮。客户端现在在保存结束动作的同一事务内核对原绑定、动作标识、基础版本和发送阶段。仅切换静音仍允许操作。按服务端历史明确接手仍可新建本端记录。结束授权覆盖剩余步骤的服务端规则没有改变。
- 终端仅显示最后一个动作且 4 行高仍能确认。现在渲染和确认共用实际布局，必须显示原代次、完整 ID、执行与结束各自状态及损失提示。Web 的模拟存储测试另复现打开请求被阻塞、报告失败后迟到成功仍启动 1 次事务。修复后为 0 次。此项用 Node 控制事件顺序，和 Chromium 的真实事务中止分开记证。
- 伪终端驱动最初未考虑中文「收件箱」，又提前匹配了主屏快捷键提示，已改为核对本地化清单及面板帮助。首次网络隔离规则误拦浏览器回环，已明确放行本机。最初用沙箱从启动时禁止日志写入会提前进入保护，改为确认正常就绪后仅改变本次测试文件权限。没有延长产品时限或调整主机网络。

### 文件绑定与门禁

候选 `v0.2.0-rc.1`，基线 `f1159d92a1a966e49c6cc3466f90d121c75aa6b3`，工作树有未提交改动，采用上文相同构建参数及提交时间。构建前后的文件不能互相代替。最终三平台清单、外置记录和本机程序均已复核。安装脚本及外置记录单列，均不作为附件。

| 文件 | 字节数 | SHA-256 |
| --- | ---: | --- |
| `checksums.txt` | 257 | `78529868b13886b77d6cad2f0c61885524742087b917fbb260cd305ff6249f21` |
| `tsdo-linux-x86_64` | 26075296 | `f9e0c50165d62516396bc0195ad2af05d8ad5dede384aeab29d2f376d6f0c6b4` |
| `tsdo-macos-arm64` | 24116194 | `929b61571f3b7c8ea91420688e97409e045c8b5351aaca3d2af7fe51fd744f39` |
| `tsdo-windows-x86_64.exe` | 26207744 | `59cd44d4d3bab04f95eefb5ff3aa0949c9c700595dd0c5918cade2e441dfb906` |
| `install.sh` | 8516 | `ce47e7e9308b6b9f93d43d39a25207fbcad5b3bf421394dd278bad79dbcf6c20` |
| `<DIST>.candidate.json` | 2719 | `a97a5de69aeb3459c53646f09ad91921d7ed8fc19747ba572a7066d224f06ceb` |

客户端五组共 12 个语言和故障分支通过，旧标签演练同批复跑通过，安装与候选测试 13 项、六包定向竞态 146 项、Web 18 项通过。交接首条命令未匹配 apiclient 测试，已补跑全包及 LocalBusiness。make check、普通及 lite、附加 s50 s15 s30 s39 s49 s39switch 两套 vet、模块验证、tidy -diff、脚本语法及差异检查通过。按上一节四条全仓命令串行复跑，每套 19 个有测试的包，1,011 项测试及子测试通过，8 包无测试。默认、lite、竞态、lite 竞态分别 214、214、237、237 秒。均跳过需要指定目录的 TestReleaseCandidate，已单独运行。Linux 和 Windows amd64 各交叉编译 cmd、internal/reminder、internal/tui、internal/apiclient、test 测试程序，没有在目标平台运行。

本轮只核对上列场景。没有正式受验记录、发布源、真实断电、独立旧网审计或新的真机网络证据。局部结果不能填入 53 条审批文件。

<a id="s50-boundaries"></a>
## 发送、容量、分页与恢复边界

2027-01-01，macOS arm64，Go 1.27.5，Node 26.15.0，系统 Python 3 和本机 Playwright Core 1.66.1 对应的 Chromium。只使用临时目录、合成副本与本机回环。[上轮复现命令](#s50-clients)仍适用，必须换用空目录重建。下表为本次修复后同一批文件的结果。候选由未提交工作树构建，不能用作正式发布依据。

### 本机复现步骤

沿用前节的浏览器前提。先在项目根目录设置独立环境，完成一次构建后让两套脚本和安装检查复用同一批文件。

```sh
root="$(mktemp -d)"
export GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local GOWORK=off
export TSDO_STATE_DIR="$root/state" TSDO_REMINDER_DIR="$root/client"
export DIST="$root/rc" TSDO_TEST_CANDIDATE="$root/rc"
make release-local verify-local
(cd "$DIST" && shasum -a 256 -c checksums.txt)
sh test/testdata/s50clients.sh
sh test/testdata/s50.sh
go test -race -count=1 -run '^Test(ReleaseCandidate|Installer)' ./test
unset TSDO_TEST_CANDIDATE
go test -race -count=1 -run '^Test(StrictBody|NormalizedBusiness|LocalBusiness|Submission|RecoveryControl|MaintenanceBusinessRecovery|InputTUI|TwoWindows|CleanBefore|ResetSubmissions)' ./internal/api ./internal/apiclient ./internal/tui ./internal/reminder ./internal/control ./internal/core ./cmd
```

[客户端脚本](../../../test/testdata/s50clients.sh)调用[原有客户端测试](../../../test/s50_clients_darwin_test.go)和[新增边界测试](../../../test/s50_boundaries_darwin_test.go)。涉及用户界面的分支分别跑英文和中文。整包测试直接请求绑定当前实例的候选 API。语言无关的错误标识与客户端显示分别核对。

| 入口 | 实测结果 | 适用范围 |
| --- | --- | --- |
| TestS50Limits · Q332–333 | 140×32 伪终端先拒绝非法 UTF-8，换用超限 1 字节的备注，显示大小错误。原草稿按 Ctrl+N 改用正好达到上限的文件后可保存。CLI、TUI、网页各写一条，标题和备注逐字一致，超限无新增历史和提醒 | 1,048,576 字节包括业务 JSON 的字段名、引号和标点。输入文件本身小于该值。使用隐式收件箱，避免把显式清单 ID 的开销混入样本 |
| TestS50RequestLimits · Q333 | 普通清单写入、提交、重试、结束依次验证 2,097,153 字节返回 400 并提示 2 MiB，再以相同绑定发送 2,097,152 字节得到原定结果。另测重试整包未超限、业务超限时提示 1 MiB，原提交仍可续办。拒绝前后两份日志字节相同，重启核对成功回执 | 利用合法 JSON 尾部空白只改变整包长度。另有 TestSubmissionOversizeBeforeAcceptance 测未知长度的流式请求 |
| TestS50Send · Q298、Q330 | 两进程分别展示与清理。清理先完成时零写请求。标记先完成时拒绝旧确认，新提示说明清理不能取消请求，清理后原请求仍准确到达一次。准备及标记两处分别强制退出，重开只显示原阶段，查证没有自动重发 | 仅发送进程由当前源码和临时 Go overlay 另编译，用标准输入输出停在 Mark 前后。两次存储事务、跨进程锁及发送路径沿用原代码。清理进程、服务端均为未改的候选。此项不证明原候选发送程序在相同时间点被暂停 |
| TestS50Browser · Q316 | 已打开的网页模拟连接拒绝，保留原发送线索。可在原配置内静音、恢复、单独确认清理，写请求总数保持为最初的一次 | 在浏览器中拦截该页请求，没有切断系统网络。未测从已关闭页面冷启动 |
| TestS50Progress · Q315、Q331 | 21 笔提交中，另一页明确结束最新一笔，从 v1 变为 v2。业务日志、排序、成员与页尾未变。旧游标在网页与 CLI 均被拒绝，首页刷新显示 v2，末页仍是原来的一笔 | 最新结果的记录时间也随之变化。同时间、时间未知和回拨排序仍由 TestSubmissionHistoryProjection 另测 |
| TestS50Interrupted/head · Q155–159、Q170–174、Q281 | 先使业务行落盘而控制追加失败。进入维护后只对该次恢复进程禁止替换核验头，控制行已写入，核验头和意图仍为原待办。此时退出维护及拒绝恢复都不能完成修复。再次授权后核验头更新、意图解除，控制日志和业务日志均未重复追加 | 受阻点在候选维护恢复时。测试文件权限和进程沙箱模拟写入失败，未测真实断电、内核刷盘途中退出或所有控制记录类型 |
| TestS50Retired · Q149、Q253、Q284、Q300 | 262 笔、14 页。仅损坏合成核验头，普通恢复和拒绝换代都不能启用新代次。明确换代后保留首行可证结果 1 笔、可证步骤且整体未知 260 笔。原来仅有控制记录的未执行项落在缺口中，查询返回未知。新代次以同一 ID 独立结束 1 笔。重启后逐页核对，无重复，原身份、业务、旧控制日志及损坏头字节未改。三端均可查证指定旧代次且不能执行 | 两次分页各 262 条，组成不同。单机一个副本的换代，不代表任意规模或整套依据回退可检测 |

### 失败与修复

- 旧版测试候选的英文终端驱动停在 `tty-limits: exact-preview`。模型测试在新增、编辑和新建清单三种状态下都报 `local validation locked draft`。客户端用专门的本地大小错误表示尚未留证或发出写请求。终端保留原绑定与草稿，修改后再次检查目标。服务端回复同文案、目标版本改变时仍不能继承发送资格。
- 首轮流式测试在提交、重试、结束三条路由均报 `missing complete request limit`。HTTP 400 已挡住写入，用户看到的却是输入不匹配。现在两种入口共用限长读取，分别报告业务字段和整包大小。普通结构错误仍使用原错误标识。
- 中文换代测试首次报 `ambiguous generation chosen`。实际 CLI 和网页的占位符为 `ID@代次`，最初断言使用了英文 `ID@generation`。仅修正双语断言后通过。

### 本次候选文件与验证结果

候选 `v0.2.0-rc.1`，基线 `f1159d92a1a966e49c6cc3466f90d121c75aa6b3`，提交时间 `2026-12-31T14:34:12+08:00`。工具记录了未提交标记。构建使用 `CGO_ENABLED=0`、`GOAMD64=v1`、`GOARM64=v8.0`、`-buildvcs=false -trimpath`，链接器使用 `-s -w`，注入平台描述、构建日期和来源仓库。以 [releasecmd](../../../internal/releasecmd/main.go) 和对应外置记录为准。脚本与外置记录单列，不是发布附件。

| 文件 | 字节数 | SHA-256 |
| --- | ---: | --- |
| `checksums.txt` | 257 | `f0490094c48274d28ce5d9d5a53f820bc5cb048a09b024bc91019eab83a7e929` |
| `tsdo-linux-x86_64` | 26075296 | `f9dfb72ab93b4cb704031fb26d989b6cb65efdca133e8365f9b7d889c2daa8a8` |
| `tsdo-macos-arm64` | 24116274 | `8f5560914ae421f1acd2b306ee6fa08779a4d50f19253965dcd3421efaa1fd69` |
| `tsdo-windows-x86_64.exe` | 26207744 | `46cc2d0f1b2e554714e83075d2c2079695e84540b946cdaa68e5537c993802fb` |
| `install.sh` | 8516 | `ce47e7e9308b6b9f93d43d39a25207fbcad5b3bf421394dd278bad79dbcf6c20` |
| `<DIST>.candidate.json` | 2719 | `3ce4cd3bf843c701d3816cf6d122111a844ba323d7d459385cb1af5dc45e9156` |

客户端脚本九组、旧标签演练、候选及安装检查、七包定向竞态均通过。指定同批候选后另跑 `go test -race -count=2 -tags s50 -timeout=480s -run '^TestS50(Send|Progress|RequestLimits|Retired|Limits|Interrupted)$' ./test`，六组连续两轮通过。使用 [Task 7](23-release-candidate-plan.md#task-7--t23-scenario-matrix-documentation-and-final-gates) 的四套全仓命令并加 `-json` 汇总。每套 19 个有测试包，共 1,013 项测试及子测试通过，另有 8 包无测试。默认、lite、默认竞态、lite 竞态分别耗时 209.3、207.3、252.9、238.2 秒。每次跳过需单独指定产物的 TestReleaseCandidate，上方指定候选目录后已独立通过。两套竞态均未报告数据竞争。

`make check` 含 18 项 Web 测试，另跑 lite、`s50 s15 s30 s39 s49 s39switch` 及该组合加 lite 的 vet、模块校验、tidy -diff、脚本语法、ShellCheck 和差异检查，均通过。Linux 和 Windows amd64 分别交叉编译 cmd、api、apiclient、reminder、tui、test 的测试程序，仅实际运行本机程序。

本轮不能证明原始旧版发布附件的行为、真实断电时的持久性、其他用户及文件系统的行为，也没有独立记录全部旧登录文件与旧网络访问尝试。仍缺干净受验提交、正式四附件及独立审阅。S30 和 S39 的真机环境未变化，未重跑。53 条原验收记录保持原状。

<a id="s50-wire"></a>
## 旧版同步处理器、候选换代前后与启动复核

2027-01-01，macOS arm64、Go 1.27.5。测试只使用一次性合成副本。旧标签为本地 v0.1.4 的提交 `6cb6db9f6575f60bc426ed81ad1d11472bc357ec`。新版为本地 v0.2.0-rc.1，基线 `f1159d92a1a966e49c6cc3466f90d121c75aa6b3`，带未提交标记。构建参数同[前轮](#s50-boundaries)。四个文件之外另列脚本和构建记录。当前目录不具备正式审批条件。

### 离线复现

沿用[已安装的 Playwright Core 和 Chromium](#s50-clients) 环境。在项目根目录执行以下命令。旧标签脚本自行核对提交并构建两种旧程序和测试驱动，无需切换工作树。临时状态、安装、登录标记和提醒均独立于日常目录。

```sh
root="$(mktemp -d)"
export GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local GOWORK=off
export TSDO_STATE_DIR="$root/state" TSDO_REMINDER_DIR="$root/client"
export DIST="$root/final" TSDO_TEST_CANDIDATE="$root/final"
make release-local verify-local
(cd "$DIST" && shasum -a 256 -c checksums.txt)
sh test/testdata/s50.sh
sh test/testdata/s50clients.sh
go test -race -count=1 -run '^Test(ReleaseCandidate|Installer)' ./test
unset TSDO_TEST_CANDIDATE
go test -race -count=1 -timeout=240s -run '^Test(Spawn|ClockGuard|Progress|TailcatProgressWhileClockBlocked|SubmissionPermanentRefusal|RecoveryControl|UpdateManaged|SubmissionRefusalWithoutBusinessRows)' ./internal/proc ./internal/core ./internal/sync ./internal/netx ./internal/apiclient ./internal/api ./internal/control ./internal/update
```

### 处理器层与授权传输分别验证

[旧版驱动](../../../test/testdata/s50legacy/sync.go)在离线解出的旧模块内编译，使用原 Core、TailnetMux、LocalMux、同步处理器与 JSON 编解码器。每个请求重开旧目录。旧版只在旧网络的 TailnetMux 注册三个同步入口，本机 API 不提供这些路由。新版监听器先核验 Tailcat 成员及传输资格，再暴露 SyncMux。旧程序没有这套成员协议。两版之间只能在测试进程中核对消息，不能据此直接配对。

[TestS50LegacyWire](../../../internal/sync/legacy_darwin_test.go)通过管道传递真实 HTTP 正文，旧进程禁止网络访问。同步引擎使用独立测试传输。旧 full 和 lite 的观察相同，每条合成操作含 1,000,000 个 ASCII 正文字节。表中长度计入 JSON 封装及旧编码器末尾的换行，排除 HTTP 头和传输分帧。

| 方向 | 第一个正文的字节数 | 第二个正文的字节数 | 结果 |
| --- | ---: | ---: | --- |
| 旧拉取响应 → 新接收端 | 9,001,651 | — | 一次收到 9 条，逐项比较字段、来源与顺序 |
| 旧范围响应 → 新解码器 | 9,001,633 | — | 原样读到 9 条。旧拉取缺少前缀证明，范围补齐在发请求前停止，单独解码没有推进向量 |
| 新推送请求 → 旧处理器 | 8,001,315 | 1,000,278 | 未分批的 9 条被旧版以 400 拒绝，向量未变。实际分 8 条和 1 条写入，旧进程重开后回读 9,001,510 字节，逐条一致 |
| 新拉取响应 | 8,001,650 | 1,000,419 | 原 9 条分 8 条和 1 条，首批截断标志为真，末批为假 |
| 新范围响应 | 8,001,468 | 1,000,236 | 从已收到的最后位置继续，原 9 条内容一致 |

[TestS50LegacySync](../../../test/s50_sync_darwin_test.go)由旧 Core 生成测试历史，第一来源 3 条，其中第 2 条仅备注就有 8 MiB，另一来源有 9 条大操作。显式转换后启动两份未插桩候选。绑定的本机路由不能请求同步，入组前无合并。实际邀请并配对后，首来源只收到第 1 条，未截断保存第 2 条或跳到第 3 条。两端在线，发送端和接收端分别显示推送与拉取方向的 2–3 受阻和大小原因，CLI 的 devices 中英文均可见。另一来源的 9 条及反向 1 条清单操作逐条一致。双方停机、重开、再核对后结果相同。仅本机隔离回环，未运行旧网络，合成大操作未经过旧版普通输入框。

### 故障注入与正反例

- [TestS50TerminalRecovery](../../../test/s50_terminal_darwin_test.go) 在全新日志中分别触发受理前拒绝与先到的结束，按两个时点禁止单个目标的 unlink。第一次是控制行追加后无法将待办核验头替换为稳定头，第二次是稳定头已发布、无法移除意图。真实候选返回 503 和 write_unverified，无终局回执。随后强制停止独立进程。普通重开离网只读，未进入维护、拒绝授权、修复前解除维护均不能更改原结果。明确恢复后只补所缺依据，原行及首行见证字节未改。版本分别为 0 和 1。迟到原请求、重复结束与异摘要均无新增业务或控制行。仅测试系统调用报错后的进程终止，没有测硬件断电。
- [TestS50StartReplacement](../../../test/s50_start_darwin_test.go) 使用一次性服务日志管道作为启动屏障。核验通过后用相同字节的新文件替换路径，移除替换件执行位以防测试意外留下后台。修复前两种语言均报 `launcher reached exec with replacement`。现在打开日志后重新核实运行程序实体，出现对应语言的安装记录核验失败提示，没有生成身份或遗留启动锁。这不能排除外部程序在最后一次检查与系统执行之间替换路径。
- [TestS50Legacy](../../../test/s50_darwin_test.go) 在两种升级路径上分别校准沙箱。读取合成登录文件、查询其元数据、连接自己创建的 tailscaled.sock 在规则外可行，规则内须由系统发出 SIGKILL。候选的转换、只读、离线新增、重启及重配阶段使用相同规则。合成 tsnet 目录的文件读写、非回环 IP 出站及末段名称含 tailscale 的 Unix 套接字出站命中即终止。旧程序仍用原规则禁止读取登录正文和外连，旧版目录初始化会查询 tsnet。未观察真实用户目录、系统服务或外部网络。未独立记录所有系统调用，其他套接字、回环流量归属、其他操作系统仍缺证据。
- [TestProgressEmptyPullBudget](../../../internal/sync/progress_test.go) 新增恰好 8 MiB 和多 1 字节的空拉取页。修复前返回 `over-budget empty pull accepted`，最终写出检查仍能挡住过大消息。预算改用实际 false 标志，消除空页少计 1 字节。

### 试验偏差与限制

旧版记录器不提供可靠的 Content-Length，首轮报 `expected original oversized response`，改为读取完整正文计量。单独构建时直接取带说明的标签日期导致 `unexpected EOF`，用解引用提交取日期后通过，脚本原本已使用该方式。访问对照首次只收到普通权限错误，原因是重复规则。旧版目录准备也会查询元数据。已将新增检查限定在候选程序。nc 的 Unix 套接字零数据探测退出 1，改用本地监听器实际接收并关闭连接。广泛监控全部 Unix 套接字时升级命令也被终止，该结果不能归因于旧网络，现仅对上述目标执行信号检查。首轮脚本另见 `TestS50LegacySync` 接收端 `server did not exit cleanly` 一次，当时没有保留退出类别。加入仅显示退出状态、是否 panic 和源码位置的诊断后，单独三轮竞态通过。未调整停服时限或成功条件，原因仍未查明。

### 本地构建绑定

| 文件 | 字节数 | SHA-256 |
| --- | ---: | --- |
| `checksums.txt` | 257 | `df4ac6e569d935ad67987bd6784223d3fb3d440371a93eb8589f9ef78b345f93` |
| `tsdo-linux-x86_64` | 26075296 | `3a7689dc60289009f351477f15da6153b78f162b73e1d231a187ff766dc3cd51` |
| `tsdo-macos-arm64` | 24116290 | `ba077d2cb1329ef41bfb099b546d060af49bc3d627237e5a591405dc96fb74cd` |
| `tsdo-windows-x86_64.exe` | 26207744 | `1a7bce894bcd3e52c2fc24465e830e5d20250afed419846a1417198788d68a07` |
| `install.sh` | 8516 | `ce47e7e9308b6b9f93d43d39a25207fbcad5b3bf421394dd278bad79dbcf6c20` |
| `<DIST>.candidate.json` | 2719 | `e767c1fc91f3f29ae6a50b9ab1edcf257be13b47283013362db65476c7a36cea` |

### 门禁与仍可复现的失败

两套 S50 脚本从头复跑通过，客户端脚本 11 组。指定同一候选目录的候选与安装检查 13 项、八包定向竞态 101 项通过。旧消息测试另跑两轮 6 项、四组候选联测另跑两轮 28 项通过。make check 含 18 项 Web 测试通过。按 Task 7 四套 go test 命令加 -json 串行汇总，默认、lite、默认竞态、lite 竞态分别约 219.7、207.8、239.0、222.6 秒，每套 19 个有测试包、1,015 项测试及子测试通过，另 8 包无测试。TestReleaseCandidate 在全仓时跳过，指定产物后已单测。未报告数据竞争。lite 及 s50 s15 s30 s39 s49 s39switch 两套附加标签 vet、模块校验、tidy -diff、脚本语法、ShellCheck、差异检查通过。Linux 和 Windows amd64 各交叉编译 cmd、proc、sync、update、netx、test，未运行。四套默认门禁不包含额外的 s50 标签。

**本轮结束时仍有失败，后续见[停服原因与复验](#s50-shutdown)。** 首次整套脚本在接收端报 `server did not exit cleanly`。单独 3 轮、脚本复跑及四组 2 轮均通过。随后单独 12 轮中 9 轮通过、3 轮失败，接收端两次、发送端一次，系统等待状态 256（退出码 1），未见 panic 或 Go 栈。最后增加固定类别诊断，单独再跑 8 轮，5 轮通过、3 轮失败。按失败顺序得到 `exit=1 markers=["shutting down" "context deadline exceeded"]`、`exit=1 markers=["shutting down" "context deadline exceeded"]`、`exit=1 markers=["shutting down" "context deadline exceeded"]`。已观察到超时，尚未证实哪个连接或处理步骤导致超时。未放宽停服时限或重试失败用例来判通过。使用上方同批文件和脚本构建的旧驱动，在脚本的临时目录清理之前设置其 TSDO_S50_LEGACY，执行 `go test -race -tags s50 -count=12 -timeout=480s -run '^TestS50LegacySync$' -v ./test`，追加诊断后用 -count=8、-timeout=360s。独立复现命令见[下节](#s50-shutdown)。前述脚本成功只代表相应运行。S50 仍待验。

<a id="s50-shutdown"></a>
## 本机停服与共用程序的副本转换

2027-01-02，macOS arm64，Go 1.27.5，Node 26.15.0，Playwright Core 1.66.0 与对应 Chromium 160.0.8195.19。仅使用一次性目录、合成历史和本机回环。下面区分修复前候选、诊断程序和修复后的同批候选。所有构建均有未提交改动。S50 待验。

### 复现及原因

1. 从本地 v0.1.4 标签导出原模块。修复前重建的 macOS 程序与[上轮文件](#s50-wire)的 SHA-256 相同。原 TestS50LegacySync 连跑 12 轮，8 轮通过，第 1、10 轮发送端和第 8、11 轮接收端各在停服时报 `exit=1 markers=["shutting down" "context deadline exceeded"]`。当时只有失败行号，无法由此区分首启和重启。
2. 单独编译临时 Go 覆盖层，只统计本机连接状态、启动次数、两端及退出阶段，不输出地址、请求、身份或原始日志。第 4、7 轮发送端及第 10 轮接收端失败，其余 7 轮通过。三次都在**第一次启动后的停服**。开始时各有 1 条 StateNew、0 条 StateActive、1 条 StateIdle。到 3 秒超时时，只有 1 条 StateNew 留下。同步、隧道和过期清理都已先退出。没有根据计数推断具体是哪一个客户端创建了这条连接。覆盖层仅用于定位。
3. [本机最小回归](../../../cmd/server_test.go)用 net.Pipe、真实 serveLocal 和 testing/synctest 将连接停在首次读取、半截请求头或响应写入位置。修复前，空连接、半截请求头以及空连接与可完成响应并存时均报 `shutdown: context deadline exceeded`。响应持续阻塞时仍有空连接未关闭。另在修复前候选上运行 [TestS50LocalShutdown](../../../test/s50_clients_darwin_test.go)，用一次新的绑定请求确认已接入，再分别发送 SIGTERM 或调用中英文 stop。三种情况都得到相同的退出码 1 和超时标记。
4. Go 1.27.5 的 `net/http/server.go` 中，`closeIdleConns` 要等 StateNew 超过 5 秒才会将其当成空闲连接。它可能还没收到任何请求字节，也可能只读到部分首个请求头。[serveLocal](../../../cmd/server.go) 的停服预算是 3 秒。新增 closeUnstartedOnShutdown，在 Shutdown 回调中移交并关闭仍等候首个请求的连接，处理关闭监听器时刚接入的连接。已进入 StateActive 的连接由原生 Shutdown 排空。没有调整正常读写时限、停服时限、客户端对端口和目录锁的复核、同步授权或退出码判断。

### 同一安装下的两份副本

[TestS50LegacySharedProgram](../../../test/s50_shared_program_darwin_test.go) 用旧 Core 生成两个历史来源，各 3 条，两个目录各有两份原始文件。用已校验的本机程序、清单及 register-install 在临时路径建立一份受管理安装。B 先完成转换并提供服务。A 保持旧格式离网只读。用 B 的端口选择 A 时，命令在提示前拒绝。确认期间重开 A 后，旧确认返回 1，新实例继续只读。再次显示提示时用 B 原实例写入一份清单，确认后仅 A 停服并完成转换。A 的端口和目录锁再次核验为已停，B 原实例又写入一份清单。

两个目录重开后原节点、创建时间和历史前缀保持不变。按 A、B 两个来源计数，A 仍为 3、3，B 为 3、5。B 两次新增的名称、顺序以及两个本机提交均可查。程序运行锁在启动前和全部退出后可独占，B 运行期间及 A 转换后尝试独占均返回 EWOULDBLOCK。安装记录字节不变。测试使用本机文件锁，没有下载更新或执行程序替换，Windows 上的行为尚未实测。

### 从空目录复跑

使用[三端脚本所需的离线浏览器环境](#s50-clients)，在仓库根目录串行执行。独立驱动用于重复双端场景，两套脚本各自检查候选。旧程序和驱动都不进入受验附件。

```sh
set -eu
root="$(mktemp -d)"
export GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local GOWORK=off
export TSDO_STATE_DIR="$root/state" TSDO_REMINDER_DIR="$root/client"
export DIST="$root/final" TSDO_TEST_CANDIDATE="$root/final" TSDO_S50_LEGACY="$root"
rev=$(git rev-parse 'v0.1.4^{commit}')
test "$rev" = 6cb6db9f6575f60bc426ed81ad1d11472bc357ec
mkdir "$root/src"
git archive -o "$root/tag.tar" "$rev"
tar -xf "$root/tag.tar" -C "$root/src"
cp -R test/testdata/s50legacy "$root/src/"
(cd "$root/src" && CGO_ENABLED=0 go build -ldflags "-X tsdo/internal/buildinfo.Version=v0.1.4" -o "$root/driver" ./s50legacy)
go test -race -count=100 -timeout=65s -run '^TestLocalShutdown' ./cmd
make release-local verify-local
(cd "$DIST" && shasum -a 256 -c checksums.txt)
go test -race -count=4 -timeout=180s -tags s50 -run '^TestS50LocalShutdown$' ./test
for batch in 1 2; do
  go test -race -tags s50 -count=12 -timeout=480s -run '^TestS50LegacySync$' -v ./test
done
go test -race -tags s50 -count=3 -timeout=150s -run '^TestS50LegacySharedProgram$' ./test
sh test/testdata/s50.sh
sh test/testdata/s50clients.sh
go test -race -count=1 -run '^Test(ReleaseCandidate|Installer)' ./test
unset TSDO_TEST_CANDIDATE TSDO_S50_LEGACY
go test -race -count=1 -timeout=300s -run '^Test(LocalShutdown|StopRequiresConfirmedExit|ReplicaPortReuse|UnverifiedPort|Uninstall|OfflineProtection|Maintenance|TailcatSyncAndRestart|Spawn|ClockGuard|Progress|TailcatProgressWhileClockBlocked|SubmissionPermanentRefusal|RecoveryControl|UpdateManaged|SubmissionRefusalWithoutBusinessRows)' ./cmd ./internal/proc ./internal/core ./internal/sync ./internal/netx ./internal/apiclient ./internal/api ./internal/control ./internal/update
```

### 修复后的文件绑定

候选 `v0.2.0-rc.1`，基线 `f1159d92a1a966e49c6cc3466f90d121c75aa6b3`，Dirty 为 true。沿用[本地构建参数](#s50-boundaries)，通过 release-local、verify-local 及三平台校验。下表前四项是候选目录全部文件，另列安装器及目录外构建记录。

| 文件 | 字节数 | SHA-256 |
| --- | ---: | --- |
| `checksums.txt` | 257 | `2029095c3f3504eae4150793684faf2b5c37416750e8f317bd8d3b6b3c2a1b6b` |
| `tsdo-linux-x86_64` | 26075296 | `5ebf81943e31f50cb845cfad1611a0fb752f26d78fd95dced2309bee7d94d1c5` |
| `tsdo-macos-arm64` | 24116514 | `d1399055e2989f8e33ebd1784db5acdf44b10b8cff3378e789d92627e34d1813` |
| `tsdo-windows-x86_64.exe` | 26210816 | `a6636c7b69d604e38e6b774f338c058da13b45478e849269ff6d359c0a2f64e1` |
| `install.sh` | 8516 | `ce47e7e9308b6b9f93d43d39a25207fbcad5b3bf421394dd278bad79dbcf6c20` |
| `<DIST>.candidate.json` | 2719 | `d0051667de2c03ee840793e48b6196f54bb5e75cf53db4d309b5608e3ae72dc8` |

### 本机实测

- 最小回归和停服期间刚接入的连接各跑 100 轮竞态，全部通过。正常响应完整写出，持续阻塞时仍在虚拟时间第 3 秒返回原超时。未改变宿主时钟。
- TestS50LocalShutdown 四轮，三条真实进程停服路径各通过四次。TestS50LegacySync 在相同候选上连续两组各 12 轮通过，耗时约 84.0 秒、84.1 秒。共 24 轮、96 次候选进程正常退出，每轮都核对两端首启及重启后的名单、受阻范围、历史内容和真实向量。
- TestS50LegacySharedProgram 中英文各 3 轮通过。加入共用安装测试后从头复跑 s50.sh 和 s50clients.sh，分别约 38.0、105.1 秒，后者含 12 组。安装及候选检查 13 项、九包定向竞态 243 项通过。进程外的 Go 测试驱动启用竞态检测，受测候选仍使用上表的普通构建。
- [Task 7 全仓命令](23-release-candidate-plan.md#task-7--t23-scenario-matrix-documentation-and-final-gates)串行执行，go test 另加 -json 汇总。make check 通过，Web 18 项通过。默认、lite、默认竞态、lite 竞态分别约 212.4、210.0、241.5、234.1 秒，每套均为 19 个有测试包、1,021 项测试及子测试通过、8 包无测试，未报告数据竞争。每套仅跳过要求单独指定程序的 TestReleaseCandidate，已在上方的 13 项里执行。全仓不含 s50 标签。
- 普通和 lite 的 vet、两套另加 `s50 s15 s30 s39 s49 s39switch` 的 vet、模块校验、tidy -diff、格式检查、JS 和脚本语法、ShellCheck、actionlint、git diff --check 通过。Linux 与 Windows amd64 各交叉编译 cmd、proc、sync、update、netx 和 test 六个测试程序。未在目标平台运行。
- 首次交叉编译后的额外 verify-local 失败。复现发现临时 sh 函数返回后依然保留 GOOS=windows 和 GOARCH=amd64，使校验工具无法在 Mac 上执行。本机单独复核通过，原文件及外置记录摘要未变。按下列方式隔离后重跑全部交叉编译、原文件复核和独立重建，四个文件与外置记录逐字节相同。下列命令接续本节的临时目录设置。

```sh
(
  for system in linux windows; do
    for pkg in cmd internal/proc internal/sync internal/update internal/netx test; do
      CGO_ENABLED=0 GOARCH=amd64 GOOS="$system" go test -c -o "$root/$system-${pkg##*/}.test" "./$pkg"
    done
  done
)
make verify-local
make release-local verify-local DIST="$root/rebuilt"
for file in checksums.txt tsdo-linux-x86_64 tsdo-macos-arm64 tsdo-windows-x86_64.exe; do
  cmp "$DIST/$file" "$root/rebuilt/$file"
done
cmp "$DIST.candidate.json" "$root/rebuilt.candidate.json"
```

本节没有使用独立旧发布附件、正式受验提交或真实发布源，也没有完成真实断电、完整访问审计及跨平台实机验收。暂存区、原有发布目录和 53 条原验收记录均未改动。

<a id="s50-conversion"></a>
## 首次格式转换中断与原任务续办

2027-01-02，macOS arm64、Go 1.27.5、Node 26.15.0、Playwright Core 1.66.0 和本机匹配的 Chromium。本轮使用独立临时目录、合成历史和本机回环。[旧标签驱动](../../../test/testdata/s50legacy/main.go)在本地 v0.1.4 提交 `6cb6db9f6575f60bc426ed81ad1d11472bc357ec` 的临时归档内编译，调用当时的 Core。旧版生成的两个来源各有一份清单和两条待办，每份副本有两来源各三条原操作。最终复验的转换、诊断、维护、普通启动和首次写入均运行下表的 macOS 候选程序。仅跨版本续办另有独立夹具。竞态检测只用于测试驱动和单独的 Go 回归。

### 可复现的诊断问题

修复前构建的四个文件、安装脚本和外置记录均与[上轮停服修复的绑定](#s50-shutdown)相同。原程序中，离线 doctor 只要看到旧格式身份就打印首次转换指引。正式准备后、替换身份前，另一个诊断同时要求核对阶段并用 `--resume`。中英文 [TestUpgradeFormatDoctor](../../../cmd/upgrade_test.go) 均报 `unexpected first-upgrade advice`。真实程序在 prepared 时报 `doctor offered fresh upgrade during conversion`。

[Inspect](../../../internal/core/check.go) 在检查期间读取仍可核实的阶段。[离线 doctor](../../../cmd/misc.go) 仅在副本确实处于 upgradeRequired 时建议首次转换。中断时返回 2，显示可信阶段和原任务续办提示。无法核实阶段时不猜测。阶段只说明磁盘上已记录的进度，继续执行仍须重新核对历史与全部授权。在线 doctor 仍只报告当前服务可见状态。

第一次修复后，离线 doctor 通过，随后加入的 info 断言在两种语言下都复现 `info gave wrong conversion advice`。当时 info 仍按旧身份提示首次转换。[info](../../../cmd/ops.go) 现先读取转换状态，与 doctor 和升级命令共用 [printConversionPhase](../../../cmd/upgrade.go)。info 提供配置和已记录的阶段，不执行完整业务历史核验。缺件或阶段矛盾时，两条命令都不会建议重新发起首次授权或猜测阶段。

### 实测中断位置

[TestS50LegacyConversion](../../../test/s50_conversion_darwin_test.go) 对每种语言从同一份副本逐步推进。先拒绝把准备目录改名为 upgrade，未形成可续办的授权。重新确认后，利用 sandbox-exec 对当次命令限制一个目标路径。下表的阶段、身份和完成依据均在进程退出后用原目录复核。

| 本次拦截 | 实际阶段 | 身份格式 | conversion.first | complete.json |
| --- | --- | --- | --- | --- |
| 禁止首次替换 phase.json | prepared | 1 | 无 | 无 |
| 禁止创建 conversion.first | sealed | 1 | 无 | 无 |
| 在替换 state.json 时发送 SIGKILL | sealed | 1 | 有 | 无 |
| 禁止切换后替换 phase.json | sealed | 2 | 有 | 无 |
| 禁止创建 complete.json | identity-switched | 2 | 有 | 无 |
| 禁止启用时替换 phase.json | identity-switched | 2 | 有 | 有 |
| 显式续办至完成 | active | 2 | 有 | 有 |

前六行每次都查端口与目录租约，运行离线诊断、普通启动、读取四条原待办、尝试建组和写入、停服及尝试重新发起首次转换。未自动完成或产生写入。按文件名、文件系统身份和内容核对状态、操作、转换与维护资料，不把正常运行锁作为业务数据。每次从同一授权执行 `upgrade-format --resume`。不带 SIGKILL 的注入要求退出码 1 和本语言的错误。身份替换前那次要求系统实际报告 SIGKILL。原节点与创建时间、转换标识、代次、原始历史、初始核验头和本机分界 3 不变。完成后保持停服，显式启动写一条待办，再次续办不打断原服务或重写原件。重开后两个来源分别 4、3 条，只有一笔完成的本机提交。

### 接纳、拒绝与原件复位

- **Q210–219、Q230–237**　TestS50LegacyConversionAdjustment 在 prepared 时通过旧 Core 追加已有远端来源。未进入维护时拒绝接纳。在 active 维护下显示确认期间，由旧驱动再引入一个新来源，原确认失效。之后依次接纳两项远端追加、一条逐字重复、本机一条连续追加。每次都先拒绝普通续办、取消一次接纳、拦截一次 phase.json 替换，并核实无变更。确认成功后本机分界依次为 3、3、4，重复数和新分界在提示中核对。调整链记录原维护和转换标识，不自动升级。封存后再次中断，显式续办至 active，维护仍生效。另行退出维护后没有自动建组，首次写入后旧本机来源到 5、原远端到 4，仍有三个来源及一笔本机提交。
- **Q236–238、Q246–248**　TestS50LegacyConversionSealed 分别在 sealed 尚未写见证和已经写见证时测试本机追加、已有远端追加、新来源、原行完全重复、加空白的等价改写、同内容换文件。前三种用旧版 Core，后三种是文件夹具。TestS50LegacyConversionSwitched 另在身份已换的 sealed、identity-switched 无完成依据及有完成依据时各追加完全重复行。普通启动仍离网只读，进入维护后首次转换、续办、接纳、换代、提交意图恢复及退出维护均被拒绝。每次核对异常材料与旧分界未变。
- **Q214、Q220–223、Q238**　TestS50LegacyConversionLoss 分别替换同内容的旧身份及待切换身份，放入截断授权、其他副本的有效授权，移走阶段记录，截断初始核验头，移走控制日志、切换后的见证，截断正式完成记录。共九类。保留异常件后，只在测试中移回此前单独留存的同一个原始文件。逐项确认原任务可核验，再续办、退出维护并核对全部原历史。未靠重建文件、删尾或回退备份解除保护。
- **Q247 的十种反例**　TestS50LegacyConversionContradictions 在每个合成副本上保留候选自身生成的阶段文件和身份，先完成该任务，再在停服时组合互相矛盾的原文件。prepared 的旧身份有完成记录、新身份有或无完成记录，sealed 的两种身份有完成记录，identity-switched 的旧身份有或无完成记录，active 的旧身份有或无完成记录以及新身份无完成记录，均拒绝。每种语言各十例。没有改写审批内容或重算记录校验值。这些组合是文件夹具，不能由前述中断顺序直接产生。

### 兼容程序续办原副本

[TestS50LegacyCompatibleResume](../../../test/s50_shared_program_darwin_test.go) 在旧标签测试的临时目录，另行用相同工作树和构建参数、不同内嵌版本 `v0.2.0-rc.2` 生成兼容程序。在准备、封存且未换身份、已换身份未写完成记录三个位置，原 rc.1 退出，分别检查 rc.2 的平台、清单、源码基线与能力。登记安装时使用 rc.1 清单会失败，不留下安装目录。换用自身清单登记，拒绝再次发起转换，显式续办后原转换标识、代次、授权、分界、两程序和安装记录均不变。两种语言各三例。只测试同一协议的两个本机构建，没有创建 Git 标签或实际更新安装，不能推出任意未来版本可兼容。

### 中间构建与最终文件绑定

`v0.2.0-rc.1`，基线 `f1159d92a1a966e49c6cc3466f90d121c75aa6b3`，Dirty 为 true。修复 doctor、尚未修复 info 时的中间构建见第一张表。沿用[本地构建参数](#s50-boundaries)。每批前四个文件为对应目录全部内容。安装器与记录单列，未创建审批。

| 文件 | 字节数 | SHA-256 |
| --- | ---: | --- |
| `checksums.txt` | 257 | `ee2c0444f3c94ac8fd959b4cd5226ee4e17ee68bf982bd7e287b23ed824d46c4` |
| `tsdo-linux-x86_64` | 26075296 | `696b8ae13dbc7f0c10a5eb44b43c5537c7023cdd73268d2cd3200b0c77bd0aa6` |
| `tsdo-macos-arm64` | 24116514 | `dd6cf4b7a944a1af92cb3d725d881ca09fd1bab5ee7ceb36e276dc3e00e147bc` |
| `tsdo-windows-x86_64.exe` | 26211328 | `e4c98ce624b8cee39392606cd06b7528cf73ce76afa682eabdb65fbf73ff7cd6` |
| `install.sh` | 8516 | `ce47e7e9308b6b9f93d43d39a25207fbcad5b3bf421394dd278bad79dbcf6c20` |
| `<DIST>.candidate.json` | 2719 | `978351fe0a035c3ca777b4bf1893877b3415c99d3372cf19b296f364f2ef8c6f` |

**最终 rc.1**　在另一个空目录重新构建，已包含 doctor 和 info 修复。

| 文件 | 字节数 | SHA-256 |
| --- | ---: | --- |
| `checksums.txt` | 257 | `b1b35efe6ffdcb582d95a086c391a540b58fed003518e9734c2ce29635ca5f2c` |
| `tsdo-linux-x86_64` | 26075296 | `1ab74a43a3dce9c34e227a30726d1ddda05b7fbb8ff2ab4b48194daed768f581` |
| `tsdo-macos-arm64` | 24116514 | `85f34d9e86d5beaa6ab7460287e807d130599d1902374583836b4a83f79bfcd3` |
| `tsdo-windows-x86_64.exe` | 26211328 | `0bf68fad7850d5c54f0c28b3850b793d594dabcfcce89d0749bd1da8d3475eef` |
| `install.sh` | 8516 | `ce47e7e9308b6b9f93d43d39a25207fbcad5b3bf421394dd278bad79dbcf6c20` |
| `<DIST>.candidate.json` | 2719 | `e58c5248dd148ca2fa041b4131161cfd33381c6da58fa9ccb34924ee4e0e17fd` |

**仅用于续办的同源码 rc.2 夹具**　由 s50.sh 临时构建，以下长度和摘要取自同样参数的独立构建。两个程序目录彼此独立，夹具不在上表受测目录内。

| 文件 | 字节数 | SHA-256 |
| --- | ---: | --- |
| `checksums.txt` | 257 | `38e12269ebd184ac1e4e2c873b9438fdee059ddb4230b191af347bff91629081` |
| `tsdo-linux-x86_64` | 26075296 | `8f5a81ce52dcd38d335e9379fe3b8273cda6edbd1be510867d5c790ed03b38cf` |
| `tsdo-macos-arm64` | 24116514 | `dd3603adac035354ddda1a0b973f95337dd6500b5ff5d81876e598537a8e8e87` |
| `tsdo-windows-x86_64.exe` | 26211328 | `bfd6f1162f3eff35ce2d5afd68502517bfe293fb6a8cb160552dfdf44e4cd275` |
| `install.sh` | 8516 | `ce47e7e9308b6b9f93d43d39a25207fbcad5b3bf421394dd278bad79dbcf6c20` |
| `<DIST>.candidate.json` | 2719 | `e3e09e12a1665fc0bc79483ecf49daa5152a9d5e0cff4245a478a35d6c34b37b` |

### 本轮复现与范围

在仓库根目录，使用本机离线浏览器环境。先按[三端脚本说明](#s50-clients)设置 Playwright Core 路径。脚本会核对旧标签、创建独立归档和临时副本。不要用现有安装执行下述过程。

```sh
set -eu
root="$(mktemp -d)"
export GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local GOWORK=off
export TSDO_STATE_DIR="$root/state" TSDO_REMINDER_DIR="$root/client"
export DIST="$root/verified" TSDO_TEST_CANDIDATE="$root/verified"
make release-local verify-local
(cd "$DIST" && shasum -a 256 -c checksums.txt)
sh test/testdata/s50.sh
go test -race -count=1 -run '^Test(ReleaseCandidate|Installer)' ./test
go test -race -count=1 -timeout=240s -run '^Test(UpgradeFormat|Conversion|Maintenance|DoctorDoesNot|OfflineProtection|ControlRestart|Reset|RecoveryControl|UpdateManaged|Legacy|LocalShutdown|StopRequiresConfirmedExit|ReplicaPortReuse|UnverifiedPort)' ./cmd ./internal/core ./internal/control ./internal/update
go test -race -count=1 -timeout=240s ./internal/opstore ./internal/proc
sh test/testdata/s50clients.sh
unset TSDO_TEST_CANDIDATE
```

**中间构建**　仅修复 doctor 时，定向命令与两套脚本均通过。s50.sh 约 63.0 秒，安装与候选 13 项，六包筛选 189 项，未匹配的 opstore 与 proc 两个完整包另跑 62 项，s50clients.sh 约 98.3 秒。单独的五组首次转换测试用[上轮驱动构建方式](#s50-shutdown)和本轮驱动源码执行 `go test -race -count=1 -tags s50 -timeout=240s -run '^TestS50LegacyConversion' ./test`，耗时 32.302 秒。之后单独追加 TestS50LegacyConversionContradictions 中英文 20 项通过。随后加入 info 断言才暴露第二处提示问题。

[Task 7 全仓命令](23-release-candidate-plan.md#task-7--t23-scenario-matrix-documentation-and-final-gates)均已串行运行，四套测试另加 -json 汇总。make check 约 211.8 秒，Web 18 项通过。默认、lite、默认竞态、lite 竞态分别约 206.9、208.6、242.4、236.4 秒，每套 19 个有测试的包、1,024 项测试及子测试通过、8 个无测试包。每套仅跳过独立指定候选的 TestReleaseCandidate，上述 13 项已包括该项。未报告数据竞争。四套均不含 s50 构建标签。

四套 vet（普通、lite 及两者各加 `s50 s15 s30 s39 s49 s39switch`）、模块校验、tidy -diff、格式、JS、Shell 语法、ShellCheck、actionlint 和 git diff --check 通过。[上轮交叉编译与重建命令](#s50-shutdown)额外加入 internal/core，Linux 和 Windows amd64 各七个测试包仅交叉编译。独立空目录重建后四附件及外置记录逐字节一致。

**最终 rc.1**　上方命令中 s50.sh 约 84.8 秒、安装和候选 13 项、四包定向竞态 190 项、opstore 与 proc 完整包 62 项、s50clients.sh 约 92.7 秒，全部通过。两套脚本均使用最终 rc.1。旧标签脚本含十种矛盾组合与兼容程序续办。

上轮[交接记录第 3 节](../../../HANDOFF.md)另有最终工作树的全仓结果。make check 206.0 秒，Web 18 项通过。普通、lite、普通竞态、lite 竞态分别约 208.2、212.3、244.1、239.2 秒，均通过 19 个测试包的 1,024 项测试及子测试，另 8 包无测试。未报告数据竞争。四套未启用 s50，均仅跳过要求独立目录的 TestReleaseCandidate，上述 13 项包含它。

2027-01-02 接手后，按本节命令在空目录重新构建并核验最终 rc.1，安装与候选检查 13 项通过。四组 vet、模块校验、tidy -diff、格式、JS 与脚本语法、ShellCheck、actionlint 和差异检查通过。按[独立重建命令](#s50-shutdown)加 internal/core，Linux 和 Windows amd64 各七个测试包交叉编译通过，未在目标平台执行。第二份 rc.1 与第一份的四附件和外置记录逐字节一致。另以同样构建命令加 `VERSION=v0.2.0-rc.2` 单独生成兼容夹具。两种版本的四附件、安装器、外置记录的长度和 SHA-256 均与上方相应表格一致。

本节只证明可定位的进程终止、文件操作失败和所列夹具。未模拟真实断电、整批原件回退、跨平台实机恢复或完整访问审计。没有独立旧发布附件、干净受验提交或真实发布源。S50 仍待验，保留 53 条原结论。

<a id="s50-managed"></a>
## 受管理安装、原件续办与清理（Q341–344）

本节记录交接时的程序。当前源码重建请对照[空白修正后的独立绑定](#s50-managed-recheck)。

2027-01-02，macOS arm64，Go 1.27.5、Node 26.15.0、Playwright Core 1.66.1 和本机匹配的 Chromium。以下结果来自[本批运行记录](../../../HANDOFF.md#t23-managed-run)。候选为 `v0.2.0-rc.1`，更新目标 `v0.2.0-rc.2` 是同源码、同能力的兼容夹具。两者均在未提交工作树上构建。此次在临时目录**实际替换了共用的 macOS 程序**。在这两组安装测试中，旧标签驱动只生成合成历史。旧 full、lite 的迁移路径另见[旧标签演练](#s50-local)。

[测试驱动](../../../test/s50_update_darwin_test.go#L33)仅为准备更新和显式重取提供封闭的发布响应，记录请求次序。实例探测和停服走真实回环。候选 CLI 在禁止外连的沙箱中检查换源提示、续办与文件操作。`--refetch` 的成功路径由驱动调用 `update.Run`，不代表 CLI 访问过线上仓库。

### 正反例与观察

| 题号 | 入口 | 实际观察 |
| --- | --- | --- |
| Q341 仅检查 | [TestUpdateMetadata](../../../internal/update/manifest_test.go#L41)、[TestUpdateCommand](../../../cmd/update_test.go#L19)、[TestS50ManagedReplacement](../../../test/s50_update_darwin_test.go#L144) | 合格查询只取一次元数据，按方向报告版本，中英文均提示尚未验包。拒绝错标签、草稿、预发布标志不符、附件缺失、重复、额外附件或错误地址。未受管理目录没有新增文件或锁，已有安装记录不变。真正安装再取元数据、清单和本平台程序。请求 rc.2 却收到彼此匹配的 rc.1 清单和程序时，内嵌版本不符，A 仍能写入。 |
| Q342 换源 | [TestUpdateManaged](../../../internal/update/installation_test.go#L51)、TestS50ManagedReplacement | 默认使用记录中的仓库。改源时先显示新旧仓库，拒绝后零次发布请求，`--force` 不能代答。仅检查的同意不延续到安装。中断时 `Current` 保留原来源，`Pending.Next` 绑定已确认的新来源和标签。续办忽略后来改变的环境值，核实新程序并写成当前记录后才完成换源。 |
| Q343 兼容能力与共用程序 | [TestCapabilityFloor](../../../internal/candidate/candidate_test.go#L21)、`TestUpdateManaged/capability`、TestS50ManagedReplacement | 合成描述符缺必要能力或有重复项时拒绝。合成当前程序多声明 `conversion2`，目标不支持，未进入停服回调，记录不变。实际两版能力相同。A 已停、B 仍运行时不能独占替换，旧程序字节不变，B 仍能写。停 B 后用 B 的目录也不能续办 A 的任务。 |
| Q344 离线续办 | [TestS50ManagedOriginal](../../../test/s50_update_darwin_test.go#L266)、[TestUpdateManagedSavedOwnership](../../../internal/update/installation_test.go#L289) | 接管时在记录、锁和专用副本一起发布后中断。默认先在本机核对文件身份、清单和程序。替换前、停服前及清理时均拒绝把同字节的其他文件当作本次专用副本。已安装程序改变也不能继续清理。 |

**Q344 的四种原件状态**　`TestS50ManagedOriginal` 的 `en`、`zh` 各跑四个分支。用当前 rc.1 程序作为 `--original` 均不能完成 rc.2 任务，程序与原记录保持不变。

| 子测试 | 拒绝或保留 | 后续结果 |
| --- | --- | --- |
| `missing` | 专用副本缺失，默认提示提供原件。重取时仅改清单中另一平台的摘要，取完元数据、清单即拒绝，未请求程序 | 显式 `--original` 指定匹配的 rc.2 文件后完成，用户文件保持原字节 |
| `damaged` | 本次专用副本原地损坏，保留损坏内容 | 指定匹配原件后安装已完成，命令以非零状态报告残留。损坏件保留供核对，记录不再有待续办的安装任务或清理标记 |
| `substituted` | 原路径换成同字节的新文件，提示无法核实安装记录。即使提供正确原件也拒绝，显式重取零请求 | 保留替换件、安装任务记录和原程序，服务仍停。此分支未完成安装 |
| `refetch` | 缺件后显式重取，清单相同但返回 rc.1 字节时拒绝，记录和程序不变 | 仅向任务记录的来源和标签取回原清单与正确程序后完成。另设来源未生效，用户原件未改 |

三个完成分支均复核 `Pending`、`Cleanup`、`SavedID` 已清空，当前来源与标签正确。重开 rc.2 后，节点号、创建时间和两份旧操作日志字节均保留。

**Q344 的四处中断**　[interruptInstall](../../../test/s50_update_darwin_test.go#L111) 对每次 `update --resume` 限制一个路径的删除或替换。`TestS50ManagedReplacement` 的中英文分支都按下列顺序执行，受阻时均返回 1，并复核已停服。

| 阻止的操作 | 在磁盘上观察到的状态 | 下一次显式续办 |
| --- | --- | --- |
| 替换程序 | 程序仍为 rc.1，原安装任务未动 | 仍按原任务安装 |
| 替换安装记录 | 程序已为 rc.2，原安装任务仍在，不能启动服务 | 复核已换好的程序，沿用同一文件，不再次替换 |
| 删除专用副本 | 当前记录已是新来源、rc.2，安装任务已完成，清理标记仍绑定原专用副本 | 将原件移开并在原路径放入同内容新文件，清理拒绝，文件和标记不变 |
| 专用副本已删除，清除标记时替换记录 | 测试先移走替换件、放回同一原文件。删除原文件成功，记录仍带清理标记 | 再次续办仅清标记，无须原件或下载。其后无任务可续办 |

前两处均核对 `Unfinished installation`／“安装尚未完成”，后两处核对 `Installation complete`／“安装已完成”的残留提示。最后成功仅报告 `Installation cleanup complete`／“已完成安装清理”和原目标版本。核对已安装程序的文件身份未变，程序和另存的用户文件字节未变。两份副本重开后各保留原节点、创建时间、原日志前缀。各自本机来源有 5 条操作和 2 笔本机提交。A 的最后两条为 `before`、`after`，B 的为 `during`、`after`。

**修复前的反例**　[上一轮故障记录](../../../HANDOFF.md#t23-previous-gates)中，`TestUpdateManagedSavedOwnership` 的 `pending`、`during-stop`、`cleanup`、`changed-program` 曾报 `removed saved file after ownership changed`。另在候选中英文续办时复现 `cleanup reported a new installation`。现在[写入专用副本时记录文件身份](../../../internal/update/installation.go#L259)，[清理前核对安装与归属](../../../internal/update/installation.go#L393)，[仅清理成功时单独提示](../../../cmd/update.go#L94)。这两次失败发生在本节的程序构建之前。

### 本批文件绑定

基线 `f1159d92a1a966e49c6cc3466f90d121c75aa6b3`，提交时间 `2026-12-31T14:34:12+08:00`，两版 `Dirty=true`。采用 [releasecmd](../../../internal/releasecmd/main.go#L90) 与 [Makefile](../../../Makefile) 默认仓库，`CGO_ENABLED=0`、`GOAMD64=v1`、`GOARM64=v8.0`、`-trimpath -buildvcs=false`、链接参数 `-s -w`，注入描述符、提交时间和仓库。每版仅有三平台程序和 `checksums.txt` 四附件。两版各独立构建两次，同版四附件和外置记录逐字节相同。与[首次转换批次](#s50-conversion)相比，只有共用安装脚本相同。

| 构建 | 文件 | 字节 | SHA-256 |
| --- | --- | ---: | --- |
| rc.1 | `checksums.txt` | 257 | `43c6797a84bb34aabd146b54dbadd7d72b622aa87621d51298d06e620d5359a0` |
| rc.2 | `checksums.txt` | 257 | `dcba597387e81ad7399d89f5a7edfb86380c9bac6113d7658d0092ae89bd405b` |
| rc.1 | `tsdo-linux-x86_64` | 26079392 | `757185eef0d7e9aee5cd4b685f33809a247b067138b487b7e62e8c26dfea6315` |
| rc.2 | `tsdo-linux-x86_64` | 26079392 | `79b187f4de5f879ea61010e3c61d906586cd312837d2998381df0331b5abab92` |
| rc.1 | `tsdo-macos-arm64` | 24133058 | `853d0bc6e0fec5e7cc269cbadb39161e1b976a9aee7191d94ff1a3da3df0cf87` |
| rc.2 | `tsdo-macos-arm64` | 24133058 | `426b140d042f0225e4d510705ac5734a1a69fecbda4df4c3e9de54b22a7dc405` |
| rc.1 | `tsdo-windows-x86_64.exe` | 26213888 | `0cb9e219e0946098362db4fa559d870f034ac2e785758886802bdae1742bc47e` |
| rc.2 | `tsdo-windows-x86_64.exe` | 26213888 | `cafc5db7e590e2848ccdcd05143df2687ca7d118eb0ea3ef9077c46f334e76b8` |
| 共用 | `install.sh` | 8516 | `ce47e7e9308b6b9f93d43d39a25207fbcad5b3bf421394dd278bad79dbcf6c20` |
| rc.1 | `<DIST>.candidate.json` | 2719 | `b3dfe1a474a76f40b7b46a0165f35ecbdc996da6645d6e420517f04eb3bb7445` |
| rc.2 | `<DIST>.candidate.json` | 2719 | `79d35c5cdb6a4c865770fb03ed896aa25f1ad420cec6b0b31e387ecb8aa4a870` |

### 离线复现与通过清单

在仓库根目录使用普通用户、全新的临时目录、已缓存的离线依赖、macOS arm64 的 `sandbox-exec` 和[本机浏览器环境](#s50-clients)。先不指定候选运行四套和扩展组。以下为按本批参数整理的复现命令。汇总 `go test -json` 时只取 `Action`、`Package` 与 `Test`，跳过不含测试名的包事件，顶层清单排除测试名中含 `/` 的子测试。不保存原始请求或日志。

```sh
set -eu
root="$(mktemp -d)"
export GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local GOWORK=off
export TSDO_STATE_DIR="$root/state" TSDO_REMINDER_DIR="$root/client"
unset TSDO_TEST_CANDIDATE TSDO_S50_LEGACY
go test -json -count=1 -timeout=480s ./...
go test -json -count=1 -tags lite -timeout=480s ./...
go test -json -count=1 -race -timeout=600s ./...
go test -json -count=1 -race -tags lite -timeout=600s ./...
go test -json -count=1 -race -timeout=600s -tags 's15 s30 s39 s49' -run '^Test(S15|S30|S39|S49)' ./cmd ./internal/netx
go test -json -count=1 -timeout=600s -tags 'lite s15 s30 s39 s49' -run '^Test(S15|S30|S39|S49)' ./cmd ./internal/netx
go test -json -count=1 -race -timeout=720s -tags s39switch -run '^TestS39Switch$' ./test
```

继续使用同一个临时根目录。单跑受管理安装时，`driver` 与 `successor/` 必须在 `TSDO_S50_LEGACY` 下并列。[旧标签脚本](../../../test/testdata/s50.sh)会另建自己的驱动和 rc.2，两个脚本都指向下列 rc.1。

```sh
for target in rc.1 rc.2; do
  case "$target" in
    rc.1) first="$root/candidate" ;;
    rc.2) first="$root/successor" ;;
  esac
  second="$root/rebuild-$target"
  for dest in "$first" "$second"; do
    make -s release-local verify-local DIST="$dest" VERSION="v0.2.0-$target"
    (cd "$dest" && shasum -a 256 -c checksums.txt)
  done
  for file in checksums.txt tsdo-linux-x86_64 tsdo-macos-arm64 tsdo-windows-x86_64.exe; do
    cmp "$first/$file" "$second/$file"
  done
  cmp "$first.candidate.json" "$second.candidate.json"
done
export TSDO_TEST_CANDIDATE="$root/candidate" TSDO_S50_LEGACY="$root"
rev=$(git rev-parse 'v0.1.4^{commit}')
test "$rev" = 6cb6db9f6575f60bc426ed81ad1d11472bc357ec
mkdir "$root/src"
git archive -o "$root/tag.tar" "$rev"
tar -xf "$root/tag.tar" -C "$root/src"
cp -R test/testdata/s50legacy "$root/src/"
(cd "$root/src" && CGO_ENABLED=0 go build -ldflags "-X tsdo/internal/buildinfo.Version=v0.1.4" -o "$root/driver" ./s50legacy)
go test -json -race -count=1 -run '^Test(ReleaseCandidate|Installer)' ./test
go test -json -race -tags s50 -count=1 -timeout=210s -run '^TestS50Managed' ./test
sh test/testdata/s50.sh
sh test/testdata/s50clients.sh
```

| 运行组 | 本批实际结果 |
| --- | --- |
| 四套全仓 | 默认、lite、竞态、lite 竞态依次 208.8、212.2、232.9、229.0 秒。每套 19 个有测试的包，8 包无测试，1,031 项测试及子测试通过。四套顶层名单逐项一致，均运行 377 项、通过 376 项，仅跳过 `tsdo/test` 的 `TestReleaseCandidate` |
| 扩展 | 竞态 67.1 秒、lite 55.6 秒，各 2 包、35 项测试及子测试，顶层 15 项全部通过且名单一致。另跑 `TestS39Switch` 45.5 秒通过，受控回环中继发出 24 个包 |
| 指定 rc.1 | 安装与候选检查 7.9 秒、13 项通过，含 [TestReleaseCandidate](../../../test/release_candidate_test.go#L27)。逐一核对三平台程序和清单，仅实际执行 macOS 程序 |
| 受管理安装 | 补断言前 19.6 秒、10 项通过。增加显式重取和删除后清理中断断言后 26.5 秒、12 项通过，无跳过。后者为 2 项顶层加 10 个中英文子测试 |
| 两套脚本 | 追加断言后 `s50.sh` 135.1 秒（旧同步 10.637 秒、候选联测 109.758 秒），[s50clients.sh](../../../test/testdata/s50clients.sh) 102.0 秒（测试包 100.296 秒），均退出 0 |

四套和扩展组早于新增的 `s50` 专项断言，均未启用该标签。竞态检测用于 Go 测试进程，候选按发布参数构建。以包路径、制表符、顶层名称、LF 逐行按 UTF-8 字节排序，四套通过清单 SHA-256 为 `d04820247f7e0b04a9218968e3d81845dd7f00ed650752c7ed394beff1c812e2`。详见[运行、通过、跳过摘要与分包清单](../../../HANDOFF.md#t23-passed-tests)及[逐场景映射](23-scenario-matrix.md#scenario-tests)。

**未测范围**　未使用独立旧版发布程序、真实发布源、干净受验提交及其正式四附件。未取得完整访问审计、真实断电、Windows 等外平台运行与锁行为、不同实际发行版能力缩减、全部场景三端双语和独立审阅证据。本批没有重做真机网络验收。S50 待验，53 条原结论不变。


<a id="s50-managed-recheck"></a>
## 受管理安装补核与内嵌网页空白修正

2027-01-02，沿用[受管理安装批次](#s50-managed)的基线、默认仓库、工具版本、旧标签驱动和隔离要求。先在新的两个空目录重建修正前的 rc.1 和 rc.2，各自四附件、安装器与外置记录的长度和 SHA-256 均与前节吻合。前节的四套全仓、扩展标签和两套脚本结果只归属于修正前的工作树。

`git diff --no-index --check` 发现未跟踪的 [submission.js](../../../internal/api/web/submission.js) 文件末尾多一个空行。仅去掉最后一个 LF，保留文件结尾换行。文件从 7,955 字节（`c3d540974bc8d259518d0f8bfce0aa3eb1dc783782abb4e574bbb6b3581f7a59`）变为 7,954 字节（`16ed7ad4436388f8243d7618d7fb7f086fa5961c9104b70ba783395d8a3c7d0b`）。[Go 内嵌文件](../../../internal/api/api.go#L21)随程序构建，故两个版本的平台程序、清单与外置记录的摘要均改变。两个版本各在独立空目录构建两次，同版四附件及外置记录逐字节一致。与上一批对照，构建参数、来源、基线、`Dirty=true` 和脚本均未变。

### 修正后文件绑定

| 构建 | 文件 | 字节 | SHA-256 |
| --- | --- | ---: | --- |
| rc.1 | `checksums.txt` | 257 | `f3f657ff1b968661b80a30c5853eecbd754f0a66ccb769ca059f0aa392cec6a6` |
| rc.1 | `tsdo-linux-x86_64` | 26079392 | `d6bb695d6a54da1d97470ec4a4302d6ae8d2936144f951007852b6d422e1c33e` |
| rc.1 | `tsdo-macos-arm64` | 24133058 | `67e067214c006a81ebaeadea9936c9ae23970c2e9a2d7cc0a5b4d9f4f24d2ff3` |
| rc.1 | `tsdo-windows-x86_64.exe` | 26213888 | `2c6c71fd7466c15fd0914498c9bf92c4a28286afc672e64a9e46e5fe6a878bc4` |
| rc.1 | `<DIST>.candidate.json` | 2719 | `7eff56a4e8c5f4ceb7220df1e953fecd06e793d3338f05e22af1c9a5bcc2f646` |
| rc.2 | `checksums.txt` | 257 | `1b82b2b4a55fb058dbfc7ac404a81f7eaafb4ca6e4875ad58c549b028e503829` |
| rc.2 | `tsdo-linux-x86_64` | 26079392 | `3b6be120e09b3a2e2dc5fda6f278f57d35e8f8ec3fbbdf4803b01e5c3a9f6187` |
| rc.2 | `tsdo-macos-arm64` | 24133058 | `e4f348775d1c2ce6a46818650f991349b5e5446954725b951f8b1ba5577bfda5` |
| rc.2 | `tsdo-windows-x86_64.exe` | 26213888 | `38197e98b41848151a76b484ce1f716c85138b5bad4c2f9696a69d7e2e37f63b` |
| rc.2 | `<DIST>.candidate.json` | 2719 | `a57064a93db610b0152b9e1ef963d4781d9911fa27cf48c480836a701a674e4e` |
| 共用 | `install.sh` | 8516 | `ce47e7e9308b6b9f93d43d39a25207fbcad5b3bf421394dd278bad79dbcf6c20` |

### 修正后定向复验

使用[前节](#s50-managed)首段命令中的临时目录和离线环境设置，再从 `for target in rc.1 rc.2` 开始执行到 `^TestS50Managed` 定向测试为止。其余回归如下。`TSDO_PLAYWRIGHT_CORE` 指向已安装的 Playwright Core 1.66.1 包的绝对路径，`PLAYWRIGHT_BROWSERS_PATH` 指向其匹配的 Chromium 缓存。旧版两程序及 lite 驱动在临时归档内编译。

```sh
node --test --test-concurrency=1 internal/api/web/*.test.js
go test -json -race -count=1 -timeout=240s -run '^Test(Update|CapabilityFloor|Manifest)' ./internal/update ./internal/candidate ./cmd
date_of_tag=$(git show -s --format=%cI "$rev")
(
  cd "$root/src"
  export CGO_ENABLED=0
  make -s build-all DIST="$root" VERSION=v0.1.4 COMMIT="$rev" DATE="$date_of_tag"
  go build -tags lite -ldflags "-X tsdo/internal/buildinfo.Version=v0.1.4" -o "$root/driver-lite" ./s50legacy
)
go test -json -race -count=1 -timeout=240s -tags s50 -run '^TestS50Legacy$' ./test
go test -json -race -count=1 -timeout=240s ./internal/api
go test -json -race -count=1 -timeout=360s -tags s50 -run '^TestS50(Browser|Interrupted|Limits|Progress|Retired)$' ./test
```

| 运行范围 | 顶层通过 | 含子测试通过 | 复核结果 |
| --- | ---: | ---: | --- |
| 指定 rc.1 的候选和安装器 | 4 | 13 | 10.3 秒，含三平台程序核验和本机安装 |
| TestS50ManagedReplacement、TestS50ManagedOriginal | 2 | 12 | 30.3 秒，中英文各一次共用程序替换和四种专用副本状态，均符合[前节断言](#s50-managed) |
| 更新器、能力及 CLI | 8 | 53 | 8.6 秒，含仅检查、来源、合成能力缩减和清理归属 |
| TestS50Legacy | 1 | 1 | 13.6 秒，本地标签 full 原地升级与 lite 手动重装，沿原目录转换、配对和重启 |
| internal/api | 41 | 135 | 17.5 秒，完整包竞态 |
| 五组涉及内嵌网页的联测 | 5 | 19 | 92.8 秒，两种语言验证浏览器存储、写入中断、输入边界、历史变化和旧代次 |

六条 Go 命令均退出 0，无跳过和竞态报告。另有 Node 18 项通过。未重跑四套全仓、扩展测试组或两套完整脚本。此处复验只对应修正后的文件和列明的测试。原有实机与正式发布验收缺口不变，S50 仍待验。

<a id="t23-materials-before-merge"></a>
## Task 7 合并前材料盘点（历史，2027-01-02）

本节中的 HEAD 和工作树指合并前的 `f1159d9` 与当时的本地改动。当前进度见[合并后记录](#t23-materials)。

**S50 待验。** 已核对旧版源码出处和两份安装脚本的实际字节。旧 full 和旧 lite 的发布原件均未提供，当前 HEAD 不符合受验源码要求。新版正式附件 **0/4 可核验**，缺同批外置候选记录。按[正式文件要求](#后续正式验收所需文件)停在材料核对，未执行升级、重建或重复前轮测试。

**范围**　核查本仓库的工作树文件名、文件类型和大小（含忽略项），以及本地分支、标签和下列源码。按[交接约束](../../../HANDOFF.md#next-t23)排除已有的根目录 `dist/`、运行数据、浏览器记录及仓库外路径，未访问远端。

本次未另行指定材料目录，`DIST`、`TSDO_TEST_CANDIDATE`、`TSDO_S50_LEGACY` 均未设置。范围内 316 个普通文件中，发布文件名仅匹配根目录 `install.sh`。未见压缩包、JSON 文件或大小达到 1 MiB 的文件。下表“缺失”限于本次提供的材料。“—”表示无实物可测，不能据此判断摘要是否相符。

### 旧版来源与两条升级路径

| 材料 | 结论 | 核对依据与待补项 |
| --- | --- | --- |
| `v0.1.4` 本地源码 | 可核验 | 附注标签对象 `3f0d61c23ec8e4bdd3950de12d4fde4466ca8a2a`，解引用提交 `6cb6db9f6575f60bc426ed81ad1d11472bc357ec`，与[旧标签驱动](../../../test/testdata/s50.sh#L11)一致。标签对象与源码提交均不能证明发布程序的字节。 |
| 旧 full 发布原件 | 缺失 | 原地升级需原发布程序、平台、来源及同版校验依据。旧 full 与新版同名，按版本分目录保管。 |
| 旧 lite 发布原件 | 缺失 | 手动重装需独立的旧 lite 原程序及同版校验依据。新 full 安装在独立位置，沿用原数据目录和端口，不能改名充当 lite。 |
| 旧版 `checksums.txt` 与发布来源证明 | 缺失 | 清单长度和 SHA-256 均未知。需将两种原件的文件名与摘要独立追溯到该次发布。旧更新器在清单不可用或缺条目时可跳过校验，成功退出无法补足证据。 |

下列名称来自 `v0.1.4:.github/workflows/release.yml` 第 48–52、69–86、105–116 行及 `v0.1.4:internal/update/update.go` 第 164–180、214–242 行。按实际受验平台分别收取两种旧版原件。表内数值列依次为实测字节数和 SHA-256。

| 平台 | 旧 full | 字节 / SHA-256 | 旧 lite | 字节 / SHA-256 |
| --- | --- | --- | --- | --- |
| Linux amd64 | `tsdo-linux-x86_64` | — / — | `tsdo-linux-x86_64-lite` | — / — |
| macOS arm64 | `tsdo-macos-arm64` | — / — | `tsdo-macos-arm64-lite` | — / — |
| Windows amd64 | `tsdo-windows-x86_64.exe` | — / — | `tsdo-windows-x86_64-lite.exe` | — / — |

[此前的旧标签演练](#s50-local)使用[临时编译的两版程序和独立驱动](../../../test/testdata/s50.sh#L21)。旧发布工作流注入构建当时的时间，演练使用提交时间。源码标签、临时程序和封闭发布响应不能替代当年附件及其校验依据。

### 受验源码与固定安装脚本

| 材料 | 结论 | 本地依据 |
| --- | --- | --- |
| 目标版本配置 | 可核验 | [工作树默认值](../../../Makefile#L3)与[候选测试](../../../test/release_candidate_test.go#L42)均为 `v0.2.0-rc.1`。 |
| 本地 `refs/tags/v0.2.0-rc.1` | 缺失 | 本地仅有 `v0.1.0` 至 `v0.1.4` 五个标签。[草稿流程](../../../.github/workflows/release.yml#L47)要求已有标签指向受验提交且与预发布标志一致。本次只核对引用，未打标签。 |
| 干净受验提交 | 不符 | 分支 `test/t03-group-boundaries`，HEAD 为 `f1159d92a1a966e49c6cc3466f90d121c75aa6b3`。暂存区为空，工作树 80 修改、3 删除、116 未跟踪，共 199 项。`internal/releasecmd/main.go`、`internal/candidate/candidate.go` 均未跟踪。按[候选工具的排除规则](../../../internal/releasecmd/main.go#L59)仍有 176 行状态输出（未跟踪目录合并显示），会判为 `Dirty=true`。未提供其他干净受验提交。 |
| 固定到受验提交的 `install.sh` | 不符 | HEAD 与旧标签的脚本逐字节相同，仍有 `--lite` 入口。[工作树脚本](../../../install.sh#L13)已改为单版本，摘要与[前轮本机记录](#s50-managed-recheck)一致。[发布说明中的安装入口](../../../.github/workflows/release.yml#L74)若固定到当前 HEAD，会取到旧脚本。 |

| 可复核的脚本来源 | 字节 | SHA-256 |
| --- | ---: | --- |
| `v0.1.4:install.sh`、`HEAD:install.sh` 和暂存区 `:install.sh` | 2988 | `2ab7d46f8a882b3c471658c18bdd5cb90e109711ac95471ca69e5089258a1625` |
| 当前工作树 `install.sh` | 8516 | `ce47e7e9308b6b9f93d43d39a25207fbcad5b3bf421394dd278bad79dbcf6c20` |

### 新版四附件与外置记录

[正式目录](../../../internal/releasecmd/main.go#L79)恰好包含前四行文件，每个平台只提供一个 full 程序。安装脚本从完整受验提交取，两个 JSON 文件放在附件目录外。表中只填正式实物的值。

| 文件 | 结论 | 字节 | SHA-256 | 到件后核对 |
| --- | --- | ---: | --- | --- |
| `tsdo-linux-x86_64` | 缺失 | — | — | `linux/amd64`，对应清单第一行 |
| `tsdo-macos-arm64` | 缺失 | — | — | `darwin/arm64`，对应清单第二行 |
| `tsdo-windows-x86_64.exe` | 缺失 | — | — | `windows/amd64`，对应清单第三行 |
| `checksums.txt` | 缺失 | — | — | 按前三行顺序重算三份实物的 SHA-256，两个空格后接唯一文件名，每行以 LF 结束。清单本身另计长度和摘要。 |
| `<DIST>.candidate.json` | 缺失 | — | — | 与 `<DIST>/` 同级。核对 `Tag`、完整 `Commit`、`Repo`、提交时间 `Date`、`Toolchain`、`Dirty=false`、各平台 `Build` 及 `Files` 中四附件和脚本的五组 `Length`、`SHA256`。 |
| `acceptance.json` | 缺失 | — | — | 正式实测并审阅后才形成。与候选记录同级，`Tag` 和 `Commit` 同批，`CandidateSHA256` 等于候选 JSON 原始字节的 SHA-256。验收 JSON 自身的 SHA-256 另行独立确认，目前也缺失。 |

- **候选验收前**，按[离线程序核验](../../../internal/candidate/candidate.go#L189)和[逐件绑定规则](../../../internal/releasecmd/main.go#L89)核对三份实际程序的 Go 平台、模块、`CGO_ENABLED=0` 及唯一描述符中的版本、文件名、`rc`、`full`、完整提交和能力。核对 `GOOS`、`GOARCH`、`GOFLAGS=-mod=readonly`、`GOAMD64=v1`、`GOARM64=v8.0`、`-buildvcs=false`、`-trimpath` 和含描述符、提交时间、仓库的链接参数。
- **历史批次隔离**　[原批次](#s50-managed)和[修正后批次](#s50-managed-recheck)均有未提交标记，两次构建的对应程序、清单和外置记录字节数相同，SHA-256 逐件不同。`rc.2` 仅为同源码兼容夹具。两批历史摘要均不作正式文件的期望值。
- **草稿前**，[验收记录](../../../internal/releasecmd/main.go#L128)需逐项提供 S01–S53 的 `Result`、`Environment`、`Command` 和 `Evidence`，全部真实通过后再独立审阅。[工作流](../../../.github/workflows/release.yml#L55)仅取用 `reviewed-candidate` 中的 `dist/`、`dist.candidate.json` 和 `acceptance.json`。未提供已审阅包。不得预填，也不把审批作为开始两条实测的前提。

### 只读复核方法与下一步

在仓库根目录执行。以下命令只核对本地引用、状态、脚本和文件分布，不构建、不执行附件。计数以本次盘点时为准。

```sh
export GIT_NO_LAZY_FETCH=1 GIT_OPTIONAL_LOCKS=0
git branch --show-current
git rev-parse HEAD refs/tags/v0.1.4 'refs/tags/v0.1.4^{commit}'
git tag --list 'v*'
git status --porcelain=v1 -uall | awk '{n[substr($0,1,2)]++} END {print NR,n[" M"],n[" D"],n["??"]}'
git status --porcelain --untracked-files=normal -- . ':(exclude,literal)dist' ':(exclude,literal)dist.candidate.json' | wc -l
git ls-tree HEAD -- install.sh internal/releasecmd/main.go internal/candidate/candidate.go
python3 -I - <<'PY'
import collections, hashlib, os, subprocess
from pathlib import Path

for rev in ("refs/tags/v0.1.4:", "HEAD:", ":", ""):
    name = rev + "install.sh"
    data = subprocess.check_output(["git", "show", name]) if rev else Path(name).read_bytes()
    print(name, len(data), hashlib.sha256(data).hexdigest())

types = collections.Counter()
large = 0
def fail(error):
    raise error

for root, dirs, files in os.walk(".", onerror=fail, followlinks=False):
    if root == ".":
        dirs[:] = [d for d in dirs if d in {".github", ".scratch", "cmd", "docs", "internal", "test"}]
    dirs[:] = [d for d in dirs if d not in {"tsnet", ".git", "state", "logs", "ops"}]
    for name in files:
        p = Path(root) / name
        if p.is_symlink() or not p.is_file():
            continue
        types[p.suffix] += 1
        large += p.stat().st_size >= 1024**2
        if name in {"install.sh", "tsdo", "checksums.txt", "acceptance.json"} or name.startswith("tsdo-") or name.endswith(".candidate.json"):
            print(p)
print(sum(types.values()), large, sorted(types.items()))
PY
```

**合并前的下一步**　先补两种旧版程序及其发布校验依据，再按完整受验提交核实脚本、四附件与同批候选记录。材料和实机条件齐备后按[复验矩阵](23-scenario-matrix.md#scenario-tests)在独立目录走两条路径，留存原副本身份、名单、逐条历史、未同步修改、重新配对和重启的对照。仍缺真实发布源、旧登录与旧网访问完整审计、真实断电、跨平台锁与替换、三端双语完整正反例和独立审阅。最终门禁须绑定实际受验程序。

[原验收表](../acceptance.md#record-s50)未改。48 条通过，S47、S48 仅合成与本机范围通过，S30、S39 部分通过，S50 待验。网络条件变化且另获授权后再续验 S30、S39。

<a id="t23-materials"></a>
## Task 7 合并后正式验收材料（2027-01-02）

**S50 待验。** 本次按用户要求从干净的合并提交首次构建本批 rc.1，核验四附件、固定安装脚本和候选记录。材料放在本机独立目录 `$HOME/Downloads/tsdo-s50/5361f5f13c271d06c059d1c3b10f1856b55196a0/`，旧版与新版按版本分开。保留原仓库的 `dist/` 和日常安装。

已从官方发布任务取得全部六份旧程序，完成[原版程序的 macOS 双路径复验](#s50-official-inputs)。本批总清单 `SHA256SUMS` 位于两版目录之外，2172 字节，SHA-256 为 `73f1c90c7f7997639eecaadd226ff8a62c075ee4e33effcd8a369934a1ba26e9`。在批次根目录运行 `shasum -a 256 -c SHA256SUMS`，22/22 通过。它只用于核对保存的材料，不能替代独立审阅的验收记录。

### 受验源码

- `main` 的提交为 `5361f5f13c271d06c059d1c3b10f1856b55196a0`，提交时间 `2027-01-02T13:32:36+08:00`。与 PR 提交 `eb49a2fdb3e215f308244cfc4739dc044f40940b` 共用文件树 `1488c78d326aaa959f7f09d2d5e1eef4249c040c`。两者的时间和提交号不同，[链接参数](../../../internal/releasecmd/main.go#L94)包含这两个值，必须按实际文件取证。
- 与父提交 `f1159d92a1a966e49c6cc3466f90d121c75aa6b3` 相比，`git diff --find-renames --name-status HEAD^ HEAD` 为新增 115、修改 80、删除 2、重命名 1。不识别重命名时为新增 116、修改 80、删除 3，和[合并前盘点](#t23-materials-before-merge)一致。两份旧变体入口已删除，[构建工具](../../../internal/releasecmd/main.go)、[程序校验](../../../internal/candidate/candidate.go)和[候选测试](../../../test/release_candidate_test.go#L27)已纳入提交。脚本及[嵌入页面](../../../internal/api/api.go#L21)中的 `submission.js` 与[最后一轮本机记录](#s50-managed-recheck)相同。
- 接手时主工作树的 316 个索引项与提交一致，只有 `HANDOFF.md` 存在未暂存改动。[工作树检查](../../../internal/releasecmd/main.go#L62)包含它。在临时目录用 `git clone --local --no-hardlinks --no-tags --single-branch --branch main` 从本地仓库独立检出，核对提交、树、全部 316 个文件的内容与执行位。构建前后 `git status --porcelain=v1 -uall` 均为空。无须改动原工作树或排除文档。

### 新版四附件与候选记录

macOS arm64、Go 1.27.5。目录 `v0.2.0-rc.1/dist/` 恰有以下前四项。安装脚本与记录在同级目录 `v0.2.0-rc.1/`。脚本与 `5361f5f:install.sh` 逐字节一致。候选记录的 `Commit` 为上述完整提交，`Tag=v0.2.0-rc.1`、`Repo=Tao31415/tsdo`、`Dirty=false`，`Date` 为提交时间。

| 文件 | 实测字节 | SHA-256 |
| --- | ---: | --- |
| `tsdo-linux-x86_64` | 26079392 | `fce7f69e34fc2eead2508f53eb4758bd6f7ecd5b1efba76cd41648de5912080f` |
| `tsdo-macos-arm64` | 24133058 | `163c6db26561ec498ffbb02827a90374bf77ddfa91076734e5bdf1fc80740a3c` |
| `tsdo-windows-x86_64.exe` | 26213888 | `85352e3fa59c75c06642bd729f4c070fb9c55b68d7b7115d7ff2d30b0f7ac9ca` |
| `checksums.txt` | 257 | `998acdf8666387119baf448f45e4de65453830e7a1ac8d3db68ef2cebf99063b` |
| `install.sh` | 8516 | `ce47e7e9308b6b9f93d43d39a25207fbcad5b3bf421394dd278bad79dbcf6c20` |
| `dist.candidate.json` | 2720 | `3402c8ea67fe5a2b600154c623c8c854dd398331d1437673287173b514fecae9` |

首次仅向空位置运行一次 `make -s release-local`。复核使用下列命令，工作目录须为上述干净提交，位于材料目录之外。只有校验通过且记录为 `Dirty=false` 才使用该批文件。不要把根目录现有 `dist/` 传给测试。

```sh
set -eu
pin=5361f5f13c271d06c059d1c3b10f1856b55196a0
test "$(git rev-parse HEAD)" = "$pin"
test -z "$(git status --porcelain=v1 -uall)"
batch="$HOME/Downloads/tsdo-s50/$pin"
export GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local GOWORK=off
export VERSION=v0.2.0-rc.1 REPO=Tao31415/tsdo
export DIST="$batch/$VERSION/dist"
cmp install.sh "$batch/$VERSION/install.sh"
make -s verify-local
(cd "$DIST" && shasum -a 256 -c checksums.txt)
shasum -a 256 "$DIST.candidate.json" install.sh
```

独立检查了清单原字节、各项长度和摘要、唯一程序描述符及 `go version -m`。三平台分别为 linux/amd64、darwin/arm64、windows/amd64，模块 tsdo，记录的 `CGO_ENABLED=0`、`GOAMD64=v1`、`GOARM64=v8.0`、`-trimpath`、`-buildvcs=false`、`-s -w`、标签、提交时间、仓库及能力与[构建参数](../../../internal/releasecmd/main.go#L95)相符。脚本通过 `sh -n` 与内嵌 Python 语法检查。

隔离状态和提醒目录，指定 `TSDO_TEST_CANDIDATE="$DIST"`，运行 `go test -p 1 -race -count=1 -timeout=180s -json -run '^Test(ReleaseCandidate|Installer)' ./test`。4 个顶层用例、含子测试 13 项通过，无跳过。发布响应由测试驱动提供，仅安装并运行本机 macOS 版本。复核后四附件和记录仍匹配。未重跑四套全仓门禁。

### 旧版发布来源

[GitHub v0.1.4](https://github.com/Tao31415/tsdo/releases/tag/v0.1.4) 的[发布记录](https://api.github.com/repos/Tao31415/tsdo/releases/tags/v0.1.4)编号 `477539585`，于 `2026-12-11T01:19:55Z` 正式发布。[标签引用](https://api.github.com/repos/Tao31415/tsdo/git/ref/tags/v0.1.4)和[附注标签对象](https://api.github.com/repos/Tao31415/tsdo/git/tags/3f0d61c23ec8e4bdd3950de12d4fde4466ca8a2a)与本地一致，指向 `6cb6db9f6575f60bc426ed81ad1d11472bc357ec`。本地 `v0.1.4/source.json` 仅摘录公开来源、附件编号、文件名、大小与 SHA-256，文件共 3547 字节，SHA-256 为 `4dbfb10eb1bd2af3f01c812691bd57528d9fcdd08fed10c86ef9d835e08e9c43`。不能把元数据当作已下载的原件。

本机直接取件和 `gh release download` 均在附件主机报 TLS 拒绝，浏览器报 `ERR_BLOCKED_BY_CLIENT`。用户另授权仅用 Fedora 44 从官方来源取件。首次取件超时，后续 SSH 在建连阶段超时（退出码 255），未从该机取得文件。未向对端上传代码或运行下载的程序。

**已在本机取得官方构建原件。** [发布任务 48688851004](https://github.com/Tao31415/tsdo/actions/runs/48688851004)由上述提交触发，第一次运行成功。旧版 `.github/workflows/release.yml` 第 88–92、100–116 行将六份程序分别归档，发布时下载合并并生成校验清单。首次 `gh api` 限时 120 秒、`gh run download` 限时 50 秒，均超时。将最小归档写到临时文件，确认每 30 秒约收到 1.2 MB。随后用 `gh api --method GET "repos/Tao31415/tsdo/actions/artifacts/$id/zip"` 按下表编号串行下载，给每个剩余请求 720 秒。只保留已完成且摘要一致的文件。

先核对每份 ZIP 的任务号、提交、归档长度和 GitHub Actions 摘要，再核对包内唯一的文件名、长度和 SHA-256。六份程序逐一符合 GitHub Release 的同名附件记录。另用 `go version -m` 核对六份均为 Go 1.27.4、模块 tsdo、旧标签提交，只有三份 lite 带 lite 标签。保留 `v0.1.4/archives/` 中的六份 ZIP、版本目录下的原程序和 `actions.json`（3021 字节，SHA-256 `21e0bf16dc748c5fd0535c03f826a3982f4cecb4b0d176d145bf23a533c7f717`）。

| 旧发布文件 | Actions 归档 ID | 实测字节 | 程序 SHA-256 |
| --- | ---: | ---: | --- |
| `tsdo-macos-arm64` | 16475447484 | 22998866 | `892f1cb708a193c165e4dcf844eeb128c3a6554271bd8b6db9c14ca5a1969bdf` |
| `tsdo-macos-arm64-lite` | 16475838653 | 10717346 | `4bcf575ed416ea8e295aab080d4e5c75876acac826312401e9c7612562ffd7aa` |
| `tsdo-linux-x86_64` | 16475307768 | 24715424 | `beade4de61856495ab4d7264efb23121c1f7880c54ec107d052f939952a30441` |
| `tsdo-linux-x86_64-lite` | 16476276301 | 11268256 | `a199177a33a5130e14e727f190951da44e6b2f4fa04b789596fce8ec613e1352` |
| `tsdo-windows-x86_64.exe` | 16476215702 | 25038336 | `702a5287115e9d4a979cf032ea9473d6929ec95acfd40941ad7c908eff1abed4` |
| `tsdo-windows-x86_64-lite.exe` | 16476321088 | 11726848 | `bc89a871da98c8f0b0644a953d152273d6613ef03a929d58497ba8975362499f` |

**两项来源区别**　旧版 `checksums.txt` 和 `install.sh` 的直接下载仍因 TLS 被拒。按旧版工作流顺序对取得的六份程序逐一重算清单，另存为 `verified-checksums.txt`（529 字节，SHA-256 `08e121864fe721aad1d9761e9d368d2ce0ed80cd082ae10fba2af3edcfdd58ae`）。从本地旧标签提取的脚本另存为 `tag-install.sh`（2988 字节，SHA-256 `2ab7d46f8a882b3c471658c18bdd5cb90e109711ac95471ca69e5089258a1625`）。这两个文件的长度与 SHA-256 都分别匹配正式发布记录。不要写成从附件地址下载成功。旧版程序全部来自所列官方归档，未用本地重编译的程序替代。

<a id="s50-official-inputs"></a>
### 用原版程序与本批 rc.1 做本机双路径复验

在本机仓库根目录取旧标签，`src` 指向上文核验过的独立干净新源码目录。沿用前一段的 `pin`、`batch`、`DIST` 与离线环境。使用本次专用的全新临时目录。下列步骤只编译隔离测试驱动，跳过 [s50.sh 的构建步骤](../../../test/testdata/s50.sh#L21)，以便使用原版正式程序。

```sh
set -eu
test "$(git -C "$src" rev-parse HEAD)" = "$pin"
test -z "$(git -C "$src" status --porcelain=v1 -uall)"
rev=$(git rev-parse 'refs/tags/v0.1.4^{commit}')
test "$rev" = 6cb6db9f6575f60bc426ed81ad1d11472bc357ec
old="$batch/v0.1.4"
test "$(shasum -a 256 "$old/verified-checksums.txt" | awk '{print $1}')" = 08e121864fe721aad1d9761e9d368d2ce0ed80cd082ae10fba2af3edcfdd58ae
(cd "$old" && shasum -a 256 -c verified-checksums.txt)
test "$(shasum -a 256 "$DIST.candidate.json" | awk '{print $1}')" = 3402c8ea67fe5a2b600154c623c8c854dd398331d1437673287173b514fecae9
root=$(mktemp -d)
export TSDO_S50_LEGACY="$root" TSDO_TEST_CANDIDATE="$DIST"
export TSDO_STATE_DIR="$root/state" TSDO_REMINDER_DIR="$root/client"
git archive -o "$root/tag.tar" "$rev"
mkdir "$root/legacy"
tar -xf "$root/tag.tar" -C "$root/legacy"
cp -R "$src/test/testdata/s50legacy" "$root/legacy/"
(
  cd "$root/legacy"
  export CGO_ENABLED=0
  go mod verify
  go build -trimpath -ldflags "-X tsdo/internal/buildinfo.Version=v0.1.4" -o "$root/driver" ./s50legacy
  go build -tags lite -trimpath -ldflags "-X tsdo/internal/buildinfo.Version=v0.1.4" -o "$root/driver-lite" ./s50legacy
)
install -m 700 "$old/tsdo-macos-arm64" "$root/tsdo"
install -m 700 "$old/tsdo-macos-arm64-lite" "$root/tsdo-lite"
cmp "$old/tsdo-macos-arm64" "$root/tsdo"
cmp "$old/tsdo-macos-arm64-lite" "$root/tsdo-lite"
(
  cd "$src"
  make -s verify-local
  go test -p 1 -race -count=1 -tags s50 -timeout=240s -json -run '^TestS50Legacy$' ./test
  make -s verify-local
)
cmp "$old/tsdo-macos-arm64" "$root/tsdo"
cmp "$old/tsdo-macos-arm64-lite" "$root/tsdo-lite"
```

[TestS50Legacy](../../../test/s50_darwin_test.go#L407) 通过，8.34 秒，测试包 9.83 秒，无跳过。本机实际执行旧 full、lite 的版本检查和后台，以及本批新版程序。旧 [Core 驱动](../../../test/testdata/s50legacy/main.go)生成共有历史，每份旧副本各有本机 5 条、对方 3 条操作，包含未同步编辑及删除。单独的更新驱动验证损坏下载拒绝、full 对临时程序原地替换、lite 无同名附件后手动替换。新服务首先离网只读，拒绝未授权写入与建组。确认转换后保留原节点、创建时间、日志前缀与模拟登录文件。旧版误开被拒，离线写入后终止进程并重开，未自动入组。明确配对并再次重启后，两端第 2 版名单、两个成员、两份清单、4 条可见和 2 条已删除待办一致，两个来源各 6 条连续操作。每端各 1 笔本机回执，未复制到对方。

**证据边界**　原版后台和旧更新驱动分开运行，旧更新器的 HTTP 响应封闭提供，替换前两端已退出。用同名文件替换临时 lite 程序验证手动路径，仍需按[迁移说明](../../../docs/README.zh-CN.md#从-v014-迁移到-tailcat)在独立程序位置验证实机重装。沙箱信号检查仅覆盖合成目录和指定网络访问，进程终止只证明对应中断点。Linux 与 Windows 只核验文件，未运行程序。此轮未执行完整三端双语、独立访问审计或真实断电。

### 后续边界

本地无 `v0.2.0-rc.1` 标签，公开 Release 查询返回 404。离线候选核验无需创建标签。下一步需要能向未修改旧版更新器提供同批文件的真实发布源及对应授权，再按[矩阵](23-scenario-matrix.md#scenario-tests)补齐实机正反例与最终门禁。不得预填 `acceptance.json`、打标签、创建草稿或发布。[原验收表](../acceptance.md#record-s50)的 53 项结果不变。

<a id="s50-native-batch"></a>
## Task 7 · 合并后同批程序在 macOS 上的实机复验（2027-01-02）

**S50 待验。** 本节沿用[原始材料目录和来源](#t23-materials)，以 `5361f5f13c271d06c059d1c3b10f1856b55196a0`、`v0.2.0-rc.1` 和记录摘要 `3402c8ea67fe5a2b600154c623c8c854dd398331d1437673287173b514fecae9` 标识本轮。所有测试使用隔离路径及合成历史。未重建、覆盖或向原件目录添加文件。未生成审批记录。

### 先核实材料

1. 主工作树接手时仅本文件和根交接文件有未暂存改动。按[交接步骤](../../../HANDOFF.md#next-t23)先核对 `SHA256SUMS` 自身摘要，再核验 22/22 项。目录内普通文件恰好是清单所列项和清单本身，未发现符号链接。对照本地留存的 `actions.json` 与 `source.json`，六个 ZIP 的长度、摘要、唯一条目与解压字节正确，六份旧程序与两份另行取得的文本均匹配发布记录。两份文本的取得方式仍以上节为准。
2. 从本地仓库独立检出相同提交，文件树 `1488c78d326aaa959f7f09d2d5e1eef4249c040c`，316 个跟踪文件。脚本逐字节一致，三平台 `checksums.txt` 通过，`make -s verify-local` 报 `uncommitted source: false`。未对旧程序或 rc.1 调用构建步骤。
3. 使用[旧版驱动准备步骤](#s50-official-inputs)编译两种测试驱动，将旧版 macOS 两个正式程序分别复制到专用目录并用 `cmp` 比对。原始 `TestS50Legacy` 单跑 1 项通过，安装器和候选 `^Test(ReleaseCandidate|Installer)` 4 项顶层、含子测试 13 项通过，零跳过。

### 旧 lite 另装及旧 full 原路径替换

[补充验收补丁](23-s50-macos.patch)只涉及两份 Go 测试和两个客户端驱动。将其应用到临时目录中的测试文件，使用 Go `-overlay` 编译测试，不改受验源码、旧程序或候选程序。首轮 16.97 秒通过，再以 `-count=2` 用全新临时副本连续两轮通过（共 31.39 秒）。本节用时均按测试命令的实际墙钟时间记录。

| 步骤 | 观察及边界 |
| --- | --- |
| 升级前 | 两份 v0.1.4 正式程序在独立副本运行。旧 Core 驱动准备共同前缀，两个旧后台各自写入未同步编辑和删除，每端本机 5 行、另一来源 3 行。确认两个后台均退出且各自端口可重新绑定，再更换程序。 |
| full | 由旧版本的独立测试驱动提供封闭 HTTP 响应。损坏下载不能改动旧程序，正确包在原路径替换，原路径的物理文件已变且新文件与本批候选逐字节一致。旧正式程序未直接从真实 GitHub Release 取得 rc.1。 |
| lite | 封闭响应验证没有 `tsdo-macos-arm64-lite` 附件，实际使用 `/usr/bin/install -m 700` 将本批程序装入另一程序目录的 `tsdo`。新文件既未指向旧 lite 也未指向候选原件，没有 lite 别名。原 lite 文件身份、模式、修改时间和内容直到测试结束仍相同。 |
| 原目录、端口和只读 | 新程序继续使用原物理副本目录、节点号、创建时间和端口。停服时中英文 `doctor` 通过。显式转换前，两端均经中英文 CLI、140×32 伪终端及 Chromium 验证离网只读。CLI 可读未同步修改、拒写和拒绝授权。TUI 查看本端真实删除项，尝试恢复后历史未改变。Web 英文 1120×800、中文 390×800 均可看同一删除详情，新增及恢复不可用，尝试快捷键无写请求。中断确认未发布转换。 |
| 转换、离线及重新配对 | full 英文、lite 中文确认转换。误用旧程序打开新身份被拒。新程序先独立写入，强制终止后重开未入组，明确邀请后才合并。两端再重启，组 ID 相同、第 2 版名单各 2 人。两端各 2 份清单、4 条可见待办、2 条删除，保留旧字段、来源账号及地址。两个来源各 6 条操作，逐条核对原节点、连续序号和 ID。每端仅 1 笔本机成功回执，未复制给对方。 |

### 登录目录与网络检查的反例

扩展到所有 Unix 套接字路径后，full 英文确认时多次出现 `unexpected CLI result: upgrade-format`，子进程收到 SIGKILL，未到超时。仅按目录前缀调整规则与临时目录，触发条件跟随测试目录移动。单独创建合成普通文件后，用同一规则执行 `/bin/ln` 也会收到信号，两个文件名已指向同一文件。`mv` 与 `cp` 对照正常。首次转换[创建目标身份](../../../internal/core/conversion.go#L140)正会走到[普通文件硬链接](../../../internal/persist/file.go#L101)。这条宽泛规则的信号无法单独证明程序尝试连接旧设备。

最终规则保留默认禁止网络、只放行本机回环的出站例外、对非回环 IP 和旧网套接字的终止检查。仅在附加的通用 Unix 套接字路径条件中排除普通文件。合成 `tsnet/` 的读写和元数据规则独立保留。分别确认以下对照。

- 正常读取、查询和列目录可行，在候选沙箱内 `cat`、`stat`、`ls` 均收到预期信号。任意命名的隔离 Unix 套接字可在沙箱外接收连接，沙箱内连接被终止。普通文件的硬链接在沙箱内成功且物理文件相同。
- 只对测试进程的本机监听做 TCP 对照。关闭回环例外时连接被终止，启用后成功。没有用外部主机做探针。两端原模拟登录目录和唯一标记的身份、内容或目录条目、模式及修改时间不变。

这些观察仅覆盖受约束的候选进程和设定的路径。旧进程仍可能查询登录目录元数据。浏览器访问限制由测试驱动另行执行。没有独立的全系统文件访问、DNS 和流量审计，也没有真实断电。

### 真实发布源和远端预检

用户授权仅匿名只读访问 `Tao31415/tsdo` 并在四附件匹配后核验升级，禁止发布。已用匿名 GET 实测，指定 [rc.1 Release](https://api.github.com/repos/Tao31415/tsdo/releases/tags/v0.2.0-rc.1) 和 [rc.1 标签引用](https://api.github.com/repos/Tao31415/tsdo/git/ref/tags/v0.2.0-rc.1) 均为 HTTP 404。[v0.1.4 对照](https://api.github.com/repos/Tao31415/tsdo/releases/tags/v0.1.4) 返回 200，编号和标签与原记录相同。另在各自的空目录里用两份未修改的 macOS v0.1.4 正式程序副本、隔离的 HOME、状态及提醒目录，明确设置 `TSDO_UPDATE_REPO=Tao31415/tsdo`，执行 `update --check --version v0.2.0-rc.1`。两次均退出 1，`404 Not Found`，无状态目录产生，两个副本与原件仍逐字节一致。

未进入附件选择、下载与替换，未向其他仓库取件。这个 404 不能证明旧 lite 在真实发布中找不到同名资产。必须先有旧程序匿名可见且与本批一致的四附件 Release，再用原程序重新验收。不会为补测自行创建标签、草稿或发布。

已获准通过用户指定的两个 fish 函数在 Windows 11 和 Ubuntu 24 环境隔离测试。初次连接及按相同目标和端口复核均返回 `Connection refused`（SSH 255），未进入认证，未传输文件。没有使用其他主机或探测其他端口。

### 本轮复跑方式

在主工作树记录文档所在目录 `notes="$PWD/.scratch/tailcat/issues"`，先按[材料核对](#t23-materials)和[旧正式程序复验](#s50-official-inputs)准备 `src`、`root`、`batch`、`old`、`DIST` 及相同环境变量。只使用已存在的 22 项原件。以下命令均在同一 shell 内执行。所需 Playwright Core 1.66.1 和匹配的 Chromium 已在本机安装，`TSDO_PLAYWRIGHT_CORE` 和 `PLAYWRIGHT_BROWSERS_PATH` 使用其绝对路径。每次使用新建的专用临时目录，不接入日常浏览器用户配置。

```sh
set -eu
export root src
cd "$src"
test "$(git rev-parse HEAD)" = "$pin"
test -z "$(git status --porcelain=v1 -uall)"
make -s verify-local
test "$(shasum -a 256 "$notes/23-s50-macos.patch" | awk '{print $1}')" = 3d07d1755f64381cba3cc7ec2e0714565da5da2c4496751f0f0982f083d6016b
mkdir -p "$root/replay/test/testdata" "$root/extra"
cp test/s50_darwin_test.go test/s50_clients_darwin_test.go "$root/replay/test/"
cp test/testdata/s50tty.py test/testdata/s50web.cjs "$root/replay/test/testdata/"
(cd "$root/replay" && patch -p1 < "$notes/23-s50-macos.patch")
cp "$root/replay/test/"*.go "$root/replay/test/testdata/"* "$root/extra/"
python3 - <<'PY'
from pathlib import Path
import os, json
r = Path(os.environ["root"])
s = Path(os.environ["src"]) / "test"
names = ["s50_darwin_test.go", "s50_clients_darwin_test.go"]
paths = {str(s / f): str(r / "extra" / f) for f in names}
(r / "overlay.json").write_text(json.dumps({"Replace": paths}))
PY
go test -overlay "$root/overlay.json" -p 1 -race -count=2 -tags s50 -timeout=240s -run '^TestS50Legacy$' ./test
cmp "$old/tsdo-macos-arm64" "$root/tsdo"
cmp "$old/tsdo-macos-arm64-lite" "$root/tsdo-lite"
make -s verify-local
```

以下三个测试组直接使用干净源码，不带补充覆盖层。最后一组与 [s50clients.sh](../../../test/testdata/s50clients.sh) 的测试选择相同。旧路径只执行 [s50.sh](../../../test/testdata/s50.sh) 对应的测试选择，跳过它的旧程序构建。仅为兼容续办和受管理替换新建一次性 rc.2 夹具，放在独立的 `$root/successor`，不会被作为 rc.1 或旧版程序使用。本次夹具的外置记录摘要为 `4764e28c24819b9890f46896c531c383a33a2cb2b152aa0216745a4ba0e65000`，macOS 程序摘要为 `b9782957a19b55a4decd55508c7632aa1b4009bf792771e7f30765423cd126c7`。

```sh
test ! -e "$root/successor"
make -s release-local verify-local VERSION=v0.2.0-rc.2 DIST="$root/successor"
go test -p 1 -race -json -count=1 -tags s50 -timeout=240s -run '^TestS50LegacyWire$' ./internal/sync
go test -p 1 -race -json -count=1 -tags s50 -timeout=420s -run '^TestS50(Legacy(Sync|SharedProgram|Conversion.*|CompatibleResume)?|Managed(Replacement|Original))$' ./test
go test -p 1 -race -json -count=1 -tags s50 -timeout=480s -run '^TestS50(Shared|Browser|Interrupted|TerminalRecovery|StartReplacement|Limits|Uninstall|RequestLimits|Send|Progress|Retired|LocalShutdown)$' ./test
make -s verify-local
make -s verify-local VERSION=v0.2.0-rc.2 DIST="$root/successor"
test -z "$(git status --porcelain=v1 -uall)"
```

### 绑定本批的串行门禁

macOS arm64，Go 1.27.5，Node 26.15.0。沿用 `GOPROXY=off GOTOOLCHAIN=local GOWORK=off`。全仓及扩展使用 `GOFLAGS='-mod=readonly -p=1'`，所有套件均保留 `TSDO_TEST_CANDIDATE="$DIST"`。执行[计划所列门禁](23-release-candidate-plan.md#task-7--t23-scenario-matrix-documentation-and-final-gates)，四套全仓加 `-json` 计数。另执行以下三个本机扩展组。

```sh
go test -json -count=1 -race -timeout=600s -tags 's15 s30 s39 s49' -run '^Test(S15|S30|S39|S49)' ./cmd ./internal/netx
go test -json -count=1 -timeout=600s -tags 'lite s15 s30 s39 s49' -run '^Test(S15|S30|S39|S49)' ./cmd ./internal/netx
go test -json -count=1 -race -timeout=720s -tags s39switch -run '^TestS39Switch$' ./test
```

| 测试组 | 顶层通过 | 含子测试通过 | 跳过 | 秒 |
| --- | ---: | ---: | ---: | ---: |
| 默认 | 377 | 1,041 | 0 | 392.85 |
| lite 兼容标签 | 377 | 1,041 | 0 | 396.00 |
| 竞态 | 377 | 1,041 | 0 | 549.28 |
| lite 兼容标签竞态 | 377 | 1,041 | 0 | 540.31 |
| 本机扩展竞态 | 15 | 35 | 0 | 103.19 |
| 本机扩展 lite | 15 | 35 | 0 | 85.45 |
| 受控切换 | 1 | 1 | 0 | 49.77 |
| 旧同步处理器 | 1 | 3 | 0 | 13.58 |
| 两条旧路径、转换、共用程序和受管理安装 | 12 | 102 | 0 | 121.74 |
| 双语客户端、发送、中断及停服 | 12 | 51 | 0 | 110.97 |
| 指定候选及安装器单跑 | 4 | 13 | 0 | 10.00 |

四套全仓均通过 19 个有测试的包。逐组核对 run 与 pass 的包和名称，未见遗漏、重复或跳过。四套顶层名单一致，包含 `tsdo/test TestReleaseCandidate`。按包名、一个空格、顶层测试名、LF 排序拼接后的 SHA-256 为 `25e75204347e0c4665ef736dca9e0e811a274b68f9d5ff90c0dd33b19a062741`。两套扩展组的顶层名单也相同。逐行核对[复验矩阵](23-scenario-matrix.md#scenario-tests)编号、标题和原结果，157 处测试链接对应 133 个名称，均能在本批结果及对应源码行中定位。S30、S39 只覆盖本机，S49 是十份隔离副本。没有据此更改任何场景结论。

`make check` 通过，包括 18 项 Node 测试。普通、lite 和两套扩展标签的 vet、模块核验与整理差异、格式、网页脚本和 S50 驱动语法、`git diff --check` 通过。最后的附加检查首次在 ShellCheck 的 mise 入口报 `No version is set for shim: shellcheck`。改用本机已安装的 0.12.0 绝对路径检查 `install.sh`、`test/testdata/s50clients.sh` 和 `test/testdata/s50.sh` 通过。未更改全局配置。测试后再次核对干净提交、原件与候选记录。

<a id="s50-native-kits"></a>
### 跨平台锁与离线替换测试包

[独立驱动](23-s50-native_test.go)使用测试覆盖层编入 `internal/update` 的测试程序。仅在用户指定的验收机、已验证的空临时目录中运行。两种 v0.1.4 程序只执行 `version`，可写安装均为独立副本。它不会启动旧登录后台或主动请求真实 Release。两个旧格式样本各有一行合成历史和一份合成登录标记。rc.1 在两端以离网只读模式启动，验证中英文列表、拒写、错端口和拒绝授权。先停 A，B 保持运行，更新驱动提供封闭的 rc.2 响应。运行锁必须明确阻止程序替换，B 仍可核实为原实例。再停 B，错误副本和同字节异文件均不可续办。放回测试保存的同一文件后，实际调用 rc.1 的 `update --resume`，核对替换字节、安装记录、保留的替代文件和重复续办拒绝。随后用兼容夹具显式转换并复查原节点、创建时间、历史及目录。

驱动源 SHA-256 为 `071ab44daa5b66eaabf41079e08133cb7d6cd647aa9f9f20a4a5a57ea4050293`。在独立干净源码用 Go overlay 将 `internal/update/s50_native_test.go` 映射到这份文件。执行 `go vet -overlay "$root/native-overlay.json" -tags s50 ./internal/update` 通过。各平台独立设置 GOOS 和 GOARCH，使用 `CGO_ENABLED=0 go test -p 1 -trimpath -buildvcs=false -overlay "$root/native-overlay.json" -tags s50 -ldflags '-s -w' -c -o "$runner" ./internal/update`，只构建测试程序。

验收包另存于 `$HOME/Downloads/tsdo-s50-qa/5361f5f13c271d06c059d1c3b10f1856b55196a0/`。上表 11 组实际通过的名称在同目录 `passed.tsv`，含重复运行的 4,404 行结果。目录总清单 `SHA256SUMS` 自身摘要为 `cf67f50d63d10db9d5d35a905b01d38a19602027ff96f877b28dba632f899e70`。三个包各含测试程序、旧 full/lite、本批候选、兼容夹具、对应两份清单及 `inputs.sha256`。已逐一核对原始文件、包内唯一条目及解压字节。所有包只用于验收，不可上传为 Release 附件。

| 独立验收包 | SHA-256 | 已完成 |
| --- | --- | --- |
| `s50-darwin-arm64.tar.gz` | `2bfd4e2e48e85441acc08b52930ddaa84da9aa2b6f5b50ae421324bdfd8f487f` | macOS 原生运行 4.12 秒，另在空目录解包实跑 3.15 秒，均通过。前后包内清单一致 |
| `s50-windows-amd64.tar.gz` | `73bbd90f6aaf3217772002ec15a87c3375231b5eecb17d19bce81fbe8bf3a226` | Windows 11 AMD64，42,845,959 字节，原生通过 3.71 秒 |
| `s50-linux-amd64.tar.gz` | `0590114897d8ef744c73ee941ac88098d3a5b986b2dfb6899376b21151b19b6b` | Ubuntu 24.04 x86_64，42,732,287 字节，原生通过 2.15 秒 |

**首次传输记录**　用户通知恢复后按原 fish 函数复试。Windows AMD64 与非 root Linux x86_64 的平台预检均成功。按顺序尝试标准输入传输、核对整包、解包、检查输入、执行与清理。Windows 超过 450 秒，Ubuntu 退出 127，均未取得有效阶段结果，无法确认是否完整传输、运行或清理。后续核实和复验见下。

<a id="s50-native-results"></a>
## Task 7 · Windows 11 和 Ubuntu 24.04 实机复验（2027-01-02）

**两台的 `TestS50Native` 均通过。S50 仍待验。** 本次只使用[已保存的验收包](#s50-native-kits)。复核两份总清单的固定摘要，受验材料 22/22、独立 QA 文件 4/4 均通过。[独立检出](#t23-materials)的提交为 `5361f5f13c271d06c059d1c3b10f1856b55196a0`，文件树为 `1488c78d326aaa959f7f09d2d5e1eef4249c040c`，共 316 个跟踪文件。`make -s verify-local` 报 `uncommitted source: false`，三程序、安装脚本和同级候选记录均符合原批。未构建旧版、候选、夹具或驱动。

### 传输故障定位

- **Windows 旧目录**　超过 450 秒后，仍有一条当前用户的 PowerShell 接收进程。按上次脚本和包摘要还原的命令正文逐字相符，无子进程。唯一匹配目录在进程启动后约 0.2 秒创建，目录和文件属当前用户所在的管理员组。唯一文件 `qa.tgz` 被占用，两次检查长度从 0 变为 16,384 字节。复核进程启动时间、归属、命令和目录后只停止该接收进程。文件释放后 SHA-256 与原包前 16,384 字节一致。再次确认没有对应进程，只删除该残包和空目录，重连确认已消失。上次传输停在读取标准输入，未取得整包。
- **Windows 参数**　独立传输后第一次调用退出 2，未出现 `=== RUN`。在 PowerShell 5.1 下用参数探针复现，未引用的 `-test.v` 等四项各拆成两个参数，原五个实参被解析成九个。给每项单独加引号后恢复五个。使用带引号的 `'-test.list=^TestS50Native$'` 可列出目标测试，执行时也将筛选项写成一个完整参数。退出 2 后七项输入未变，临时工作目录为空。
- **Ubuntu 退出 127**　远端登录 shell 是 fish。只运行不接收文件的简化命令，`set -eu` 报选项不合法，带 POSIX 函数定义和 `trap` 的命令返回 127。显式调用 `/bin/sh -c` 后，同一对照的命令主体和退出清理标记均出现，退出 0。按前次脚本的用户、目录前缀和时间窗复查，没有匹配项，无须删除。

### 受验输入与运行结果

沿用用户指定的 fish 入口 `ssh-win11`、`ssh-ubuntu24` 及各自的 SSH 配置、目标和端口。保持主机密钥检查，禁止转发。每台单独创建空临时目录。通过 SFTP 先传 32,769 字节二进制小文件核对 SHA-256，再单独传该平台的整包为 `qa.tgz`。用独立 SSH 命令核对长度及上表摘要，通过后才解包到空的 `kit` 目录。测试临时文件和用户目录均指向同级新建的 `scratch`。不把归档送入命令的标准输入。

两个归档各恰有 8 个独立普通文件。已核对七项散列，旧 full、旧 lite、rc.1 和 `checksums.txt` 分别与原件逐字节一致，rc.2 与专用清单一致。运行前后均独立检查整包、`inputs.sha256` 本身及其七项。表中 SFTP 耗时按本机计时，测试耗时取自每台唯一的 `--- PASS: TestS50Native` 行。两台均有 `=== RUN`、按序的五个检查点和最终 `PASS`，无跳过。

| 环境 | SFTP 整包 | 测试耗时 | 测试及 SSH 退出码 | 前后核验 | 清理后重连 |
| --- | ---: | ---: | --- | --- | --- |
| Windows 11 AMD64，PowerShell 5.1 | 19.60 秒 | 3.71 秒 | 0 / 0 | 整包、清单和 7/7 输入一致 | 目录已不存在，未见该目录下的测试进程，前次接收进程和目录均无残留 |
| Ubuntu 24.04 x86_64，非 root，`/bin/sh` | 19.48 秒 | 2.15 秒 | 0 / 0 | 整包、清单和 7/7 输入一致 | 目录已不存在，未见该目录下的测试进程 |

两个平台均先核对专用目录内容和进程路径，确认 `scratch` 已空。只删除已经核实的八个文件、整包、小文件及空目录。没有手删安装记录或服务锁。清理命令返回 0，随后另开连接检查原路径和相关进程。

### 两台均观察到的五个检查点

| [驱动源码](23-s50-native_test.go#L123) | 核验内容（包含测试退出时的断言） |
| --- | --- |
| [原件](23-s50-native_test.go#L194) | 候选和夹具的描述与清单正确。v0.1.4 两个程序副本的摘要、版本和变体匹配。旧程序只执行 `version`。 |
| [只读与授权](23-s50-native_test.go#L209) | 同一 rc.1 程序服务于两个合成副本。中英文列表可读，写入和错端口转换均被拒。拒绝授权后未发布升级目录，原服务仍可读。 |
| [共用锁与副本选择](23-s50-native_test.go#L248) | A 停止后 B 仍在运行，阻止替换与续办，rc.1 字节保持不变。B 停止后仍不能用错误副本推进 A 的任务。 |
| [离线替换与归属](23-s50-native_test.go#L263) | 同字节异文件即使提供 `--original` 仍被拒并保留。恢复同一专用文件后，由 rc.1 离线续办替换为 rc.2 夹具，安装记录的 `Pending`、`Cleanup` 和 `SavedID` 均已清空。替代文件保留，重复续办被拒。 |
| [显式转换](23-s50-native_test.go#L273) | 两副本均通过诊断、授权转换至格式 2、续办与再诊断。[退出断言](23-s50-native_test.go#L174)核对原物理目录、节点号、创建时间、单行历史及合成登录标记，[旧程序副本](23-s50-native_test.go#L192)摘要未变。 |

### 实机复跑命令

先按[材料核验步骤](../../../HANDOFF.md#next-t23)从留存包核对原件与归档，按上文分开传输、核验和解包。以下只列执行及复核段，工作目录是已核实的 `kit`，同级 `scratch` 已新建且为空。把 POSIX 段作为一个完整参数交给 `/bin/sh -c`。PowerShell 段使用 `powershell.exe -NoLogo -NoProfile -NonInteractive`。测试、复核和清理可分别建立连接，任何连接中断都要另查进程、输入及临时路径。

```sh
set -eu
umask 077
verify_s50_linux() {
    printf '%s  %s\n' \
        0590114897d8ef744c73ee941ac88098d3a5b986b2dfb6899376b21151b19b6b ../qa.tgz \
        3ba3912f343bcb26fdfb14bc36aa7c3d50a6ccd1e9248eb90763ac9731f70ef1 inputs.sha256 |
        sha256sum --strict -c -
    test "$(wc -l < inputs.sha256)" -eq 7
    sha256sum --strict -c inputs.sha256
}
verify_s50_linux
w="$(dirname "$PWD")/scratch"
test -d "$w" && test ! -L "$w" || exit 1
test -z "$(find "$w" -mindepth 1 -print -quit)"
rc=0
env -i HOME="$w" TMPDIR="$w" TMP="$w" TEMP="$w" TSDO_REMINDER_DIR="$w/reminders" \
    TSDO_S50_INPUT="$PWD" PATH=/usr/bin:/bin LANG=C.UTF-8 \
    ./native.test -test.v -test.run '^TestS50Native$' -test.timeout=150s -test.count=1 || rc=$?
verify_s50_linux
exit "$rc"
```

```powershell
$ErrorActionPreference = 'Stop'
function Test-S50Inputs {
    if ((Get-FileHash -Algorithm SHA256 -LiteralPath ..\qa.tgz).Hash -ne
        '73bbd90f6aaf3217772002ec15a87c3375231b5eecb17d19bce81fbe8bf3a226') { throw 'Archive' }
    if ((Get-FileHash -Algorithm SHA256 -LiteralPath .\inputs.sha256).Hash -ne
        'e73d37d93b6a1916fc47366201de16e5c92aa4d26179812b3c31e38eb0c23a18') { throw 'Manifest' }
    $items = @(Get-Content -LiteralPath .\inputs.sha256)
    if ($items.Count -ne 7) { throw 'Input count' }
    foreach ($item in $items) {
        if ($item -cnotmatch '^([0-9a-f]{64})  ([a-z.0-9]+)$') { throw 'Manifest row' }
        $expected = $Matches[1]
        $name = $Matches[2]
        if ((Get-FileHash -Algorithm SHA256 -LiteralPath $name).Hash -ne $expected) { throw 'Input changed' }
    }
}
Test-S50Inputs
$env:TSDO_S50_INPUT = (Get-Location).Path
$w = Join-Path (Split-Path -Parent $env:TSDO_S50_INPUT) 'scratch'
if (@(Get-ChildItem -LiteralPath $w -Force).Count -ne 0) { throw 'Scratch not empty' }
$env:TEMP = $env:TMP = $env:TMPDIR = $w
$env:HOME = $env:USERPROFILE = $env:LOCALAPPDATA = $env:APPDATA = $w
$env:TSDO_REMINDER_DIR = Join-Path $w 'reminders'
& .\native.test.exe '-test.v' '-test.run=^TestS50Native$' '-test.timeout=150s' '-test.count=1'
$code = $LASTEXITCODE
Test-S50Inputs
exit $code
```

### 正式验收边界

本次匿名 GET 再查 [rc.1 Release](https://api.github.com/repos/Tao31415/tsdo/releases/tags/v0.2.0-rc.1) 和[标签引用](https://api.github.com/repos/Tao31415/tsdo/git/ref/tags/v0.2.0-rc.1) 均为 HTTP 404，[旧版对照](https://api.github.com/repos/Tao31415/tsdo/releases/tags/v0.1.4) 为 200 且标签一致。尚未进入真实附件选择，不能据此判断 lite 缺同名附件。没有下载新版、创建发布或更改标签。

本次实机覆盖共用锁、离线替换和合成副本转换。[驱动的更新响应](23-s50-native_test.go#L217)来自封闭夹具。仍须使用同批四附件及未改旧更新器核验 full 原地升级、lite 缺件后另装，再核对双方历史、未同步操作、明确配对与重启。旧登录标记未变只能说明内容保留，完整访问审计、三端双语正反例、真实断电和独立审阅仍未完成。保留[原验收表](../acceptance.md#record-s50)全部结论。

<a id="s50-public-rc1"></a>
## Task 7 · rc.1 公开预发布与旧更新器实测（2027-01-02）

**[v0.2.0-rc.1](https://github.com/Tao31415/tsdo/releases/tag/v0.2.0-rc.1) 已按用户单独授权公开，Latest 仍为 v0.1.4。** 前文 404 与封闭响应均保留各自当时的范围。此次授权只涉及这个预发布版、对应标签、四个原附件和隔离升级。没有创建稳定版、代填审批或重建受验程序。[S50](../acceptance.md#record-s50) 仍待完整验收。

### 发布核验

- 在独立干净检出复核 [5361f5f 受验材料](#t23-materials)，22/22 项原件、4/4 项 QA 文件、安装脚本、三程序清单、候选记录与 `make -s verify-local` 通过。指定远端 main 和受验树一致，原标签、同名发布与草稿均不存在。
- 通过 `gh api` 指定 `target_commitish=5361f5f13c271d06c059d1c3b10f1856b55196a0` 创建本次预发布草稿，逐个上传原三程序和 `checksums.txt`，核对文件名、长度和 GitHub 返回的 SHA-256。只将该草稿设为 `draft=false`、`prerelease=true`、`make_latest=false`。发布说明含双语迁移指引和固定提交的安装脚本。
- 匿名读取标签引用、Release 及 Latest 均返回 200。标签直指受验提交，非草稿、预发布、恰好四附件，稳定版 ID 未变。命令行直连曾报 curl 35、28，资产 API 重定向后 TLS 失败。Windows 和 Ubuntu 下载探针分别报 curl 7 和 28。macOS 使用系统网络配置的临时 URLSession，禁用 Cookie、凭据存储及缓存，保持证书校验。四条公开下载链接匿名取得全部文件，逐一与原件逐字节相同。长度及散列同[受验材料表](#t23-materials)。

### macOS arm64 双路径

最初 Go 覆盖层键未匹配检出的物理路径，原测试第 486 行读取未准备的模拟驱动时报 `fixture read`。改用物理路径后，旧版查询经代理曾返回 403，直连时原离网规则导致 `no such host`。只调整旧版 update 进程的测试配置，允许系统解析和 HTTPS，保留旧登录数据读写及旧网套接字限制。元数据直连，下载沿用已有系统 HTTPS 代理。未改主机网络、信任设置、候选沙箱或旧程序。

沿用[合并后步骤](#s50-native-batch)准备两份原版程序副本、旧 Core 合成历史驱动和四份临时覆盖文件。旧驱动只执行 `seed`，不编译替代旧程序。先在临时 replay 目录应用 [Mac 覆盖层](23-s50-macos.patch)，再在同一临时目录用 `patch -p1` 应用[公开源测试差异](23-s50-public-macos.patch)（SHA-256 `2e0eeba5833baaa56f0f1d10dac2333d98145cbc07bfd7069fdef038268858a9`），随后复制到临时 extra 并生成覆盖映射。检出与映射用 `pwd -P` 确定物理路径。`TSDO_TEST_CANDIDATE` 指向经逐字核对的匿名下载目录，`TSDO_S50_LEGACY` 指向隔离测试根目录。`S50_OS_ROUTE` 仅在测试进程内传入原系统本机 HTTPS 代理配置，不记录连接值。不要对主工作树应用补丁。

```sh
go test -overlay "$work/overlay.json" -p 1 -race -count=1 -tags s50 -timeout=520s -run '^TestS50Legacy$' -v ./test
```

**TestS50Legacy 通过 21.63 秒，包耗时 24.000 秒。** 两份 v0.1.4 原程序副本分别在原端口启动，写入独有编辑和删除，两端停服后确认可重绑。旧版命令均显式传入原状态目录、端口、`TSDO_UPDATE_REPO=Tao31415/tsdo` 及 `--version v0.2.0-rc.1`。

| 步骤 | 观察 |
| --- | --- |
| lite 执行 update | 退出 1，明确报告该 Release 缺 `tsdo-macos-arm64-lite`，旧程序未变。将已核验的公开程序另装到独立程序目录，无 lite 别名，保留原副本和端口。 |
| full 执行 update --check 及 update | 检查退出 0，原件未变。实际升级退出 0，原路径物理文件已替换，内容与公开下载和留存原件逐字节相同。 |
| 转换和重启 | 中英文诊断、CLI/TUI/Chromium 受保护交互、拒绝授权、显式转换、旧版误开拒绝、离线写入和强制退出重开均通过。明确配对后再重启，两个成员、两份清单、4 条可见和 2 条删除一致。原目录、端口、节点、创建时间、历史前缀、旧来源及合成登录标记均保留。两个来源各 6 条操作连续，含未同步编辑与删除，每端仅 1 笔本机回执。 |

Windows 和 Ubuntu 的 [TestS50Native](#s50-native-results) 只覆盖版本检查、锁和夹具替换。两平台的[旧更新器实测及反例](#s50-public-native)单独记录。

<a id="s50-public-native"></a>
## Task 7 · Windows 与 Ubuntu 公开源双路径验收（2027-01-02）

### 受验范围

沿用[同一批完整原件](#t23-materials)，独立干净检出 `5361f5f13c271d06c059d1c3b10f1856b55196a0`，树 `1488c78d326aaa959f7f09d2d5e1eef4249c040c`，316 个跟踪文件。两份留存清单本身及 22/22、4/4 项均通过，六个 ZIP 解压内容分别与留存程序完全一致，安装脚本、外置记录、`make -s verify-local` 和三程序清单均通过。Mac 匿名读取预发布、标签和 Latest，核对标签所指提交、预发布标志、四附件名、长度和 SHA-256，四个公开下载均与留存原件逐字节相同。Latest 仍为 v0.1.4。没有发布、覆盖、替换受验材料或创建审批记录。

每台实机各用两份全新合成副本。用[旧接口写入工具](23-s50-public/writer/main.go)调用 v0.1.4 的 Core 和 LocalMux，以回环提供本地读写，不传入旧登录或同步后端。为避免旧网络后台接触日常设备，旧 CLI 只连接上述本机写入工具。旧版的 `version`、`edit`、`done`、`rm`、`ls --all`、`update` 和转换后误开检查均运行对应平台的原发布程序。旧写入工具退出并确认原端口已释放后才运行更新器。新服务由 rc.1 原程序启动，使用本机 [testrelay](../../../internal/testrelay) 和独立提醒目录。邀请只在测试进程内存中传递。每台各有一次明确配对，本轮未测 Windows 与 Ubuntu 互相配对或真实断电。

### 下载与选择

| 位置 | 故障或对照 | 处理及结果 |
| --- | --- | --- |
| Windows 11 AMD64，系统版本 26300 | 发布 API 状态 200，附件 302 后 curl 7 | 获取已有系统回环 HTTPS 代理，仅在本次取件和测试进程中使用。清单返回 200，257 字节，与原件一致 |
| Ubuntu 24.04 x86_64，非 root | API 状态 200，附件 302 后 curl 28。IPv4 重现，IPv6 返回 6。放宽原探针连接时间后，53.33 秒仍为 28 | 经用户授权临时用 SSH 在 Ubuntu 回环转送 GitHub 发布附件 HTTPS。只转送跳转目标时清单可取，但旧 full 在首跳报 EOF，用时 94.55 秒，Mac 受限入口计数为 0。将附件入口与跳转目标都纳入后，原程序校验成功 |
| 两台原版 full | `update --version v0.2.0-rc.1 --check` 返回 0，选中平台原名，文件身份和内容未变 | 直接用旧程序执行同一命令去掉 `--check`。返回 0，必须有与原件摘要相符的 `checksum ok`，无跳过校验警告，文件身份改变、路径不变，字节与公开原件完全一致 |
| 两台原版 lite | `update --version v0.2.0-rc.1` 返回 1，分别明确缺少 `tsdo-windows-x86_64-lite.exe`、`tsdo-linux-x86_64-lite` | 保留原文件和身份，把经核验的公开 full 写入另一程序目录。没有 lite 别名，没有共用文件身份。程序独立，状态目录和本地端口仍用原值 |

[更新检查](23-s50-public/runner/public_test.go)显式指定原目录、端口、英文和 `TSDO_UPDATE_REPO=Tao31415/tsdo`。旧版 lite、full 检查和发布 API 均直接访问。临时代理只供旧 full 实际下载使用，Ubuntu 入口只接收 `github.com` 和 `release-assets.githubusercontent.com` 的 443 端口 CONNECT，Mac 只中转字节，不终止 TLS。每次核对仅监听回环，结束后独立确认监听消失。未改系统网络、证书、凭据、系统 Tailscale 或用户安装。SCP 包内的 rc.1 只供手动另装和升级后校对，不能充当 full 原地更新的下载结果。

### 历史和副作用

- 每个旧来源各创建清单、保留项和待删项，双方共享前 3 条。原版 CLI 单独改标题、标完成、删除一项，各自停在本机 6 条、另一来源 3 条。转换前保留两份逐字节前缀，核对原节点、创建时间、目录身份和端口。受保护时两份清单、3 条可见，只读列表和拒写提示覆盖中英文。禁止建组，分别拒绝和中断转换，均未生成升级记录。
- 单独授权转换，检查服务已停、格式 2、完成后再次续办、原版误开拒绝。各自离线新增 1 项，再强制退出服务并重开。各端仍是独立副本，分别有 10 条操作。管理端建组发邀请，加入前两端都只看到 4 条待办。明确加入后才合并。
- 名单第 2 版，逐一核对成员标识、原节点和角色，清单 2 份、可见 4 条、删除 2 条。检查标题、完成、优先级、换行、归属和删除目标。两来源各从 1 连续至 7，重启后同样成立。再次启动后各自新增 1 条，两个方向分别同步到 8，最终可见 6 条、删除 2 条。对比两边全部操作、序号、ID、向量及旧 6 条的原始字段，含旧账号和地址。每端成功回执从 1 增至 2，只存在于本地来源。
- Windows 用[独占句柄](23-s50-public/runner/guard_windows_test.go)保护合成登录标记，两端前后第二次打开均遭共享冲突 32。Ubuntu 用[目录事件](23-s50-public/runner/guard_linux_test.go)先确认能看到正向读取，再检查观测期间的打开、访问和修改。两端登录目录及标记身份、目录时间和内容保持不变。Windows 不能从独占结果推断从未尝试读取，Linux 事件也不覆盖所有元数据查询。没有完成全系统访问审计。

<a id="s50-first-doctor"></a>
### Windows 首次停服诊断缺陷

**两份原副本的中英文首次 `doctor` 均退出 1，明确判为未完成检查。** Windows 上还用一份只含旧格式身份的最小隔离副本复现，`doctor` 两次用时 83、41 毫秒，报告 `Inspection incomplete`，中间的 `info` 用时 47 毫秒、返回 0 并提示 `upgrade-format`。该结果与下载无关。

[rc.1 的 Windows Identity](https://github.com/Tao31415/tsdo/blob/5361f5f13c271d06c059d1c3b10f1856b55196a0/internal/persist/identity_windows.go#L9) 将 Lstat 错误和链接一并返回为 ErrChanged。[停服检查](../../../internal/proc/maintenance.go#L350) 用 os.IsNotExist 区分没有 server.lock 和原锁异常，[doctor](../../../cmd/misc.go#L177) 因而不能完成检查。实测锁确实不存在，Core 检查返回 0 和 upgradeRequired，而 Identity 返回 ErrChanged、InspectStopped 报错。Ubuntu 同样条件下正常。用 rc.1 首次离网只读启动，在线诊断和正常停服后的离线诊断均退出 0，仍提示转换。由服务自然创建锁，未手工创建或删除锁。测试显式输出 DEFECT，驱动通过只表示捕获了该反例，不将首次诊断判为通过。[开发版修复](#s50-development)后已用 [rc.3 独立复验](#s50-rc3)。

Windows 早期的测试工具还遇到两处问题。首次共享冲突对照未取得预期结果，PowerShell 独立对照返回 32，改用原生 CreateFile 前后验证。旧版 `ls --all` 还需 [GET /lists](https://github.com/Tao31415/tsdo/blob/6cb6db9f6575f60bc426ed81ad1d11472bc357ec/cmd/todo.go#L77)，补入合成工具的允许列表。只调整测试，未重编旧发布程序或 rc.1。

<a id="s50-ubuntu-stop"></a>
### Ubuntu 重启后立即停服超时

同一批次旧 full 已自行验证下载且原路径字节正确，lite 已独立安装。首轮名单、历史、回执和停服均通过。重启读到既有名单和历史后立刻按原实例停服，连续两次在第二轮报 `stop bound instance`，用时分别为 57.89、57.37 秒。两次都未把失败当通过。工作目录为空，整包和六项输入未变，转发均已关闭。

[独立对照 TestS50ReopenStop](23-s50-public/runner/stop_linux_test.go)额外使用全新合成副本和本批 Linux 原程序，直接从已验证文件另装，未调用更新器。两组均先完成旧历史转换、配对、首次同步和停服。对照测试总耗时 221.02 秒，退出 1。保留两个分支各自的结论。

| 重启后的停服时点 | 实测 |
| --- | --- |
| `history` 只确认名单与已有历史 | 首轮 full 在 10,000 毫秒返回超时，追加探测报错，随后在额外 4 秒观察窗口内收到进程正常退出。整个分支 41.09 秒，失败。探测报错不能证明已停 |
| `sync` 双方新进程均已同步 | 每轮核对双方唯一对端的成员、来源、Online 和非空 LastOK，再停服并离线复核。4/4 轮成功，179.93 秒 |

[复核条件](23-s50-public/runner/public_test.go#L319)检查两个进程本次成功同步的状态。[停服](23-s50-public/runner/public_test.go#L154)仍用同一 `proc.Stop`、同一 10 秒预算，须等正常退出并重新绑定原端口，不补发请求。该超时是验收驱动调用的预算，产品 [stop 命令](../../../cmd/ops.go#L96)使用 5 秒。条件对照没有定位哪个退出阶段延迟，不能沿用早期 macOS 的 StateNew 结论。后续[定位与快速停服复验](#s50-development)在开发版上完成。原版正常路径能完成不消除此反例。

### 完整升级的最终运行

| 平台 | TestS50Public | 结论与限制 |
| --- | --- | --- |
| Windows 11 AMD64 | 58.64 秒，退出 0 | 旧 full 原地升级、lite 缺件后另装、转换、配对及重启后的双向写入均完成。首次离线诊断有 4 次预期外的退出 1，见[首次诊断反例](#s50-first-doctor)。此版本驱动没有新增的本次同步断言。 |
| Ubuntu 24.04 x86_64 | 107.19 秒，退出 0 | 同一批公开程序，首次配对后和随后两次重启均核对双方当次同步成功。最后两端各有两条仅本机可见的回执。首次离线诊断正常。此前的立即停服失败仍单列。 |

两个结果文件各含一次完整通过和重启后双向新增的断言。驱动退出时检查测试临时目录为空，解包的六项输入和归档在运行前后核对一致。按清单删除测试文件，再另开连接确认专用目录及相关进程均不存在，Ubuntu 的临时转发监听也已关闭。复查公开标签、Latest、四附件元数据和下载字节均与[发布核验](#s50-public-rc1)一致。

只在本机保留独立的验收包和筛选后的结果。根目录为 `$HOME/Downloads/tsdo-s50-public-qa/5361f5f13c271d06c059d1c3b10f1856b55196a0/`，四项清单 `SHA256SUMS` 自身 SHA-256 为 `98ffe13f048988f00f94978b56ad4bdda6f9eea3caa82581a42db5ee2a913920`。与旧版原件、新版附件及离线锁测试包分开保存。

| 文件 | 字节 | SHA-256 |
| --- | ---: | --- |
| `windows-amd64.tgz` | 41505007 | `9281cfe6bee2ed1075fc2bc01b6b3c10e5ceeb24cffe52a3d33d71b54ed71cfd` |
| `windows-amd64.txt` | 2081 | `a099d9c42bedc045808dddd0160c24dd7019a3d4c8d878d02a77176e7dfa6b2b` |
| `linux-amd64.tgz` | 41312836 | `2f8307bda9c46c5feeb1f336c5bc4c176472e2857eca492b8cad898548f154d1` |
| `linux-amd64.txt` | 1746 | `cf56af820ec958a4c811f6edcb86d8956a654bac2ccc2e395d62b17995e2e340` |

对照的失败记录单存于 `$HOME/Downloads/tsdo-s50-diagnostics/5361f5f13c271d06c059d1c3b10f1856b55196a0/linux-reopen-stop.txt`，1408 字节，SHA-256 为 `6bb5e00738cdbd73b85c4530d3e153d1839972c727ca9f53703612ad06b61a6a`。它不计入通过清单。以上测试文件均不用于发布。

### 留存与复验

[测试入口](23-s50-public/runner/public_test.go#L602)使用 Go 1.27.5，测试代码只在临时旧标签目录或新源码的 Go overlay 中编译。旧写入工具与验收驱动的源码、Windows 实跑版差异均位于 `23-s50-public/`。Windows 实跑早于 Linux 追加的停服细分与同步确认，保留[对应源码差异](23-s50-public/windows-replay.patch)，只应用到临时副本。两平台都核验重启后新增内容已双向传递。

复跑时 Mac 的逻辑路径 `/tmp` 与物理路径不一致，Go 曾成功生成未包含测试入口的程序。以下用物理路径检出并显式检查测试文件，再与实跑包比对。修正后两台的 writer 和 runner 全部逐字节相同。以下脚本只构建测试工具，不重建受验程序。

```sh
set -eu
# repo 指向本仓库，src 指向受验提交的独立干净检出，tmp 是专用空目录。
export GOPROXY=off GOTOOLCHAIN=local GOWORK=off GOFLAGS='-mod=readonly -p=1'
repo=$(cd "$repo" && pwd -P)
src=$(cd "$src" && pwd -P)
tmp=$(cd "$tmp" && pwd -P)
export repo src tmp
archive="$HOME/Downloads/tsdo-s50-public-qa/5361f5f13c271d06c059d1c3b10f1856b55196a0"
(cd "$archive" && test "$(shasum -a 256 SHA256SUMS | awk '{print $1}')" = 98ffe13f048988f00f94978b56ad4bdda6f9eea3caa82581a42db5ee2a913920 && shasum -a 256 -c SHA256SUMS)
test "$(git -C "$src" rev-parse HEAD)" = 5361f5f13c271d06c059d1c3b10f1856b55196a0
test -z "$(git -C "$src" status --porcelain=v1 -uall)"
test "$(git -C "$repo" rev-parse 'v0.1.4^{commit}')" = 6cb6db9f6575f60bc426ed81ad1d11472bc357ec
notes="$repo/.scratch/tailcat/issues/23-s50-public"
git -C "$repo" archive -o "$tmp/legacy.tar" 'v0.1.4^{commit}'
mkdir "$tmp/legacy"
tar -xf "$tmp/legacy.tar" -C "$tmp/legacy"
cp -R "$notes/writer" "$tmp/legacy/s50writer"
(cd "$tmp/legacy" && go mod verify)
for system in windows linux; do
  (
    export GOOS="$system" GOARCH=amd64 CGO_ENABLED=0
    export job="$tmp/$system"
    mkdir "$job"
    cp -R "$notes/runner" "$job/runner-src"
    suffix=
    if test "$system" = windows; then
      suffix=.exe
      (cd "$job/runner-src" && patch -p1 < "$notes/windows-replay.patch")
      test "$(shasum -a 256 "$job/runner-src/public_test.go" | awk '{print $1}')" = 742a739bf9423bc0eabe2ad996b0bf63d16f2dd9defcc099bd31dcde4073d88a
    fi
    cd "$tmp/legacy"
    go vet ./s50writer
    go build -trimpath -buildvcs=false -ldflags '-s -w' -o "$job/writer$suffix" ./s50writer
    cd -P "$src"
    python3 - <<'PY'
from pathlib import Path
import os, json
job = Path(os.environ["job"]).resolve()
files = {str(Path("test", p.name).resolve()): str(p)
         for p in (job / "runner-src").glob("*.go")}
assert not any(Path(p).exists() for p in files)
(job / "overlay.json").write_text(json.dumps({"Replace": files}))
PY
    go list -overlay "$job/overlay.json" -tags s50public -f '{{.XTestGoFiles}}' ./test | grep -qw public_test.go
    go vet -overlay "$job/overlay.json" -tags s50public ./test
    go test -p 1 -trimpath -buildvcs=false -overlay "$job/overlay.json" -tags s50public -ldflags '-s -w' -c -o "$job/runner$suffix" ./test
    for tool in writer runner; do
      tar -xOzf "$archive/$system-amd64.tgz" "$tool$suffix" | cmp - "$job/$tool$suffix"
    done
  )
done
```

如直接用留存验收包，无需编译。用本机复核清单，按平台 SCP 到独立空目录，先对长度和整包 SHA-256，再解到空的 `kit`，检查清单自身与其中六项。另建空的 `scratch`。测试进程用户、配置、临时及提醒目录全部指向该临时区，`TSDO_S50_INPUT` 指向 `kit` 的绝对路径。设置本次获准的回环 HTTPS 代理，原版更新器仅在实际 full 取件时使用，子进程单独限定环境。不要把旧登录目录或日常安装交给测试程序。

```powershell
& .\kit\runner.exe '-test.run=^TestS50Public$' '-test.v' '-test.count=1' '-test.timeout=700s'
```

```sh
./kit/runner '-test.run=^TestS50Public$' -test.v -test.count=1 -test.timeout=700s
# 以下为独立停服对照。history 的失败与 sync 的通过分别计证。
./kit/runner '-test.run=^TestS50ReopenStop$' -test.v -test.count=1 -test.timeout=420s
```

<a id="s50-development"></a>
## Task 7 · 发布前开发版的两项修复与实机复验（2027-01-02）

用户授权在当前工作树修复，并用实机回归。下面的开发版均从含未提交修改的工作树编译，版本为 `dev`。未改变受验的 `5361f5f`、原发布文件、标签、审批或场景结论。不能用开发版的结果抹去 rc.1 的两个反例。

### 首次只读检查

Windows 上修复前，`go test -c ./cmd` 的测试程序实跑 `TestUpgradeFormatDoctor`，中英文都报 `doctor exit 1, want 0`。独立检查确认缺锁、`persist.ErrChanged`、`InspectStopped` 失败。修复 [Windows Identity](../../../internal/persist/identity_windows.go#L10) 后，第一次 Lstat 失败保留系统错误，调用者可区分缺失和权限等其他错误。已看到的路径在 Open 前消失仍判为变化，链接仍拒绝。[离线检查](../../../internal/proc/maintenance.go#L350)仍核对目录和锁的前后身份。

[首次诊断与锁测试](../../../cmd/upgrade_test.go)核实首次检查不建锁、写入者在场时拒绝检查、正常退出后可查以及锁路径是目录时拒绝。Windows 11 独立测试程序选择 `TestUpgradeFormatDoctor`、`TestInspectStoppedLegacyLock`、`TestDoctorDoesNotInitializeReplica`、`TestMaintenanceDoctor` 及临时缺锁探针，连续三轮均通过。

### 启动期间停服

在 Ubuntu 单机回环中去掉旧版、下载和转换，两个正常副本配对、同步后同时处于停止状态。重新启动两端，核对第 2 版名单、两名成员及已有的一项待办，立即用原 10 秒预算停服。临时 `TestEarlyRestartStop` 第一次 9,952 毫秒成功，第二次 10,000 毫秒失败。Mac 同一测试两轮均为 51 毫秒。加入只提取函数名的阶段采样后，Ubuntu 再次于首轮超时。单成员对照也需 5,001 毫秒。

停服第 1 秒和第 6 秒，`Engine.Stop` 都在等发现循环结束。采样依次出现 `TailcatNet.ensure` 和 `ensureIssuer` 启动监听，底层仍在创建网络监视器、枚举接口或绑定套接字。与[早期 Mac 的空 HTTP 连接](#s50-shutdown)不同，已有区域信息时 Tailcat 的同步启动并不保证在取消时立即返回，原实现还会继续启动下一个监听器。

- [启动检查](../../../internal/netx/tailcat.go#L139)在每次监听前后检查请求和网络的存活状态。取消时关闭刚启动的服务，跳过后续启动，保留正常退出检查。首次修复后 Ubuntu 两轮分别为 3,102、3,552 毫秒，单成员 1,352 毫秒。独立进程六轮通过，full 仍需 4,589–4,708 毫秒。
- [回归用例](../../../internal/netx/startup_test.go)通过写入保护和节点信息回调控制取消时点。修复前两个分支均报 `continued to pairing after cancellation`。另一个测试复现 `shutdown repeated local interface lookup`。[节点信息刷新](../../../internal/netx/tailcat.go#L218)在网络存活时保存去掉旧账号的本机信息，关闭时用它清空隧道信息，避免再次枚举接口。仅请求取消时，后续有效请求仍能成功启动。正在执行的底层初始化仍需自行返回，未承诺对任意慢系统调用都能在 5 秒内结束。
- [停服确认](../../../internal/proc/replica.go#L180)仍须等实例退出并释放端口和写入锁。没有增加超时、重试停服或在快速停服前等待同步。未更改系统网络、外部服务或依赖。

### 独立进程复跑方法

[开发版回归](23-s50-public/development_test.go)沿用已验证的旧版写入工具和两份原始旧程序。只将公开程序用于第一次 `doctor` 的对照。另装开发版执行转换、配对、重启、停服和双向写入，不执行更新器。以下按平台分别设置 `GOOS` 为 `linux`、`windows`，从仓库根执行，`job` 是本次空目录的绝对路径。

```sh
set -eu
cd -P .
job=$(cd "$job" && pwd -P)
export job GOOS GOARCH=amd64 CGO_ENABLED=0
export GOPROXY=off GOFLAGS='-mod=readonly -p=1' GOTOOLCHAIN=local GOWORK=off
suffix=
if test "$GOOS" = windows; then suffix=.exe; fi
go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$job/dev$suffix" .
python3 - <<'PY'
import json, os
from pathlib import Path
base = Path('.scratch/tailcat/issues/23-s50-public').resolve()
job = Path(os.environ['job']).resolve()
src = (base/'runner/public_test.go').read_text()
assert src.count('h.Version == s50Tag') == 1
helper = job/'public_test.go'
helper.write_text(src.replace('h.Version == s50Tag', 'h.Version == "dev"'))
files = [helper, base/'development_test.go',
         base/'runner'/('guard_'+os.environ['GOOS']+'_test.go')]
overlay = {str(Path('test', f.name).resolve()): str(f) for f in files}
assert not any(Path(p).exists() for p in overlay)
(job/'dev.json').write_text(json.dumps({'Replace': overlay}))
PY
go list -overlay "$job/dev.json" -tags s50public -f '{{.XTestGoFiles}}' ./test | grep -qw development_test.go
go vet -overlay "$job/dev.json" -tags s50public ./test
go test -p 1 -overlay "$job/dev.json" -tags s50public -trimpath -buildvcs=false -ldflags='-s -w' -c -o "$job/runner$suffix" ./test
```

以每台的 `dev`、`runner` 和原验收包中的 `full`、`lite`、`writer`、平台原名 rc.1 共六个输入创建临时清单，Windows 程序带 `.exe`。传输与跑测分开，前后校验整包、清单与六项输入。沿用上方隔离环境，省去代理，只选择 `-test.run=^TestS50Development$`，单次执行、700 秒上限。两端首次配对并确认同步后先停服，再做六轮启动后立即停服。前三轮为原 10 秒驱动，后三轮为中英文产品命令的原 5 秒期限。耗时包括进程退出、重绑和离线检查。每轮核对 7/7 操作、删除、名单和回执。最后重启并确认本次同步，两端分别新增，核对 8/8、6 条可见、2 条删除、每端两笔本机回执。

### 两台实机的开发版结果

**两台实机各 6 轮，每轮各停两个副本，共 24 次立即停服全部通过。** 第 1–3 轮在历史核对后直接调用 `proc.Stop`，第 4–6 轮调用 `stop`，均未重试。下表每格为 full 来源副本、lite 来源副本的毫秒数，两者都运行开发版。计时从发起停服到退出、端口重绑及锁和身份检查完成。

| 平台 | 第 1 轮 | 第 2 轮 | 第 3 轮 | 第 4 轮 en | 第 5 轮 zh | 第 6 轮 en | 总耗时 |
| --- | --- | --- | --- | --- | --- | --- | ---: |
| Ubuntu 24.04 x86_64 | 1732 / 2305 | 1670 / 555 | 1726 / 2305 | 1731 / 2307 | 1732 / 2858 | 1672 / 558 | 87.05 秒 |
| Windows 11 AMD64 | 112 / 111 | 110 / 112 | 111 / 111 | 105 / 105 | 105 / 105 | 104 / 102 | 8.54 秒 |

- 两台都对每份旧副本的两种语言先运行 rc.1，再运行开发版。Windows 原程序四次退出 1，开发版四次退出 0，Ubuntu 两版均退出 0。每次都核对 `upgrade-format` 和日志正常提示或指定的原版失败提示，检查后锁仍不存在，旧数据未变。
- 两台完成独立转换、明确配对及首次同步。六轮均在读到历史后立即停服。最后又重启并确认双方当次同步成功，两端各新增一项，历史达到 8/8，旧来源字段、删除和回执均符合预期。没有依赖先前的同步成功时间替代重连。
- Linux 目录事件无异常，Windows 两份合成标记在运行前后的独占对照均返回共享冲突 32。整包和六项输入前后相同，工作目录为空。逐项删除归档和解包文件，另开连接确认两次测试的专用目录及匹配进程均不存在。这次测试没有设置网络转发。
- 驱动首版的 Linux 测试通过，用时 92.75 秒，12 次停服最大值 2,654 毫秒。Windows 首次在 0.03 秒报 `file identity`，原因是驱动持有独占句柄后又去读取标记的文件身份。改成先记录身份，再取得独占句柄，解锁后核验同一身份。上表为修正后同一源码驱动的结果。两平台的开发程序在该次驱动修正前后各自逐字节相同。

| 本次独立构建 | 开发程序 SHA-256 | 测试驱动 SHA-256 |
| --- | --- | --- |
| Linux | `6d9d65d360b0f1750da7dc3e782fbc790cfd52b74629873c5e56d36edfd2222a` | `bc185f69809161ee2cf732207e20cf3bab9ff7c27edf66f118b1746eb47dd982` |
| Windows | `ec261e2943abc7b2405668ab5e2a9cca7c0904de580278a3e3a0714c41c914f2` | `e17644e0ee0bb11c0b3f825ea5d7abcb729d0bac22c6053910055110dfb64d43` |

`5361f5f` 加本轮未提交产品改动，Go 1.27.5。构建后的源码摘要分别为 `internal/netx/tailcat.go` 的 `5ca337dd32d7bedd58ca1d373b62e78b26616c752c633ed2d3c058d6adddbadb` 和 `internal/persist/identity_windows.go` 的 `7bb41849d9c18b1929596990de894a51a3fe6e84097c35ad26f8e7b01d0b6cba`。本轮没有制作任何新发布候选，没有在开发版测试中替代公开下载，未修改[原验收表](../acceptance.md#record-s50)。按上方命令重新编译后，两平台的开发程序和测试驱动均与各自实跑文件逐字节相同。

<a id="s50-development-gates"></a>
### 工作树串行回归与原件复核

macOS arm64，Go 1.27.5。与[上批门禁](#s50-native-batch)使用相同的离线依赖和测试环境。所有全仓套件和 `make check` 均设置 `TSDO_TEST_CANDIDATE` 为已核验的原 rc.1 目录。该用例只证明原附件及安装器测试，修复的产品行为由源码测试和上表的独立开发版验证。

```sh
set -eu
export GOPROXY=off GOFLAGS='-mod=readonly -p=1' GOTOOLCHAIN=local GOWORK=off
export TSDO_TEST_CANDIDATE="$HOME/Downloads/tsdo-s50/5361f5f13c271d06c059d1c3b10f1856b55196a0/v0.2.0-rc.1/dist"
go test -json -count=1 -race -timeout=240s -run '^Test(TailcatStartupCancellation|TailcatShutdownInfo|UpgradeFormatDoctor|InspectStoppedLegacyLock|DoctorDoesNotInitializeReplica|MaintenanceDoctor|StopRequiresConfirmedExit|LocalShutdown.*|TailcatSyncAndRestart|OriginInfoRefreshesAfterPersistentTailcatStarts)$' ./cmd ./internal/netx
go test -json -count=1 -timeout=480s ./...
go test -json -count=1 -tags lite -timeout=480s ./...
go test -json -count=1 -race -timeout=600s ./...
go test -json -count=1 -race -tags lite -timeout=600s ./...
go test -json -count=1 -race -timeout=600s -tags 's15 s30 s39 s49' -run '^Test(S15|S30|S39|S49)' ./cmd ./internal/netx
go test -json -count=1 -timeout=600s -tags 'lite s15 s30 s39 s49' -run '^Test(S15|S30|S39|S49)' ./cmd ./internal/netx
go test -json -count=1 -race -timeout=720s -tags s39switch -run '^TestS39Switch$' ./test
make check
go vet -tags lite ./...
go vet -tags 's50 s15 s30 s39 s49 s39switch' ./...
go vet -tags 'lite s50 s15 s30 s39 s49 s39switch' ./...
go mod verify
go mod tidy -diff
gofmt -l .
git diff --check
```

仅统计测试事件，丢弃原始连接输出。下表各组已逐项比对启动与通过名单，未出现失败、跳过及重复。超时参数按测试包生效，表中用时为整组的实际耗时。

| 组别 | 有测试的包 | 顶层 | 含子测试 | 秒 |
| --- | ---: | ---: | ---: | ---: |
| 定向竞态 | 2 | 11 | 24 | 30.60 |
| 默认 | 19 | 380 | 1,046 | 392.80 |
| lite | 19 | 380 | 1,046 | 386.52 |
| 默认竞态 | 19 | 380 | 1,046 | 586.43 |
| lite 竞态 | 19 | 380 | 1,046 | 574.56 |
| 本机扩展竞态 | 2 | 15 | 35 | 116.00 |
| 本机扩展 lite | 2 | 15 | 35 | 98.42 |
| 受控切换 | 1 | 1 | 1 | 64.05 |

四套按包名、空格、顶层测试名、LF 排序拼接的 SHA-256 均为 `6e6db54e874f557901d3e7791175438b9b3b73a3eb626c05703aa6abe55db700`。对照上批 `passed.tsv`，原 377 个全部在内，增加 `TestInspectStoppedLegacyLock`、`TestTailcatStartupCancellation` 和 `TestTailcatShutdownInfo`。两个扩展组的顶层名单也相同。受控切换不能作为跨网恢复实测。

`make check` 通过，含 18 项 Node 测试，其他 vet、模块、格式和差异检查也通过。重新执行交接中的三份清单核对，22/22、4/4 和 4/4 全部通过。53 个场景的编号、标题与原状态一致。完整三端双语正反例、访问审计、专用设备真实断电、独立审阅及修复版本的正式升级验收在开发版测试结束时仍缺。

<a id="s50-rc3"></a>
## Task 7 · rc.3 在 Windows 11 和 Ubuntu 24.04 的正式升级验收（2027-01-02）

**本轮两台均通过，S50 整体仍待验。** 先在 Windows 11 AMD64（构建 26300、PowerShell 5.1）执行，再在 Ubuntu 24.04 amd64（非 root）执行。每台使用两个独立合成副本，在该机回环上配对。没有让两台机器互相配对。[rc.1 的首次诊断](#s50-first-doctor)和[立即停服超时](#s50-ubuntu-stop)仍是该版的失败记录。[开发版结果](#s50-development)单独保留。

| 平台 | TestS50PublicRC3 | 缺锁首次 doctor | 直接停服，10 秒 | CLI 停服，5 秒 | 重启后双向新增 |
| --- | ---: | --- | --- | --- | --- |
| Windows 11 | 115.75 秒 | 4/4 | 6/6，最长 112 ms | 6/6，最长 109 ms | 两端均为 8/8 |
| Ubuntu 24.04 | 134.98 秒 | 4/4 | 6/6，最长 2,855 ms | 6/6，最长 2,310 ms | 两端均为 8/8 |

### 受验原件

[rc.3 预发布](https://github.com/Tao31415/tsdo/releases/tag/v0.2.0-rc.3) 已在本轮之前完成，Release ID `507553344`，`draft=false`，`prerelease=true`。标签指向 [70212b2a6ea8490502e4639c6fd5151841d7c4a5](https://github.com/Tao31415/tsdo/commit/70212b2a6ea8490502e4639c6fd5151841d7c4a5)，树 `486a1494e5bd97e9a4dc5b100d3a8201d5ab6d80`，包含 [Windows 缺锁修复](https://github.com/Tao31415/tsdo/commit/5eb4088caf48c6a39d64443fe3a28546a6e31339)和 [Tailcat 取消启动修复](https://github.com/Tao31415/tsdo/commit/70212b2a6ea8490502e4639c6fd5151841d7c4a5)。[该提交 CI](https://github.com/Tao31415/tsdo/actions/runs/53292239666) 为 success。Latest 保持 v0.1.4（ID `477539585`）。本轮未重建发布程序、移动标签、改附件或再发布。

发布前在 macOS arm64 用 Go 1.27.5 独立构建两次，四附件和外置记录同版一致。`CGO_ENABLED=0`、`GOAMD64=v1`、`GOARM64=v8.0`、`-mod=readonly`、`-trimpath -buildvcs=false`、`-s -w`，内嵌描述、提交时间和仓库参数见外置记录。安装脚本来自[固定提交](https://github.com/Tao31415/tsdo/blob/70212b2a6ea8490502e4639c6fd5151841d7c4a5/install.sh)。发布后匿名下载过四个附件。本轮从干净检出运行 `make -s verify-local`，`Dirty=false`，核对 GitHub 返回的附件名、长度和摘要，将留存的四个匿名下载与原件逐字节比对。后两行只供核验，均不在附件内。

| 文件 | 字节 | SHA-256 |
| --- | ---: | --- |
| `checksums.txt` | 257 | `aced2793c1ca922b5202621e3e078306bb3d88fac17f4e36ef22261e00c9294c` |
| `tsdo-linux-x86_64` | 26079392 | `94cfb0eff8ed1a74dbb5d94edcb2e62fbbfb4a26332e428546dfa1e55f07183f` |
| `tsdo-macos-arm64` | 24133074 | `e72a565bc7b477cd463ff600683a764a9a818540c1175f2b748f665a86fd23f6` |
| `tsdo-windows-x86_64.exe` | 26214912 | `35d4785479304349bfdd99dd7466a675fb9630e9d486bb2e5b16c54c185870eb` |
| `install.sh` | 8516 | `ce47e7e9308b6b9f93d43d39a25207fbcad5b3bf421394dd278bad79dbcf6c20` |
| `dist.candidate.json` | 2720 | `fdc99bceb6521274e2a018ae6c2a145ad932e7f6d865ea86d6addab7b2e75f8f` |

<a id="s50-rc3-results"></a>
### 两条升级路径与历史核对

1. [旧版写入工具](23-s50-public/writer/main.go)只使用 v0.1.4 的 Core 和 LocalMux，无旧登录或同步后端。两个来源各生成清单和两条待办，共享各自前 3 条操作。v0.1.4 原版 full、lite CLI 分别改标题、标为完成、删除，停在 6/3 和 3/6。写入工具正常退出，原端口可重绑。保留原目录、原节点、创建时间和每个来源的旧字节。
2. [原更新器调用](23-s50-public/runner/public_test.go)使用 `TSDO_UPDATE_REPO=Tao31415/tsdo`，明确给出 `--state-dir`、`--local-port`、`--lang en`。先以旧 lite 执行 `update --version v0.2.0-rc.3`，退出 1，分别明确缺少 `tsdo-windows-x86_64-lite.exe`、`tsdo-linux-x86_64-lite`。保留旧 lite 文件及身份。旧 full 用同一命令加 `--check`，退出 0，平台名正确，文件未变。去掉 `--check` 实际从公开源下载，退出 0，输出与原件相符的 `checksum ok`，无跳过校验警告。原路径的文件身份更新，内容与受验程序逐字节相同。lite 在独立程序目录安装核验过的 full，无别名，未覆盖旧程序。包内候选只用于核验及另装。
3. 两个旧副本各在首次启动前执行 `--lang en doctor` 和 `--lang zh doctor`。每次均退出 0，报告日志正常并提示 `upgrade-format`。每次前后都没有 `server.lock`，原身份和历史文件未变。服务离网只读时及正常停服后再次双语诊断均成功。未手工创建或移除锁。
4. 旧格式下查看两份清单、3 条可见待办，核对未同步项，拒绝写入和建组。分别拒绝转换并在确认提示处中断，未发布转换记录。明确同意后服务保持停止，格式为 2。核对原节点与创建时间、完成后的重复续办、旧版误开拒绝。各自离线新增 1 项，再强制结束这两个合成服务并重开。每端各有 10 条操作，仍独立且无成员。发邀请后、接受前两端各只有 4 条可见待办。
5. 明确加入后才合并。核对同一组第 2 版名单、两个成员的标识、原节点、角色和确认状态。第一次合并及正常重启后均见 7/7、可见 4 条、删除 2 条、每端 1 条本机回执。正常路径还要求双方进程各自仅有一个对端，`Online` 为真、`LastOK` 非空，节点和成员与对方原身份一致。
6. 完成下方六轮后重新启动。先确认双方本次同步，再各新增 1 条，重新验证双向同步和名单。停服后逐条比对两边全部 16 条操作、ID、向量与连续序号。各来源前 6 条保持旧字段，含合成账号、地址、标题、完成状态、优先级、换行、清单归属和删除。第 7、8 条均为新增，无旧账号。最终每端两份清单、可见 6 条、删除 2 条，只有本机来源含两条回执。两份安装程序字节、旧 lite、原目录身份和端口检查通过。

### 六轮重启后立即停服

两端重启读到原名单和 7/7 历史后，依次停 full、lite 来源的服务。此处不等待本次同步、不补发停服请求。前 3 轮调用 [proc.Stop](../../../internal/proc/replica.go#L180) 的驱动预算为 10 秒，后 3 轮用 [CLI stop](../../../cmd/ops.go#L96) 的 5 秒期限。每格为 full / lite 毫秒数，计时包含进程退出、端口重绑、停服锁与身份核对。每轮两份磁盘历史与回执均复验。测得的最大值只适用于这两台机器和本批样本。

| 平台 | 1 | 2 | 3 | 4 en | 5 zh | 6 en |
| --- | --- | --- | --- | --- | --- | --- |
| Windows 11 | 112 / 111 | 111 / 111 | 111 / 112 | 109 / 105 | 106 / 107 | 104 / 104 |
| Ubuntu 24.04 | 1725 / 2305 | 1726 / 2855 | 1729 / 2310 | 1732 / 2310 | 1672 / 559 | 1730 / 2310 |

### 隔离、网络和清理

- 使用 fish 的 `ssh-win11`、`ssh-ubuntu24` 所指定的主机和端口，保留 SSH 主机校验。仅新建私有测试目录。发布 API 直连，旧 full 实际下载才使用回环 HTTPS 代理。Windows 使用系统已有回环入口。Ubuntu 通过临时 SSH 回环转发，仅允许 `github.com:443` 与 `release-assets.githubusercontent.com:443`，两类 CONNECT 各 1 次。转发未解密 TLS，未改网络、证书或系统服务。
- [Windows 独占句柄](23-s50-public/runner/guard_windows_test.go)保护两个合成登录标记，前后共 4 次对照均为共享冲突 32。[Linux 目录监控](23-s50-public/runner/guard_linux_test.go)先验证能观察到正向读取，随后两份目录均未报告受监控事件。目录与标记身份、目录时间、模式及内容检查通过。独占不能排除读取尝试，目录事件不能覆盖全部元数据访问。未使用真实登录材料。
- 整包在解包前核验长度及 SHA-256，运行前后核验归档、`inputs.sha256` 和全部六项输入，工作区为空。测试进程退出后再次核验，逐项清理本轮文件。另开连接复核两台专用目录和匹配进程均已消失，Ubuntu 与 Mac 的临时监听均关闭。
- 尚缺完整 CLI、TUI、Web 双语正反例、旧登录材料与旧网访问审计、专用设备真实断电和独立审阅。强制结束仅验证进程中断。Mac 的旧版公开源升级实测仍对应 [rc.1](#s50-public-rc1)。不更改 S30、S39 或 [S50 的验收状态](../acceptance.md#record-s50)，不生成 `acceptance.json`。

<a id="s50-rc3-replay"></a>
### 留存与复验

实跑包和脱敏结果单存于 `$HOME/Downloads/tsdo-s50-public-qa/70212b2a6ea8490502e4639c6fd5151841d7c4a5/`。清单 `SHA256SUMS` 自身 SHA-256 为 `ca99181a4817153620de64dfa3ea305ecfbe0b243341ed96796f527e4c9337c5`。包内为两个旧原件、平台 rc.3 原件、`checksums.txt`、写入工具、验收驱动和这六项的清单。以下均为验收文件。

| 文件 | 字节 | SHA-256 |
| --- | ---: | --- |
| `windows-amd64.tgz` | 40836491 | `0ac76c18bfe535845febe6cb66d89d0b0fba17c29b4d11a7637d8e73ffd9227f` |
| `windows-amd64.txt` | 3259 | `2945dd25ee946477f51b9d19ca0f14e16315271ef05e316b2b8a9a6649396bb2` |
| `linux-amd64.tgz` | 40632558 | `8d39787d240775d3d3d068d4cca8d79884c482cbf24e7fc9cedf3371868f62bd` |
| `linux-amd64.txt` | 3030 | `24dd11647514a90df44deb26f47831cd164e08444bccfa952aa1f9a3b1c92814` |

| 平台 | 包内 inputs.sha256 的 SHA-256 | runner 的 SHA-256 |
| --- | --- | --- |
| Windows 11 | `5d1152909c4ab4ad5f065d922fc05618c669d059e1fb42ea368ff640118fc54d` | `7d24528591a8f914349aef0e571a1276ac72a11599b20146661916d268595726` |
| Ubuntu 24.04 | `899e72b832f060fded04fbd439f83220d003d89ddd43c27ada1290e387cc1bcf` | `673f8e868713dd320a72808390822ac3617348ceba3f17f314c1c48bfa28d614` |

[构建脚本](23-s50-public/build-rc3.sh)只编译测试工具。它在临时副本对 [rc.1 驱动](23-s50-public/runner/public_test.go) 应用 [rc.3 补丁](23-s50-public/rc3.patch)，同时更换标签、提交、清单和平台摘要，移除对 Windows 失败的预期，加入[六轮立即停服](23-s50-public/development_test.go)及写入后的双端同步断言。两台都使用同一份补丁后源码，SHA-256 为 `47821f548c37eac65fc2abf59190ac6e6cfd6ab9023cc60916ccd9bee5ae176b`。只叠加对应平台的登录标记检查，不叠加旧 Windows 差异或开发版。`go list` 确认覆盖生效，两端 `go vet` 均通过。旧写入工具、full 和 lite 均与旧公开源验收包中对应文件逐字节一致。

从包含验收脚本的仓库根执行，`src` 为受验提交的独立干净检出。要求本机已有旧版 22 项材料、旧公开源 QA 四项、rc.3 六项及各自的留存清单。脚本先核对这三份清单本身及其所有条目。以下按本机 Go 1.27.5、Python 3 和相同压缩环境复跑，两份 tgz 分别与实跑包逐字节相同。换压缩环境须另核包内各项。

```sh
set -eu
rev=70212b2a6ea8490502e4639c6fd5151841d7c4a5
src=$(cd "$src" && pwd -P)
test "$(git -C "$src" rev-parse HEAD)" = "$rev"
test -z "$(git -C "$src" status --porcelain=v1 -uall)"
export GOPROXY=off GOFLAGS='-mod=readonly -p=1' GOTOOLCHAIN=local GOWORK=off
batch="$HOME/Downloads/tsdo-s50/$rev/v0.2.0-rc.3"
qa="$HOME/Downloads/tsdo-s50-public-qa/$rev"
(cd "$qa" && test "$(shasum -a 256 SHA256SUMS | cut -d' ' -f1)" = ca99181a4817153620de64dfa3ea305ecfbe0b243341ed96796f527e4c9337c5 && shasum -a 256 -c SHA256SUMS)
(cd "$src" && make -s verify-local DIST="$batch/dist" VERSION=v0.2.0-rc.3 REPO=Tao31415/tsdo)
out=$(mktemp -d)
sh .scratch/tailcat/issues/23-s50-public/build-rc3.sh "$src" "$out"
for system in windows linux; do
  cmp "$out/$system-amd64.tgz" "$qa/$system-amd64.tgz"
done
```

按[实机隔离步骤](#s50-public-native)上传对应包，先核验整包，再解至空的 `kit` 目录并核验清单和各项文件。`TSDO_S50_INPUT` 指向该目录的绝对路径，用户、配置、临时、状态与提醒目录指向另一空目录 `scratch`。在测试进程环境设置本次获准的回环 `HTTPS_PROXY`，`NO_PROXY` 包含回环与 `api.github.com`。旧更新器仅对 full 实际取件继承该路由。按 Windows、Ubuntu 的顺序各运行一次，避免将未匹配测试的退出 0 当作通过。核对测试名、PASS、首次诊断、12 条停服计时、双方同步以及最终历史断言。

```powershell
& .\kit\runner.exe '-test.run=^TestS50PublicRC3$' '-test.v' '-test.count=1' '-test.timeout=700s'
```

```sh
./kit/runner '-test.run=^TestS50PublicRC3$' -test.v -test.count=1 -test.timeout=700s
```

### 本批 macOS 补核

在 `src` 下临时覆盖 `test/release_candidate_test.go`，只将两处固定的 `v0.2.0-rc.1` 改为 `v0.2.0-rc.3`。安装器和候选检查通过 4 个顶层、含子测试 13 项。使用封闭下载响应。另在无覆盖层时执行定向竞态，11 个顶层、含子测试 24 项通过。两组均无跳过。以下 `work` 为另建的专用空目录。

```sh
set -eu
cd -P "$src"
work=$(cd "$work" && pwd -P)
export TSDO_TEST_CANDIDATE="$batch/dist" TSDO_STATE_DIR="$work/state" TSDO_REMINDER_DIR="$work/reminders"
python3 - "$work" <<'PY'
import json, sys
from pathlib import Path
work = Path(sys.argv[1])
src = Path("test/release_candidate_test.go").resolve()
data = src.read_text()
assert data.count("v0.2.0-rc.1") == 2
dst = work / src.name
dst.write_text(data.replace("v0.2.0-rc.1", "v0.2.0-rc.3"))
(work / "candidate.json").write_text(json.dumps({"Replace": {str(src): str(dst)}}))
PY
go test -overlay "$work/candidate.json" -json -count=1 -race -timeout=240s -run '^Test(ReleaseCandidate|Installer)' ./test
go test -json -count=1 -race -timeout=240s -run '^Test(TailcatStartupCancellation|TailcatShutdownInfo|UpgradeFormatDoctor|InspectStoppedLegacyLock|DoctorDoesNotInitializeReplica|MaintenanceDoctor|StopRequiresConfirmedExit|LocalShutdown.*|TailcatSyncAndRestart|OriginInfoRefreshesAfterPersistentTailcatStarts)$' ./cmd ./internal/netx
```
