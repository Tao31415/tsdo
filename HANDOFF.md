# tsdo · T23 / S50 交接（2027-01-02，rc.3 实机升级复验完成）

## 1. 当前总目标与验收标准

**本轮指定的 Windows 11、Ubuntu 24.04 双路径均通过。S50 整体仍待验。** [rc.3 正式升级验收](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-rc3)以 v0.1.4 原版 full 从公开源下载并原地替换，旧 lite 明确缺件后另装。沿用原副本与端口，保留身份、历史、删除、未同步修改与旧来源字段。授权前离网只读，授权转换后须另行配对。每台两个合成副本均完成重启后的双向新增和逐条复核。两台之间没有互相配对。

[原验收表](.scratch/tailcat/acceptance.md#record-s50)的 53 条结论不变。通过 48 条，S47、S48 仅合成和本机范围通过，S30、S39 部分通过，S50 待验。剩余取证见[第 4 节](#next-t23)。

## 2. 已完成改动清单

- [5eb4088](https://github.com/Tao31415/tsdo/commit/5eb4088caf48c6a39d64443fe3a28546a6e31339) 修改 [Windows Identity](internal/persist/identity_windows.go)，区分首次缺锁与已见文件后消失。[cmd/upgrade_test.go](cmd/upgrade_test.go) 增补 `TestUpgradeFormatDoctor`、`TestInspectStoppedLegacyLock`。
- [70212b2](https://github.com/Tao31415/tsdo/commit/70212b2a6ea8490502e4639c6fd5151841d7c4a5) 修改 [TailcatNet.listen 和 refreshInfoLocked](internal/netx/tailcat.go)，取消后停止启动监听，退出时复用本机信息。[internal/netx/startup_test.go](internal/netx/startup_test.go) 新增 `TestTailcatStartupCancellation`、`TestTailcatShutdownInfo`。
- [rc.3 预发布](https://github.com/Tao31415/tsdo/releases/tag/v0.2.0-rc.3) 在本轮前已公开。Release ID `507553344`，标签固定到 `70212b2a6ea8490502e4639c6fd5151841d7c4a5`，树 `486a1494e5bd97e9a4dc5b100d3a8201d5ab6d80`。Latest 仍是 v0.1.4，ID `477539585`。受验文件只认该批，后续文档提交与标签分开。
- 本轮新增 [.scratch/tailcat/issues/23-s50-public/rc3.patch](.scratch/tailcat/issues/23-s50-public/rc3.patch) 和 [build-rc3.sh](.scratch/tailcat/issues/23-s50-public/build-rc3.sh)。只在临时副本改 `checkDoctor`、受验绑定、`checkMergedDisk` 和 `TestS50PublicRC3`，保留旧版 writer、平台 guard、rc.1 的原失败对照及开发版驱动。旧批的 [Mac 补丁](.scratch/tailcat/issues/23-s50-macos.patch)、[Mac 公开源补丁](.scratch/tailcat/issues/23-s50-public-macos.patch)、[锁和离线替换驱动](.scratch/tailcat/issues/23-s50-native_test.go) 均按原批次保留。
- 同步 [T23 证据](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-rc3)、[计划](.scratch/tailcat/issues/23-release-candidate-plan.md#task-7--t23-scenario-matrix-documentation-and-final-gates)、[任务](.scratch/tailcat/issues/23-release-candidate.md)、[矩阵](.scratch/tailcat/issues/23-scenario-matrix.md)、[任务总表](.scratch/tailcat/README.md)、[S50 证据栏](.scratch/tailcat/acceptance.md#record-s50)、[英文](README.md)、[中文指南](docs/README.zh-CN.md)及本文件。未改产品代码、工作流、安装脚本、原件或审批。

## 3. 已运行验证与真实结果

- 发布前 macOS arm64、Go 1.27.5 独立干净检出两次 `make -s release-local verify-local`。同版三程序、清单及外置记录逐字节一致，Dirty=false。首次匿名合并元数据请求曾报 403，公开 API 随后返回 200。匿名下载四附件与留存文件逐字节一致。本轮重验标签、公开元数据、已下载的字节、安装脚本、外置记录和 `make -s verify-local`。安装与候选 13 项及定向竞态 24 项均通过，无跳过。[修复提交 CI](https://github.com/Tao31415/tsdo/actions/runs/53292239666) 成功。
- [Windows 实机](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-rc3-results)经 `ssh-win11` 验证，构建 26300、PowerShell 5.1，115.75 秒。缺锁首次中英文诊断 4/4，六轮立即停服 12/12，最多 112 毫秒。随后经 `ssh-ubuntu24` 验证 Ubuntu 24.04 amd64，非 root，134.98 秒。首次诊断 4/4，立即停服 12/12，最多 2,855 毫秒。两台均保持原驱动 10 秒和 CLI 5 秒期限，快速停服前不等重连，没有重试停服。
- 两台均核对当次同步、成员、节点和第 2 版名单。每台两个来源从 6/3 和 3/6，经离线新增和配对达到 7/7，重启后再次双向新增达到 8/8。每端最终两份清单、6 条可见、2 条删除和 2 条本机回执。合成标记检查通过，所有输入和整包前后不变，远端临时文件、进程与转发已清理并另行复核。两份测试包独立重建逐字节相同。
- [实跑命令、逐轮毫秒数及四项 QA 文件](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-rc3-replay)单列。`$HOME/Downloads/tsdo-s50-public-qa/70212b2a6ea8490502e4639c6fd5151841d7c4a5/` 的清单自身 SHA-256 为 `ca99181a4817153620de64dfa3ea305ecfbe0b243341ed96796f527e4c9337c5`。仅作验收留存。先前 [rc.1 的两处反例](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-public-native)、[开发版实跑](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-development)和 [Mac 的 rc.1 升级](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-public-rc1)不转计到 rc.3。

<a id="next-t23"></a>
## 4. 未完成事项与下一步第一条指令

1. 先按下面的只读命令确认交付批次，参阅[复验矩阵](.scratch/tailcat/issues/23-scenario-matrix.md#s50-设计与复验入口)。不要重新发布、构建受验程序或重复两台已完成的升级。旧版 22 项及旧 QA 4 项的核验入口在[实跑包构建脚本](.scratch/tailcat/issues/23-s50-public/build-rc3.sh)。

   ```sh
   set -eu
   git status --porcelain=v1 -uall
   rev=70212b2a6ea8490502e4639c6fd5151841d7c4a5
   test "$(git ls-remote origin refs/tags/v0.2.0-rc.3 | cut -f1)" = "$rev"
   batch="$HOME/Downloads/tsdo-s50/$rev/v0.2.0-rc.3"
   qa="$HOME/Downloads/tsdo-s50-public-qa/$rev"
   (cd "$batch" && test "$(shasum -a 256 SHA256SUMS | cut -d' ' -f1)" = f7558a7da1bc06fdd66381e27a92ca0b60484fc369b68800956a1cc5a6ef2c93 && shasum -a 256 -c SHA256SUMS)
   (cd "$qa" && test "$(shasum -a 256 SHA256SUMS | cut -d' ' -f1)" = ca99181a4817153620de64dfa3ea305ecfbe0b243341ed96796f527e4c9337c5 && shasum -a 256 -c SHA256SUMS)
   ```

2. 对照已确认的 Q1–Q346，在同一受验批次补齐 CLI、TUI、Web 中英文正反例，标明已测、未测及实际副作用。补旧登录材料和旧网访问审计。Windows 独占句柄、Linux 目录事件仅覆盖已说明范围。
3. 专用设备真实断电与独立审阅仍未完成。只能在另获授权、条件满足后执行相应测试。保留 S50 待验，不预填 `acceptance.json`。S30 接入点隔离、S39 双端断网重启及恢复前零接触另计。

## 5. 关键约束与已排雷结论

- 单会话串行，禁止子代理。用户授权本轮实机验收、文档提交、推送与 CI 检查。没有新发布、稳定版、替换附件、移标签、真实断电、系统网络改动、使用真实登录材料或修改日常安装的授权。
- 仅操作新建的隔离合成副本，不重访或再次清理旧测试路径。不记录真实身份、地址、邀请、凭据、转发参数或原始连接输出。程序锁和服务锁不能手工删除。不要把进程中断写作断电。
- 正常重启必须检查双方当次 Online、LastOK、节点及成员，再以双向新写入核实。快速停服只等原名单和历史可读，不能靠等同步、补发停服或延长时限绕开失败。底层操作仍须自行返回。
- 仅旧 full 实际取件时使用获准的回环 HTTPS 路由，发布 API 直连，保留 TLS 校验。PowerShell 5.1 的测试参数逐项引用。Mac Go overlay 用物理路径并由 `go list` 检查测试文件。

---

**历史附录**　以下内容保留原始设计、失败反例和验证清单。旧轮次的“下一步”及阈值均已失效，当前任务以上方五节为准。

<a id="t23-history"></a>
<details>
<summary>早期进度与各轮改动记录</summary>

**上一轮归档（rc.1 与开发版，已由顶部五节替代）**

### 1. 当前总目标与验收标准

**S50 仍待验。** 旧 full 原地升级，旧 lite 确认缺件后另装，沿用原副本和端口，保留节点、创建时间、历史来源、操作、删除与未同步修改。未授权不读取旧登录材料或联系旧设备。明确授权后才转换和配对，重启后核对当次同步、名单及连续历史。

[受验提交](.scratch/tailcat/issues/23-release-candidate-evidence.md#t23-materials)为 `main` 上的 `5361f5f13c271d06c059d1c3b10f1856b55196a0`。[rc.1 的四个原附件](https://github.com/Tao31415/tsdo/releases/tag/v0.2.0-rc.1)已经公开预发布，Latest 复核时仍为 v0.1.4。[Mac](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-public-rc1) 和 [Windows、Ubuntu](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-public-native) 均已完成原版双路径。rc.1 仍有两个实测反例。本次经用户明确授权在当前工作树修复并实机回归，**未提交、未发布**。[原验收表](.scratch/tailcat/acceptance.md#record-s50)未改，48 条通过，S47、S48 仅合成和本机范围通过，S30、S39 部分通过，S50 待验。

### 2. 已完成改动清单

- [internal/netx/tailcat.go](internal/netx/tailcat.go) 的 `TailcatNet.listen` 在每次启动监听前后检查取消，关闭取消期间启动的服务。`refreshInfoLocked` 复用最近采集的本机信息，在退出时清空隧道地址，不再重复枚举网卡。保留原有停服确认、超时和目录锁。[internal/netx/startup_test.go](internal/netx/startup_test.go) 新增 `TestTailcatStartupCancellation` 和 `TestTailcatShutdownInfo`。
- [internal/persist/identity_windows.go](internal/persist/identity_windows.go) 的 `Identity` 区分初始缺失和 Lstat 成功后文件消失，继续拒绝链接。[cmd/upgrade_test.go](cmd/upgrade_test.go) 的 `TestUpgradeFormatDoctor` 和 `TestInspectStoppedLegacyLock` 覆盖首次检查不建锁、写入者占锁、正常释放与错误文件类型。
- [.scratch/tailcat/issues/23-s50-public/](.scratch/tailcat/issues/23-s50-public/) 中的 `writer/main.go`、`runner/public_test.go`、`runner/guard_linux_test.go`、`runner/guard_windows_test.go`、`runner/stop_linux_test.go` 和 `windows-replay.patch` 保存本批旧 Core 写入工具、双路径驱动、标记检查、停服对照和 Windows 原驱动差异。`development_test.go` 单独验证开发版。只在隔离目录用 Go overlay 运行。
- [.scratch/tailcat/issues/23-release-candidate-evidence.md](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-public-native) 记录公开源、失败、复现、清理及[本轮工作树复验](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-development)。同目录 [23-scenario-matrix.md](.scratch/tailcat/issues/23-scenario-matrix.md#scenario-tests)、[23-release-candidate.md](.scratch/tailcat/issues/23-release-candidate.md) 和 [23-release-candidate-plan.md](.scratch/tailcat/issues/23-release-candidate-plan.md#task-7--t23-scenario-matrix-documentation-and-final-gates) 同步边界。保留本文件附录 Q1–Q346 和历史验证。接手时已有的 `23-s50-macos.patch`、`23-s50-public-macos.patch`、`23-s50-native_test.go` 未改。

### 3. 已运行验证与真实结果

- 本轮独立干净检出核对提交和树，`make -s verify-local`、候选记录、固定安装脚本、六份旧 ZIP 和两版 22 项原件均通过。原锁测试包等 4 项通过。匿名复核预发布、标签、Latest 和四附件实际字节一致。上轮 [TestS50Native](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-native-results) 只验锁与离线替换。
- **原版升级。** 前轮留下的 `TestS50Public` 最终结果已核对并留存，Windows 11 为 58.64 秒，Ubuntu 24.04 为 107.19 秒。本次接手时 Ubuntu 成功文件已经写出，无须重复下载升级。两平台的旧 full 实际下载、校验并原地替换，旧 lite 明确缺件后独立安装。转换、配对、重启、再次双向写入达到 8/8。旧 CLI 在无旧网络后端的 v0.1.4 写入工具上操作合成历史。Mac 的原版测试和两台的合成回环范围不同。
- **失败反例。** Windows 旧副本首次 `doctor` 在缺锁时中英文都退出 1，源码测试报 `doctor exit 1, want 0`。Ubuntu 首跳曾报 `EOF`，使用获准的临时 HTTPS 转发后下载成功。两次重启读到既有历史后立即停服报 `stop bound instance`。独立 `TestS50ReopenStop/history` 中 full 10,000 毫秒超时，后续正常退出。等待双方本次同步的 `sync` 分支 4 轮通过。精简测试已定位到取消后仍继续启动 Tailcat 监听，另查出停服时重复查询本机接口。
- **修复后的开发版。** Windows 缺锁和诊断专项三轮通过。两平台各自的 `TestS50Development` 对两份旧副本对照 rc.1 和开发版的首次中英文诊断，开发版均成功。每台六轮立即停服，前 3 轮使用驱动原 10 秒，后 3 轮直接使用 CLI 原 5 秒。Ubuntu 总耗时 87.05 秒，单次最多 2,858 毫秒。Windows 总耗时 8.54 秒，最多 112 毫秒。两台最后均重连、双向新增并复验 8/8 和每端两条本机回执。整包及六个输入前后无变化，专用目录与进程、临时转发均已清理。
- **本机回归。** [命令、名单与结果](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-development-gates)含定向竞态 24 项，四套全仓各 19 个包、380 个顶层、含子测试 1,046 项，无跳过。相比上批只有 3 个新增顶层测试。扩展各 35 项、受控切换 1 项、`make check`、18 项 Node 测试、vet、模块和格式检查均通过。用物理路径复跑独立 QA 编译，避免 Mac 的 `/tmp` 别名导致覆盖层失效，两平台旧版写入工具、公开源驱动、开发程序和开发版驱动共 8 个文件均与各自实跑文件逐字节相同。
- **留存位置。** 下方三份清单均已重验。失败对照另存 `$HOME/Downloads/tsdo-s50-diagnostics/$pin/linux-reopen-stop.txt`，见[停服记录](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-ubuntu-stop)。不混入通过清单或发布附件。


### 4. 未完成事项与下一步第一条指令

1. 接手先读[工作树修复及结果](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-development)，核对工作树、HEAD 和三个互相独立的留存目录。下列命令只复核本批原件。不要用工作树重新生成 rc.1。

   ```sh
   set -eu
   git status --porcelain=v1 -uall
   pin=5361f5f13c271d06c059d1c3b10f1856b55196a0
   test "$(git rev-parse HEAD)" = "$pin"
   batch="$HOME/Downloads/tsdo-s50/$pin"
   qa="$HOME/Downloads/tsdo-s50-qa/$pin"
   (cd "$batch" && test "$(shasum -a 256 SHA256SUMS | awk '{print $1}')" = 73f1c90c7f7997639eecaadd226ff8a62c075ee4e33effcd8a369934a1ba26e9 && shasum -a 256 -c SHA256SUMS)
   publicqa="$HOME/Downloads/tsdo-s50-public-qa/$pin"
   (cd "$qa" && test "$(shasum -a 256 SHA256SUMS | awk '{print $1}')" = cf67f50d63d10db9d5d35a905b01d38a19602027ff96f877b28dba632f899e70 && shasum -a 256 -c SHA256SUMS)
   (cd "$publicqa" && test "$(shasum -a 256 SHA256SUMS | awk '{print $1}')" = 98ffe13f048988f00f94978b56ad4bdda6f9eea3caa82581a42db5ee2a913920 && shasum -a 256 -c SHA256SUMS)
   ```

2. 两项修复仍在本地，后续如获授权，按新的提交和新批次重新绑定受验文件，再复验正式升级和两个反例。原版的 `TestS50Public` 固定断言 Windows rc.1 的缺陷，只能用于该批。开发版测试不运行更新器。真实发布验收要按新批次调整校验和预期，不能把开发版结果计入已发布版本。
3. 三端完整双语正反例、旧登录材料及旧网访问审计、专用设备真实断电与独立审阅仍缺。仅在另获授权且外部条件满足时做 S30 接入点隔离、S39 双端断网重启及恢复前零接触。不要用回环、进程中断或重跑已完成的本机测试替代实机条件。

### 5. 关键约束与已排雷结论

- 禁止子代理，全程单会话串行。按最新 85% 规则交接。此次用户明确选择“直接修复当前工作树并做实机回归，不提交、不发布”。未授权暂存、提交、推送、PR、打标签、其他发布、审批或更改验收状态。不得预填 `acceptance.json`。
- 仅使用获准的 fish `ssh-win11`、`ssh-ubuntu24` 对隔离合成副本做实机验证。所有本次远端临时文件及监听均已清理。不要再次清理旧路径。不得改变系统网络、关闭 TLS 校验、改凭据、联系其他主机或断电。不记录用户身份、真实地址、邀请或连接原文。
- 读到历史不能证明本次进程已重新同步。正常升级核对双方当前成员、节点、Online 及 LastOK，快速停服单独测，两者都不能放宽超时或自动重试。运行中的底层系统调用仍须等它返回。服务锁和安装记录不能手删。只在独立临时检出和复制件上验证公开程序。公开附件、外置记录与测试包分开保存。

---

**上轮交接（2027-01-02）**　T23 Task 7 目标是保留原副本身份、名单、逐条历史和未同步修改，按 53 条场景核对旧 full 原地升级与旧 lite 手动重装。两版独立重建、四套全仓实际用例比对、扩展回归、新增 Q344 断点及两套 S50 脚本均已完成。当时安排的证据与矩阵整理已在本轮完成。本批文件绑定和通过用例在第 3 节，勿套用旧批次。用户主动要求交接。仅本机复验，S50 待验。原记录仍为通过 48 条、仅合成与本机范围通过 2 条、部分通过 2 条、待验 1 条。

**上轮进度（2027-01-02）**　T23 Task 7 收尾复核。上一轮第 3 节已记录 info 修复后的四套全仓通过，原第 4 节的“正在复跑”已过期。本轮已独立重建并核实[最终 rc.1](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-conversion)的六项文件绑定，安装与候选检查 13 项通过。静态检查、外平台编译、独立重建及矩阵已复核。Q344 已复现四处专用副本误删并修复，首轮更新包回归通过。共用安装进程中断首轮通过，追加断言复现仅清理仍报已更新，已修复。重建后定向、安装与候选检查通过。两套 S50 脚本已通过，make check 与四套全仓均通过，最终静态检查、交叉编译与独立重建通过。补核场景对应的本机扩展标签与取证入口。仅本机复验，S50 待验，53 条结论不变。

**上轮首次转换（2027-01-02）**　正在执行第 4 节的 T23 Task 7 首次转换中断复验。已核对分支与 197 项本地改动，在新临时目录构建候选和旧标签驱动。中英文中断链、三次接纳和旧身份封存后的六类变化均首轮通过。身份已替换的三个未启用窗口、八种材料异常与原件复位均已通过首轮，新增离线诊断断言复现中英文同时提示首次转换和续办。已修复，另一空目录的独立候选已通过上述三平台校验和中英文实测。已补封存后见证前、见证后的六类变化及外来授权。两套脚本、候选与定向回归、make check 及四套全仓均通过。静态检查、外平台编译及独立重建比对已通过。已用候选程序复验 Q247 十种矛盾组合，两种语言各十例通过。附加 info 断言复现同类提示错误，上一批程序及四套门禁只对应 doctor 修复。info 已修复并在新目录重建。最终候选双语定向、兼容程序续办、两套脚本与安装检查均通过。[文件与对应范围](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-conversion)已更新。最终 make check 与四套全仓已通过，收尾复核文件与文档。S50 待验，53 条原结论不变。

**上轮进度（2027-01-02）**　在保留副本身份、成员名单、逐条历史和未同步修改的前提下完成 T23 Task 7，按原 53 条场景和正式受验原件逐项核对。上轮 TestS50LegacySync 的停服超时已定位并修复，[本次候选实测](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-shutdown)含修复前反例、24 轮连续复验、共享程序的两个副本、中英文停服和四套全仓。下一步见第 4 节，优先补真实候选首次转换中断及显式续办。S50 待验，原 53 条结论未变。以下“本轮”“下一步”等仅描述各自当时的进展。

**上轮进度（2027-01-01）**　已按上次第 4 节完成本机 Q330、Q333 与附加项。[实测与候选绑定](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-boundaries)涵盖三端原文、完整请求、两进程交错、历史分页、页面断连、维护恢复中断和 14 页历史换代。修复 TUI 发送前超限后无法改正草稿，以及提交接口未明确提示大小限制的问题。四套全仓和复跑均通过。S50 仍待验，原始旧发布程序、正式受验包及外部实机条件仍缺。下一轮按第 4 节继续补实际旧版大响应互操作，以下同日各轮为历史记录。

**上轮三端联测（2027-01-01）**　[三端交错、写入中断和卸载复验](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-clients)已完成本机范围。修复清理后的过期结束确认、TUI 清理提示不完整和 Web 存储被阻塞后的迟到操作。当前仍缺独立发布原件、干净受验提交、真实断电与若干实机条件。S50 待验，53 条原记录未改。接手先读第 4 节，下文同日旧进度按历史理解。

**上轮进度（2027-01-01）**　在不更改原副本身份、名单、逐条操作与未同步修改的条件下完成 T23 Task 7，最终以原始旧程序、绑定的受验文件和 53 条场景的逐项正反例验收。本轮已完成 [旧标签升级及本机三端演练](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-local)，含强制退出、旧版误开和重新配对。未取得原始发布附件或正式受验包。**S50 仍待验。下一步先补本机跨端查证和独立存储的可复现测试**，详见第 4 节。未改变 53 条验收状态。以下原时间线留作历史依据，同日冲突以本段为准。

**当前任务（2027-01-01）**　[实施计划](.scratch/tailcat/issues/23-release-candidate-plan.md) Task 1–6 本地范围及本轮维护、离网只读、首次显式转换、历史接纳、可信意图恢复通过本机定向和四套全仓回归。**显式换代、旧代次查证和缺失范围已有本机实现。下一步按 [复验矩阵](.scratch/tailcat/issues/23-scenario-matrix.md) 做 Task 7 真实旧程序升级和三端复验。** 目标是保留原副本、节点、名单、逐条历史和未同步修改，转换中断不越权，旧提交不重发，正式验收以原始程序和实际受验包为准。[候选记录](.scratch/tailcat/issues/23-release-candidate-evidence.md)中已补本轮本地候选，未提交工作树不能用于正式发版，正式复验须重建并绑定原件。以下本轮记录优先于历史描述。

[T23](.scratch/tailcat/issues/23-release-candidate.md) 的 Q1–Q346 已确认。产品验收仍以 [S50](docs/tailcat.md#s50)、[场景总表](.scratch/tailcat/acceptance.md#record-s50) 和 T23 为准。当前 S50 待验，局部回归不计为产品通过。以下保留既有真机验收基线。

在保留组身份、名单与逐条历史的前提下完成免登录双向同步的 53 条验收。T07/T10 的开发已按用户决定标记完成，首版仍差 S30 的 Wi-Fi 接入点隔离、S39 的双端断网重启恢复及依赖 T10 的 S50 升级。

2026-12-31，按用户指令用 fish 的 `ssh-fedora44` 连接 Fedora 44 WSL，和本机 macOS arm64 联测。[S30 异网回退](.scratch/tailcat/issues/07-nearby-pairing.md#fedora-异网回退)和 [S39 跨网直连、仅中继与路径切换](.scratch/tailcat/issues/10-reconnect.md#fedora-跨网切换)通过。两网段不互通组播，没有 Wi-Fi 接入点隔离的独立证明，也无法满足双端断网时仍能跨机发现的条件。不要把这两项标成通过。当前 [53 条记录](.scratch/tailcat/acceptance.md)为通过 48 条、仅合成与本机范围通过 2 条、部分通过 2 条、待验 1 条。

### 历史改动清单

### 本轮 T7 证据整理与逐场景映射（2027-01-02）

接手分支 `test/t03-group-boundaries`，基线 `f1159d9`，199 项工作树变更（80 修改、3 删除、116 未跟踪），暂存区为空。收尾状态仍为 199 项。对照接手时的文件内容摘要、模式和状态，仅以下 8 个文件发生变化。

- `.scratch/tailcat/issues/23-release-candidate-evidence.md` 增加 `s50-managed` 与 `s50-managed-recheck`，保留早期各批次。`TestS50ManagedReplacement` 和 `TestS50ManagedOriginal` 分别记录四处中断和四类专用副本状态，区分候选 CLI、封闭响应、共用运行锁和合成能力缩减。
- `.scratch/tailcat/issues/23-scenario-matrix.md` 的 `scenario-tests` 列出 S01–S53 每行的原记录、原文、观察点、反例、测试源码与原状态。另列扩展辅助检查，拆分 Q341–344。`.scratch/tailcat/issues/23-release-candidate.md` 与 `.scratch/tailcat/issues/23-release-candidate-plan.md` 同步本机范围和缺口。仅勾选 Task 7 的矩阵编制步骤，未勾选正式验收。
- `README.md` 和 `docs/README.zh-CN.md` 同步受管理更新的来源、能力、原件、归属冲突与清理。中文历史版本标题保留旧锚点。`internal/api/web/submission.js` 仅删除文件末尾多余的一个 LF，未改 JavaScript 逻辑。
- `HANDOFF.md` 更新第 1–5 节及本批运行和清单锚点。`docs/tailcat.md` 与 `.scratch/tailcat/acceptance.md`、测试、安装器、构建脚本、现有 dist 和日常安装均未改。未暂存、提交、推送、访问远端、审批或发布。

### 上轮 T7 受管理安装与场景复核（2027-01-02）

分支 `test/t03-group-boundaries`，基线 `f1159d9`。接手 199 项变更（80 修改、3 删除、116 未跟踪），暂存区为空。已更新本文件第 1–5 节。使用全新临时目录，未改原 dist 和日常安装。交接前核对工作树文件内容与模式，只有本文件和下列测试文件相对接手时有变化。未修改本批 T23 证据、计划、矩阵或验收状态。

修改 `test/s50_update_darwin_test.go`，TestS50ManagedOriginal 增加显式重取、清单正确但程序字节错误、按记录中的来源取回原件、用户原件及记录收尾检查。TestS50ManagedReplacement 和 interruptInstall 补清理已移除专用副本、记录替换受阻后的原地续办。仅 s50 标签下的 macOS arm64 测试，未改产品代码。原有 test/testdata/s50.sh 已包含这两个入口，无需修改脚本。

### 上轮 T7 证据复核（2027-01-02）

分支 `test/t03-group-boundaries`，基线 `f1159d9`。接手时 198 项变更（80 修改、3 删除、115 未跟踪）。已更新根 `HANDOFF.md` 和 `.scratch/tailcat/issues/23-release-candidate-evidence.md` 的最终 rc.1 门禁与复核范围。只使用新建临时目录，现有 dist 和日常安装未动。

新增 `internal/update/installation_test.go` 的 TestUpdateManagedSavedOwnership，覆盖替换前、停服前和清理阶段的同字节文件替换，以及已安装程序变化和两种正常收尾。

修改 `internal/persist/{file,identity_unix,identity_windows}.go` 的 PublishIdentified、fileIdentity，从写入句柄取得文件身份。修改 `internal/update/installation.go` 的 readInstallation、save、stage、publishInstallation、finish 和 cleanup，绑定本次专用副本，核对已安装程序，保留被换的文件。修改 `test/s50_darwin_test.go` 的 startVersion 供不同候选复用。

新增 `test/s50_update_darwin_test.go` 的 TestS50ManagedReplacement、TestS50ManagedOriginal、s50Release、interruptInstall。用封闭响应与真实回环停服准备安装，候选进程离线续办。修改 `test/testdata/s50.sh` 接入。修改 `internal/update/update.go`、`cmd/update.go`、`internal/i18n/i18n.go` 的 Result.CleanupOnly、newUpdateCmd 与中英文清理提示。

### 上轮 T7 首次转换中断（2027-01-02）

分支 `test/t03-group-boundaries`，基线 `f1159d9`。已接手 197 项变更，新增 `test/s50_conversion_darwin_test.go` 的 TestS50LegacyConversion、interruptConversion、conversionFiles、checkProtectedConversion、checkStopped。修改 `test/s50_shared_program_darwin_test.go` 抽出 s50LegacyReplicas，`test/testdata/s50.sh` 纳入新用例。仅在隔离目录准备旧标签驱动和本机候选，不使用日常安装及现有 dist。

- 修改 `test/s50_darwin_test.go` 的 upgradePrompt、`test/s50_shared_program_darwin_test.go` 的 confirmUpgrade，在真实接纳提示后引入变化。修改 `test/testdata/s50legacy/main.go` 的 extendHistory，以旧 Core 追加本机、原有远端及新来源。新增 TestS50LegacyConversionAdjustment、TestS50LegacyConversionSealed、TestS50LegacyConversionSwitched、TestS50LegacyConversionLoss。

- 新增 `cmd/upgrade_test.go` 的 TestUpgradeFormatDoctor、`test/s50_conversion_darwin_test.go` 的 checkConversionDiagnostics。修改 `internal/core/check.go` 的 Inspection、Inspect，`cmd/misc.go` 的 newDoctorCmd。仅对健康的待升级副本建议首次升级。转换受保护时仅展示可核验的阶段，不授予执行资格。

- `test/s50_conversion_darwin_test.go` 的 TestS50LegacyConversionContradictions 以同一任务实际生成的原件组合出十种矛盾状态。更新 `README.md`、`docs/README.zh-CN.md`、`docs/architecture.md`、`.scratch/tailcat/issues/23-release-candidate.md`、`23-release-candidate-plan.md`、`23-release-candidate-evidence.md`、`23-scenario-matrix.md` 和本文件。

- 更新 `cmd/ops.go` 的 newInfoCmd，核对转换依据后再给出升级提示。与 `cmd/misc.go`、`cmd/upgrade.go` 共用 printConversionPhase，实际进程同时检查 info 与离线 doctor。

- `test/s50_shared_program_darwin_test.go` 新增 TestS50LegacyCompatibleResume，`test/testdata/s50.sh` 在脚本临时目录独立构建 v0.2.0-rc.2 同源码兼容夹具。原候选仍为 v0.2.0-rc.1，未打标签。

### 上轮 T7 本机停服与共用程序（2027-01-02）

分支 `test/t03-group-boundaries`，基线 `f1159d9`。接手 195 项，现在 `git status --porcelain=v1 -uall` 为 197 项（80 修改、3 删除、114 未跟踪）。仅新增两个测试文件，其他既有工作树改动保留。没有暂存、提交、推送、PR、标签、远端访问、审批或发布。未变更验收结果。

- `cmd/server.go` 的 serveLocal、closeUnstartedOnShutdown 仅在本机 HTTP 停服时关闭等待首个请求头的连接，兼顾监听关闭后迟到的 StateNew。原生 Shutdown 继续排空已开始的请求。新增 `cmd/server_test.go` 的 TestLocalShutdown、TestLocalShutdownLateAccept，使用真实 Serve、net.Pipe 和 synctest 事件屏障覆盖空连接、部分请求头、正常写完、真正卡住及关闭时刚接入。
- `test/s50_clients_darwin_test.go` 的 TestS50LocalShutdown 和 `test/testdata/s50clients.sh` 增加 SIGTERM、英文 stop 和中文 stop，核对退出码及重启后的原记录。`test/s50_sync_darwin_test.go` 的 TestS50LegacySync 在停服前标明发送端或接收端和第几次启动，不输出身份或地址。
- `test/s50_darwin_test.go` 的 upgradePrompt、interruptPrompt 共用真实确认时点。新增 `test/s50_shared_program_darwin_test.go` 的 TestS50LegacySharedProgram、confirmUpgrade 和修改 `test/testdata/s50.sh`。两份旧历史在同一份受管理安装下核对错端口、旧确认、另一实例仍可写、锁与重启历史。
- `docs/architecture.md`、`.scratch/tailcat/issues/23-release-candidate.md`、`.scratch/tailcat/issues/23-release-candidate-plan.md`、`.scratch/tailcat/issues/23-release-candidate-evidence.md`、`.scratch/tailcat/issues/23-scenario-matrix.md` 和本文件记录行为、文件绑定、命令和未测范围。三个失效的历史行号已按本地基线复核并指向当时版本。

### 本轮 T7 旧版同步和候选异常（2027-01-01）

分支 `test/t03-group-boundaries`，基线 `f1159d9`。接手 189 项，当前 195 项（80 修改、3 删除、112 未跟踪）。未暂存、提交、推送、访问远端、打标签、开 PR、创建审批、发布或改动场景结果。

- `internal/sync/batch.go` 的 fitPull 按空页实际截断标志核算元数据。补 `internal/sync/progress_test.go` 的 TestProgressEmptyPullBudget。新增 `internal/sync/legacy_darwin_test.go` 的 TestS50LegacyWire，`test/testdata/s50legacy/sync.go` 的 syncFixture 与 `test/testdata/s50legacy/main.go` 的入口。旧 full、lite 的真实 TailnetMux 通过受限进程管道测试。修改 `test/testdata/s50.sh` 串行运行两套测试。
- 新增 `test/s50_sync_darwin_test.go` 的 TestS50LegacySync，旧历史显式转换后由两份候选真实配对、双向传输、重启并逐条核对。当前间歇失败在第 97–98 行 b.stop 或 a.stop。修改 `test/s50_darwin_test.go` 的 sandboxWithRules、auditControls、startWithRules、stop、rejectDowngrade 和 TestS50Legacy。只在升级后对指定访问尝试发终止信号，旧程序另保留原限制。停服后诊断只输出退出码、白名单类别和 Go 行号。
- `cmd/client.go` 的 ensureClient 把 update.RunningPath 传给 `internal/proc/proc.go` 的 EnsureServer 和 spawn，打开服务日志后重新验证程序实体。新增 `internal/proc/spawn_test.go` 的 TestSpawnRechecksProgramAfterLogOpen、`test/s50_start_darwin_test.go` 的 TestS50StartReplacement。最终检查与系统执行之间仍有无法完全排除的外部替换窗口。
- `test/s50_clients_darwin_test.go` 抽出 s50CandidateReplica。新增 `test/s50_terminal_darwin_test.go` 的 TestS50TerminalRecovery，分别阻止稳定头替换和删除意图，验证版本 0 拒绝与版本 1 结束。更新 `test/testdata/s50clients.sh` 两组入口。
- 文档 `README.md`、`docs/README.zh-CN.md`、`docs/protocol.md`、`.scratch/tailcat/issues/23-release-candidate.md`、`23-release-candidate-plan.md`、`23-scenario-matrix.md`、`23-release-candidate-evidence.md` 与本文件。以下为历史记录。

### 本轮 T7 发送、容量与换代边界（2027-01-01）

分支 `test/t03-group-boundaries`，基线 `f1159d9`。接手时 188 项工作区变更，当前 189 项（80 修改、3 删除、106 未跟踪）。未暂存、提交、推送、开 PR、打标签、创建审批、发布或访问远端。未改 53 条原记录。

- `internal/api/request.go` 的 readLocalBody、readRequest 统一按实际读取字节限制整包，分别返回 errRequestSize 和 errBusinessSize。`internal/api/submission.go` 的 readEnvelope、badSubmissionRequest、accept、action 让提交、重试与结束区分格式和容量错误。`internal/api/submission_test.go` 新增 TestSubmissionOversizeBeforeAcceptance，覆盖流式请求及重试超限不消耗原版本。
- `internal/apiclient/input.go`、`internal/apiclient/client.go`、`internal/apiclient/submission.go` 的 LocalSizeError、ReadUTF8File、doAction、normalize 和 prepareMutation 标明在发送前拒绝的容量错误。`internal/tui/app.go` 的 Update 只允许这类错误保留可改正的草稿，不解除目标变化导致的阻止。`internal/tui/input_test.go` 的 TestInputTUICorrectLocalSize 验证新增、编辑、清单、相同文字的服务端错误和目标另变。
- 新增 `test/s50_boundaries_darwin_test.go` 的 TestS50RequestLimits、s50PausedSender、TestS50Send、TestS50Progress、TestS50Retired。覆盖四种请求路径、两进程清理与发送、两次进程退出、首项进度变化及 262 笔换代。暂停发送进程单独编译，服务和竞争清理进程使用同批候选。
- `test/s50_clients_darwin_test.go` 的 s50ReplicaWithHistory、holdPending、TestS50Browser、TestS50Limits、TestS50Interrupted、interruptRecovery，`test/s50_darwin_test.go` 的 sandboxWithRules。只对执行维护恢复的进程禁止替换临时核验头，检查已追加行不重复。`test/testdata/s50clients.sh` 增加四组入口，`test/testdata/s50tty.py` 增加非法编码、大小修正和旧代次，`test/testdata/s50web.cjs` 的 unreachable、paging、retired 核对连接拒绝、旧游标及跨代查证。
- 文档 `README.md`、`docs/README.zh-CN.md`、`docs/protocol.md`、`.scratch/tailcat/issues/23-release-candidate.md`、`23-release-candidate-plan.md`、`23-scenario-matrix.md`、`23-release-candidate-evidence.md` 和本文件。

### 本轮 T7 三端交错（2027-01-01）

分支 `test/t03-group-boundaries`，基线 `f1159d9`，接手时 184 项，现有 188 项（80 修改、3 删除、105 未跟踪）。保留之前的改动，未暂存、提交、推送、打标签、操作远端、创建审批记录或发布。

- `internal/reminder/store.go` 的 PrepareEnd、prepare 仅允许从当前展示的原提醒创建结束动作，锁内核对归属、摘要、动作和阶段，忽略静音。新增 `internal/reminder/store_test.go` 的 TestSubmissionEndRequiresDisplayedReminder。接入 `internal/apiclient/submission.go` 的 actionSpec、prepare、EndPending、perform 和 `cmd/submission.go` 的 newPendingCmd。从已验证的服务端详情明确接手仍允许本端无记录。
- `internal/tui/submission.go` 的 panelAction、panelKey、lossSummary、render 在清理时展示完整 ID、代次、所有动作与发送阶段，放不下时禁止确认。错误按语言显示。`internal/tui/submission_test.go` 的 TestSubmissionLossShowsBothActions 检查双语窄窗口。
- `internal/api/web/submission.js` 的 sameAction、prepare、transaction、start、request，`internal/api/web/history.js` 的 page、execute，`internal/api/web/app.js` 的 api。待核对页结束绑定原项，详情回查沿用代次，数据库打开受阻后禁止迟到事务。新增 `internal/api/web/submission.test.js` 两例。
- 新增 `test/s50_clients_darwin_test.go` 的 TestS50Shared、TestS50Browser、TestS50Interrupted、TestS50Limits、TestS50Uninstall，复用原 `s50Replica`。新增 `test/testdata/s50clients.sh`、`test/testdata/s50tty.py`、`test/testdata/s50web.cjs`。复核真实客户端、共享及独立存储、两条追加边界、原文、分页和损失确认。原旧标签演练保持独立。
- 文档 `README.md`、`docs/README.zh-CN.md`、`.scratch/tailcat/issues/23-release-candidate.md`、`23-release-candidate-plan.md`、`23-scenario-matrix.md`、`23-release-candidate-evidence.md` 和本文件。

### 上轮 T7 原标签演练（2027-01-01）

分支 `test/t03-group-boundaries`，基线 `f1159d9`，从 180 项工作树变更增加至 184 项（80 修改、3 删除、101 未跟踪）。保留之前的工作。没有暂存、提交、推送、标签、PR、草稿、发布或远端操作。

- 新增 `test/testdata/s50.sh` 在独立临时目录提取并核对 v0.1.4 标签、构建旧程序与测试驱动。新增 `test/testdata/s50legacy/main.go` 的 seed、files.RoundTrip、main，使用旧版 Core 生成有共有前缀的两个合成来源，旧更新器和旧 CLI 分别处理受控发布响应。新增 `test/s50_darwin_test.go` 的 TestS50Legacy、editLegacy、interruptPrompt、convert、rejectDowngrade、s50Pair、s50Merged。原标签 full、lite 后台实跑修改和删除，原版本地升级路径、合成材料隔离、断点、配对、名单、重启、逐行操作和本地回执分别核对。
- `internal/tui/app.go` 的 Run、Update、handleKey、offlineHint、View，`internal/tui/selection.go` 的 refreshData、`internal/tui/submission.go` 的 render、`internal/tui/devices.go` 的 offlineView、`internal/i18n/i18n.go` 的 sub.browseDeleted。离网模式只允许明确的查阅动作，阻止已有草稿、文件输入与确认继续提交。已删除列表与设备名单不显示不可用操作，健康检查丢回复不能重新开放写入口。调整 `internal/tui/submission_test.go` 的 render 调用，`internal/tui/input_test.go` 增加 TestOfflineHistoryAndOpenDraft、TestOfflineDevicesAndPendingConfirmation。
- `internal/netx/revoke_test.go` 的 TestTailcatRemoveIdleAndRedial 增加核验后独立拨号的脱敏诊断。未改实际传输。
- `README.md`、`docs/README.zh-CN.md`、`docs/architecture.md`、`CHANGELOG.md` 补双语迁移、只读行为与数据边界。`.scratch/tailcat/issues/23-release-candidate.md`、`.scratch/tailcat/issues/23-release-candidate-plan.md`、`.scratch/tailcat/issues/23-scenario-matrix.md`、`.scratch/tailcat/issues/23-release-candidate-evidence.md` 和本文件记录本机范围与缺口。

### 本轮换代、恢复和运行期保护（2027-01-01）

已完整接手上轮交接，复核 11 个关键实现文件。分支及基线未变，接手时 173 项工作区变更。已在隔离目录完成持久换代与旧代次查证第一轮。新增 `internal/core/reset.go` 的 ReviewReset、advance、Run、loadGenerations 以及 `internal/control/archive.go` 的 JournalStamp、Retire。`generations.json` 保存当前引用和待办授权，原件原地不动，各新代次独立保存授权、控制日志、核验头、完成依据。历史按原始字节、物理归属和逻辑前缀复验。已接入 `cmd/maintenance.go` 的 reset-submissions、三端按代次查询、卸载损失范围和候选能力 generations1。已补运行期保护、恢复中断、程序归属及未知格式检查，四套全仓最终均通过，首次竞态有一次未再复现的拨号失败。当前 180 项变更（79 修改、3 删除、98 未跟踪），含接手时的 173 项。没有暂存、提交、推送、远端操作、发布或更改验收状态。未授权任何远端或版本库写操作。

- `internal/core/{core,check,conversion,mutation,submission,recovery}.go` 的 Open、Inspect、OpenJournal、VerifySubmissions、LookupSubmission、History、Gaps、ReviewRecovery、Offline，`internal/opstore/{history,log}.go` 的 GenerationReceipts、ProofsSince、CheckSuffix、CheckFiles，`internal/control/{decision,plan,page,recovery}.go` 的 Complete、Clone、Gap、ReviewRecovery、Finish。旧控制资料、业务同行回执和缺失范围独立核验。恢复检查上一稳定头与同内容替换。新测 `internal/core/reset_test.go` 与补充 `internal/control/recovery_test.go`。
- `internal/proc/{maintenance,remove,remove_loss,remove_scope}.go` 的 BoundTo、CheckMaintenance、inspect、withLoss、generationDir，`cmd/{maintenance,ops,submission}.go` 的 newResetSubmissionsCmd、newUninstallCmd、newSubmissionsCmd。新建 `cmd/reset_test.go` 在本机真实后台演练中英文换代、查证及隔离卸载。
- `internal/api/{api,group,pages,submission}.go` 的 handleHealth、PairingMux、sendPage、submission、boundMutation，`internal/apiclient/{client,submission}.go`、`internal/tui/{submission,submission_test}.go`、`internal/api/web/{app.js,history.js,history.test.js}`、`internal/i18n/i18n.go`。SubmissionAt、loadPanel、detail 绑定代次。未带代次的跨代同名返回 409，不能把缺失范围当成未执行。
- `cmd/server.go`、`cmd/maintenance_test.go` 和 `internal/sync/engine.go` 的 serveReplicaWithInfo、TestOfflineProtectionRuntime、syncPeer、post。独立关闭在线上下文。新增 `internal/update/running.go` 的 RunningPath，并修改 `internal/update/{installation,installation_test,update}.go`、`cmd/{update,upgrade}.go`、`internal/candidate/{candidate,candidate_test}.go`、`install.sh`。更新与执行前复核文件实体及 generations1 能力。文档 `README.md`、`docs/README.zh-CN.md`、`docs/protocol.md`、`.scratch/tailcat/issues/23-release-candidate{,-plan,-evidence}.md`、新建 `.scratch/tailcat/issues/23-scenario-matrix.md` 及本文件。历史阶段记录保留。

### T23 维护、离网保护、格式升级与意图恢复（2027-01-01）

分支 `test/t03-group-boundaries`，基线 `f1159d9`。接手 153 项，当前 173 项（78 修改、3 删除、92 未跟踪）。未暂存、提交、推送、打标签、创建 PR、发布、远端操作或修改验收状态。保留原有工作树及前轮记录。

- 新建 `internal/persist/record.go` 的 Encode、Decode、ReadRecord、WriteRecord、PublishDir，规范校验和同卷目录发布。新建 `internal/proc/maintenance.go` 的 Select、Revalidate、RunStopped、Enter、Recover、Exit、InspectStopped。维护目录内 record.json 与 identity.json 一起发布，独立见证不随阶段变动。先 pending 再核实原实例停服，保留端口和副本独占后复查，active 才可修复。受控恢复保留异常主记录。解除整体移出，不启动。修改 `internal/proc/proc.go`、`replica.go` 的 EnsureServer、Acquire、LockExisting、replacementScope，`remove.go`、`remove_scope.go` 核验转换后控制目录及安全删除范围。
- 新建 `internal/core/check.go` 的 Inspect、MaintenanceBlocked、ReserveWrite 和 `internal/opstore/history.go` 的 EmptyReadOnly 相关检查（EmptyReadOnly 实现在 `internal/opstore/log.go`）、ReadHistory、CheckPrefix、Allows、CheckBoundary、Position、RecoveryProofs。修改 `internal/core/core.go` Open、OpenService、materialize、Protection 和 `submission.go` SubmissionScope、VerifySubmissions、verifyScopeLocked、Submit、`mutation.go` mutateLocked。已转换副本拒绝不带回执的本地直接写。保护模式只加载已核验连续前缀。
- 新建 `internal/core/conversion.go` 的 ReviewFormat、prepare、readFormat、Run、ReviewAdjustment、Accept、OpenJournal、FormatStatus。upgrade/ 内保存正式授权、阶段、调整链、初始控制日志和核验头、目标身份与完成记录。封存后切换前另写 conversion.first。原目录和身份文件标识、字节、逻辑范围同时复核。允许 Q247 六种组合，普通续办不能扩大分界。调整链在 phase.json 中连同原引用整体发布，完成后另由独立依据绑定。
- 新建 `internal/control/recovery.go`、`internal/core/recovery.go` 的 ReviewRecovery、Finish、BindPosition。修改 `internal/control/journal.go` 的 append、replay、Initialize、Initialized、Absent，`decision.go` 的 decide 和 `types.go` 的 StateNotFound。独占意图之外，业务追加前也将整个意图写入独立 head，控制结果完成才回 stable。对照原前缀、精确业务同行回执和意图，受控补原行或核验头，原位置不变只能记 recovered_absent，保留同一计划、版本和绑定。没有自动换代。
- 修改 `cmd/server.go` 的 serveReplicaWithInfo、serveLocal，先占端口再初始化，离网服务不建 Tailcat、同步、过期清理和重建。修改 `internal/api/api.go` localRoutes、handleHealth，`internal/group/group.go`、`record.go` SetWriteGuard、ReserveWrite、write，`internal/netx/identity.go`、`tailcat.go` saveIdentity、saveGuarded 和 `internal/sync/engine.go` cycle，保护会员记录与连接身份的持久化。运行期底层异常是否完全停止在途网络与内存动作仍需专项复验。
- 新建 `cmd/maintenance.go`、`cmd/upgrade.go` 的 newMaintenanceCmd、newRecoverSubmissionsCmd、newUpgradeCmd、upgradeReplica。修改 `cmd/root.go` 选择参数、`cmd/misc.go` doctor/status 和 `main.go` ExitCode、`cmd/ops.go` info、`cmd/client.go` ensureClient、`cmd/devices.go` 设备动作前检查。修改 `internal/apiclient/client.go`、`submission.go` Health、doAction、CanRetry、`internal/tui/app.go` handleKey、View、`internal/api/web/app.js`、`history.js`、`index.html` 离网提示与禁写，`internal/i18n/i18n.go` 中英文。
- `internal/candidate/candidate.go`、`candidate_test.go` 和 `install.sh` 增加 maintenance1、conversion1，两者不代表支持换代链。修改 `internal/update/installation.go` finish 和 `installation_test.go` 缺失与受损原件区分、重取清单冲突。新增 `cmd/maintenance_test.go`、`cmd/upgrade_test.go`、`internal/core/conversion_test.go`、`internal/core/recovery_test.go`、`internal/control/recovery_test.go`。调整 `cmd/task1_test.go` 为拒绝可写打开，实际只读后台由新测试覆盖。补 `internal/tui/input_test.go`、`internal/api/web/history.test.js`。
- 文档 `README.md`、`docs/README.zh-CN.md`、`.scratch/tailcat/issues/23-release-candidate.md`、`23-release-candidate-plan.md`、`23-release-candidate-evidence.md` 及本文件。下文各轮当时的限制按时间理解。

### Task 6 与 Task 7 本地三平台核对（2027-01-01）

分支 `test/t03-group-boundaries`，基线 `f1159d9`。接手 135 项，收尾按 `git status --porcelain -uall` 为 153 项（72 修改、3 删除、78 未跟踪）。保留原有工作。未暂存、提交、推送、创建 PR、打标签、创建草稿、发布或访问远端。本轮具体修改如下。

- `internal/proc/remove.go` 的 PrepareUninstall、inspect、Run、removeStopped，新建 `internal/proc/remove_scope.go` 的 inspectTree、matches、erase，`internal/proc/proc_unix.go` 和 `internal/proc/proc_windows.go` 的 localEntry。只认明确属于当前副本的树。检查实际目录、身份、锁和归属，在停服独占和分离目录后再次检查。按核验清单逐项删除，不递归进入未知子目录。保留 T22 角色和接任限制。新增 `internal/proc/remove_scope_test.go`。
- 新建 `internal/proc/remove_loss.go` 的 lossSummary、withLoss、ConfirmLoss，`internal/reminder/store.go` 的 Inspect、ResolvedBy、maySend。分别核对服务端结果和本用户提醒，包含旧代次和静音项。绑定真实存储目录和锁，排除纯静音开关变化。新增动作和发送标记在交易内核对删除标志。更新 `internal/reminder/store_test.go`。修改 `cmd/ops.go`、`cmd/uninstall_test.go` 独立确认、真实后台和停服中变化。
- `internal/proc/replica.go` 的 reserve、LockExisting、BindReplacement、replacementScope、StopSelected、ReserveStopped 用于不改服务 ID 的独占、分开保护程序启动与运行、绑定原实例并复查指定副本。修改 `cmd/root.go` 的 selectionFlag 和注册入口、`cmd/server.go` 的 runServer、`cmd/update.go` 的 newUpdateCmd 与 newRegisterCmd、`internal/i18n/i18n.go` 的中英文提示。新增 `cmd/update_test.go` 检查参数和元数据模式。
- 新增 `internal/candidate/candidate.go` 的 Target、Compare、Manifest、Descriptor、Supports、Inspect、Verify 和 `internal/candidate/candidate_test.go`。修改 `internal/buildinfo/buildinfo.go`，未注入发布声明的源码程序显示 dev。修改 `internal/update/update.go` 的 getRelease、Run，新增 `internal/update/installation.go` 的 readInstallation、HoldProgram、RegisterNew、publishInstallation、stage、finish、cleanup、swap 和 `internal/update/manifest_test.go`、`internal/update/installation_test.go`。修改 `internal/update/swap_windows.go`，不覆盖既有 .old。四附件、版本方向、仓库优先级、能力保留、本地原件和中断阶段分开核对。
- `install.sh` 首次安装用 Python 3 与 curl 或 wget，现有可识别程序交回 update，显式 --manage 接管。新增 `internal/releasecmd/main.go`，`Makefile` 增加 verify-local，release-local 要求空目录。新增 `test/release_candidate_test.go`，`.github/workflows/ci.yml` 增加候选与 Web 检查，`.github/workflows/release.yml` 改为仅手动复核已有标签、验收记录和原附件再创建草稿，不重建、不自动发布。
- 文档修改 `README.md`、`docs/README.zh-CN.md` 的当前版安装及卸载、`.scratch/tailcat/issues/23-release-candidate-plan.md`、`.scratch/tailcat/issues/23-release-candidate.md`、根 `HANDOFF.md`，新增 `.scratch/tailcat/issues/23-release-candidate-evidence.md`。未改 53 条验收状态。以下为历史记录。

### Task 4 收尾与 Task 5 本轮（2027-01-01）

分支 `test/t03-group-boundaries`，基线 `f1159d9`。接手 121 项，结束时 135 项（66 修改、3 删除、66 未跟踪）。保留先前工作，未暂存、提交、推送、开 PR、打标签、发布或操作远端。以下列出本轮动过的文件，未跟踪文件也属于实现。

- `internal/control/journal.go` 的 checkpoint、replay、append、unchanged 在首次意图保护下独占持久发布 `submissions.first`，绑定首行摘要并独立核对。不再把没有业务行的拒绝在日志和核验头一起消失后当作空历史。已有完整旧控制日志可读，直到下一次真实追加才绑定首行。更新 `internal/control/store_test.go` 的 TestSubmissionPriorHeadReadOnly。
- `internal/api/pages.go` 的 historyPage 和 `internal/api/submission_test.go` 的 TestSubmissionHistoryProjection、TestSubmissionRefusalWithoutBusinessRows 测同一结果时间、时间回拨、未知时间、代次和完整 ID 排序、仅进度变化与依据缺件。未知时间及旧代次用展示投影夹具，不放宽持久记录校验。
- `cmd/submission.go` 的 pageCommand、writeHistory、newPendingCmd 和 `cmd/submission_test.go` 的 TestSubmissionCLI 拒绝显式空游标、重复参数，显示原归属不一致只读，验证实际服务翻页和双语确认。`internal/tui/submission.go` 的 loadPanel、panelKey、lossFits、render 和 `internal/tui/submission_test.go` 的 TestSubmissionPanelNavigation 加入静音筛选、翻页、确认时记录变化、窄屏换行及过小窗口禁止清理。`internal/reminder/store_test.go` 的 TestSubmissionMutedEndIgnoresOlderObservation 验证未决结束。
- `internal/api/web/history.js` 的 page、summary 显示代次、隐藏静音项、游标失效后保留首页刷新入口。`internal/api/web/submission.js` 的 change 按原展示值切换静音。新增 `internal/api/web/history.test.js`，在 Node VM 用模拟 DOM 加载正式处理器，控制迟到响应和清理确认。`internal/api/web/app.js`、`internal/apiclient/client.go`、`internal/i18n/i18n.go` 统一分页错误、时钟提示及双语进度。
- `internal/clock/hlc.go` 的 MaxSkew 统一五分钟上限。`internal/core/core.go` 的 conflictLocked、ReceiveOps、drainPendingLocked、Warnings 和新增 `internal/core/clock_guard.go` 的 deferAhead 先比较冲突，再逐项复查超前，只有连续落盘才观察时钟。最多 256 个来源各保留最早跳过位置及规范化摘要。新增 `internal/core/clock_guard_test.go` 覆盖跨虚拟时钟回拨、边界、已落盘及缓存冲突、淘汰与重启、时钟拒绝回执。
- `internal/opstore/log.go` 的 BatchSince、Range 读取真实连续向量与整条操作。`internal/opstore/prefix.go` 的 CheckExtension 用常规拉取的前缀核对到达原范围终点的响应。`internal/sync/engine.go` 的 syncPeer、sendPush、push、post、Status 和新增 `internal/sync/progress.go` 的 syncPeerAddr、pullRange、pushMissing 在原名额内轮转可推进的来源，范围读取计入 40 次读取，终点及后续普通前缀重新核验。冲突及失去授权停止，单纯积压仍可反向。
- `internal/sync/handler.go` 的三个处理器、decodeBody、writeBody 及新增 `internal/sync/batch.go` 的 fitOps、fitPull、fitRange、pushBatch 核整包 8 MiB、500 条与单条超限。`internal/sync/proto.go` 和新增 `internal/model/sync.go` 的 SyncDelay 只扩展本机状态。客户端接线还包括 `internal/apiclient/devices.go` 的 DelayLines、MemberLines，`internal/tui/app.go` 的 peerLine、`internal/tui/devices.go` 的 render 和 Web 的 renderFooter、设备列表。成员可选行保持一人一行。
- 新增 `internal/sync/progress_test.go` 的 TestProgress 系列、`internal/netx/progress_test.go` 的 TestTailcatProgressWhileClockBlocked、`internal/apiclient/progress_test.go` 的 TestProgressDelayLabels。同步更新 `README.md`、`docs/README.zh-CN.md`、`docs/protocol.md`、`.scratch/tailcat/issues/23-release-candidate-plan.md`、`.scratch/tailcat/issues/23-release-candidate.md` 与本文件，未改 53 条场景验收状态。

### Task 4 本轮（2027-01-01）

分支 `test/t03-group-boundaries`，基线 `f1159d9`。接手时 100 项变更，当前 121 项（61 修改、3 删除、57 未跟踪）。沿用原有未跟踪文件。无暂存、提交、推送、开 PR、打标签、发布或远端操作。

- `internal/control/types.go`、`plan.go`、`store.go`、`journal.go`、新增 `decision.go`、`page.go`。Decision、Decide、decide、Verify、DecodeProof、RequestDigest、append 将完整计划与单步结果纳入首次意图，独立验证连续版本、计划、实体与操作。服务端受理前拒绝为 0，已受理的时钟拒绝消耗一个版本。结束先到允许无计划，旧请求不能占用该标识。客户端动作独立存放。
- `internal/opstore/log.go`、`inspect.go` 的 AppendWithReceipt、VerifyLocal、CheckOrigin 和 decodeOp 把本机回执放入业务同行，检查控制记录与本机来源、操作摘要及顺序，对外仍是原 model.Op。`internal/store/store.go` 新增 Project、DeletedTodos。`internal/persist/identity_unix.go`、`identity_windows.go` 按文件系统标识核对归属。
- `internal/core/core.go`、`mutation.go`、新增 `submission.go`。Open、SubmissionScope、VerifySubmissions、writeLocked、Submit、EndSubmission、makePlan、stepFields、History、DeletedView 支持单执行者、每步复核、丢响应重放、隐藏移动及最终恢复。运行中断后不得继承旧执行权。只读检查与卸载预检同步至 `cmd/misc.go`、`internal/proc/remove.go`。尚未完成 Task 6 的卸载损失确认。
- `internal/api/api.go`、`request.go`、新增 `submission.go`、`pages.go`。注册实例绑定的提交查询、实际提交、重试、结束、历史及已删除分页。清单和待办写请求也必须带 128 位提交 ID。调整 `internal/api/input_test.go`、`version_test.go` 的绑定与控制断言，新增 `internal/api/submission_test.go`。原 Web 撤销仍要求实例内的证明。
- 新增 `internal/reminder/store.go`、`lock_unix.go`、`lock_windows.go`、`store_test.go`。Prepare、Mark、Observe、Mute、Forget 在跨进程锁内复核和持久发布。`internal/apiclient/client.go` 及新增 `submission.go` 的 doAction、prepareMutation、ResumeFields、Retry、End 为三端中的 Go 客户端保留原字段条件。CLI/TUI 从 ensureClient 接入提醒。测试中的低层 apiclient.New 可不设置 Reminders，不能用它证明持久客户端留证。
- `cmd/client.go`、`input.go`、`root.go`、`todo.go`、新增 `submission.go`、`submission_test.go`。增加 submissions、pending、show、deleted 和 restore --list，TestMain 用临时目录隔离测试提醒。`internal/tui/app.go`、新增 `submission.go`、`submission_test.go` 的 loadPanel、receivePanel、panelKey、panelAction、render 提供 b 面板。更新 `internal/i18n/i18n.go` 的中英文。
- `internal/api/web/app.js`、`index.html`、新增 `submission.js`、`history.js`、`submission.test.js`。transaction、start、send、request、resume、page、detail、execute、removed 实现同源 IndexedDB、三视图、逐字段输入和失效恢复。更新 `Makefile` 的 js-check、`README.md`、`docs/README.zh-CN.md`、`.scratch/tailcat/issues/23-release-candidate.md`、`.scratch/tailcat/issues/23-release-candidate-plan.md` 和根 `HANDOFF.md`。旧版章节和验收表未改。

### Task 3 续做（2027-01-01）

当前分支 `test/t03-group-boundaries`，基线 `f1159d9`。接手时 89 项工作树变更（59 修改、3 删除、27 未跟踪），本次完成后 100 项（60 修改、3 删除、37 未跟踪）。以下为本轮变更，保留全部此前成果。没有暂存、提交、推送、打标签、建 PR、发布或操作远端。

- `cmd/client.go` 的 matchList、findListByRef、selectListByRef、selectFrom、matchTodo、resolveTodo 区分完整 ID、唯一名称、大小写差异、同名及短前缀歧义。原有 `--list 名称` 保留确认不存在时申请创建的语义，失效的 25 位十六进制完整 ID 不改成新名称。新增 `cmd/input.go` 的 textInput、review、bindList，`cmd/todo.go` 的 todoInputCmd、listNameCmd、newLsCmd 和 done、rm、restore 传原条件。支持 `ls --unassigned [--all]`、三种互斥文件参数、`--preview` 与 `--expect-digest`。新增 `cmd/input_test.go` 走真实本机命令。
- `internal/apiclient/input.go` 的 ReadUTF8File、PreviewText、BoundTarget.Digest、Snapshot、CreateWithFields 处理严格 UTF-8、可见转义和规范化预览。`internal/apiclient/client.go` 的 do、DefaultList、DeleteShown、RestoreTodoAt 负责新请求 ID 和原目标。`internal/i18n/i18n.go` 新增中英文提示。新增 `internal/model/due.go` 共用 NormalizeDue。`internal/model/types.go` 及 `internal/store/store.go` 派生 Incomplete，缺创建或标题只读，迟到后复核。
- `internal/api/api.go` 新增实例绑定的 `GET /snapshot`、`GET /lists/{id}`，只嵌入三个生产 Web 文件。`internal/api/request.go`、`internal/core/mutation.go` 对编辑和删除复核原归属，拒绝编辑未补齐项。新增 `internal/api/undo.go` 的 replicaRef、undoProof、checkBinding 将 Web 快捷撤销绑定到本次打开的原副本、实例、原请求 ID、实体 ID、删除操作与两个版本。新增 `internal/api/input_test.go` 覆盖裸路径、迟到、失效引用与重删。
- `internal/tui/app.go` 的 fetchCmd、Update、handleKey、View 和新增 `internal/tui/selection.go`、`internal/tui/input.go` 的 refreshData、keepTodo、draftValid、submitDraft、handleInputKey 按完整 ID 保留目标，区分隐式与显式 Inbox，原引用丢失后保留草稿。`u` 未归属、`f` 筛选、`m` 移动、`Tab` 选清单、`Ctrl+F` 标题或清单文件、`Ctrl+N` 备注文件。`internal/tui/stream.go` 的 Next 分段丢弃 SSE 大正文。`internal/tui/app_test.go` 用真实重排验证原版本，新增 `internal/tui/input_test.go` 单独验证目标失效与禁止重发。
- 新增 `internal/api/web/input.js` 和 `internal/api/web/input.test.js`。`internal/api/web/app.js` 的 load、selectList、textField、startEdit、updateEditor、removeTodo、showUndo 及 `internal/api/web/index.html` 的编辑窗口、文件控件、候选和未归属视图支持显式保存。`Makefile` 的 js-check 增加 Node 测试。更新 `README.md`、`docs/README.zh-CN.md` 的当前版本用法及 `.scratch/tailcat/issues/23-release-candidate.md`、`.scratch/tailcat/issues/23-release-candidate-plan.md`、`HANDOFF.md` 的状态，历史版本章节未改。

### Task 2 续做（2027-01-01）

接手时分支 `test/t03-group-boundaries`，基线 `f1159d9`。接手时已有 `internal/api/api.go` 的必填版本及请求大小检查、`internal/api/version_test.go` 的部分用例、`internal/core/core.go` 的有条件写入、`internal/store/store.go` 的 WouldChange、`internal/clock/hlc.go` 的 NowChecked 和部分调用端接线。接手时 78 项工作树变更（52 修改、3 删除、23 未跟踪），完成后为 89 项（59 修改、3 删除、27 未跟踪）。这包含原工作树，未暂存、未提交、未推送。以下 Task 1 记录是历史基线。

- `internal/api/api.go`、`internal/api/request.go`、`internal/core/core.go`、`internal/core/mutation.go` 统一业务请求解析、版本与目标复核、恢复证据和写后快照。新增 `internal/opstore/log.go` 的 EntityOps、Protect，`internal/model/types.go` 的 EffectiveFields 和归属视图，`internal/store/store.go` 的 todoViewLocked、ChangedFields，`internal/clock/hlc.go` 的观察上界、BusinessReady 与多步写前检查。测试见 `internal/api/api_test.go`、`internal/api/version_test.go`、`internal/clock/hlc_test.go`。
- `internal/apiclient/client.go` 与 `internal/i18n/i18n.go` 适配清单版本、精确待办读取、最小转义与中英文错误提示。ListTarget、CreateTodoIn、PatchTodo、DeleteTodoAt 和 GetTodo 传递所选条件。

- `cmd/client.go`、`cmd/todo.go` 传原目标及版本，新增或移动时将拟新建的清单和正文一起交给服务校验。更新 `internal/tui/app.go`、`internal/api/web/app.js` 的必要请求字段，Web 撤销使用删除后的版本和操作。修正多 Inbox 合成场景 `cmd/nearby_test.go`、`cmd/reconnect_test.go`、`cmd/tailcat_test.go`、`cmd/rejoin_test.go`，显式选原目标，保持原同步断言。

- `internal/core/core_test.go` 与 `internal/store/store_test.go` 补重启、时钟边界、落盘前胜出核对及归属快照回归。`internal/clock/hlc.go` 的 Issue 只有成功追加才提交下一时钟。新增 `cmd/task2_test.go` 的真实本机命令测试、`internal/apiclient/mutation_test.go` 的原文编码及版本断言和 `internal/tui/app_test.go` 的已展示版本测试。

- 文档同步 `HANDOFF.md`、`.scratch/tailcat/issues/23-release-candidate-plan.md`、`.scratch/tailcat/issues/23-release-candidate.md`。本轮新增未跟踪文件为 `cmd/task2_test.go`、`internal/api/request.go`、`internal/apiclient/mutation_test.go`、`internal/core/mutation.go`。原有未跟踪文件（含计划及 `internal/api/version_test.go`）一并保留。

### Task 1 续做（2027-01-01）

分支 `test/t03-group-boundaries`、基线 `f1159d9`，本次接手时有 68 项工作树变更（48 修改、3 删除、17 未跟踪），完成时共 76 项（50 修改、3 删除、23 未跟踪）。接手时自动回写旧身份、损坏行后仍推进向量、重放仅检查相邻版本等行为已修正。本节和第 3 节本轮记录优先于下面的历史描述。未暂存、未提交、未推送。

- 已修改 `internal/core/core.go`、`internal/core/core_test.go`、`internal/proc/remove.go`，新增 `internal/core/state.go` 与 `internal/persist/file.go`。启动、只读检查和卸载共用严格身份解析。健康旧身份仍可读取，普通启动和删除不再将它当作新版。拒绝重复或未知字段、身份链接、缺失时间和已有副本无身份等情况。新身份仅在首次启动创建且不覆盖已有文件。显式转换状态机尚未实现。
- `internal/opstore/log.go`、`inspect.go`、`prefix.go`、`prefix_test.go` 共用严格扫描，报告文件身份、长度、原字节摘要、连续逻辑摘要和异常。缺换行、坏行、缺口不再被重放跳过，完全相同的重复行只计一次，冲突回退到争议序号以前。追加时验证文件身份、长度和修改时间，在写入状态不明后停止写入。只读 `OpenReadOnly` 不创建目录。
- `internal/model/types.go` 的 `Op.Clone` 隔离历史副本。`internal/store/store.go`、`store_test.go` 让实体和完整版本在同一锁内生成，`internal/core/core.go` 的 `Snapshot` 同时读取向量，`internal/api/api.go` 移除取完实体后另查新版本的逻辑。`cmd/server.go`、`cmd/misc.go`、`internal/proc/remove.go`、`internal/i18n/i18n.go` 保护启动、检查和卸载入口。此处不含 Task 2 写入协议和客户端变更。
- `internal/control/types.go`、`plan.go`、`store.go`、`journal.go`、`store_test.go` 分离全局日志序号和单笔版本。仅记录字段是否提供、计划和回执元数据，按实际记录时间重放。每次转换独占发布 `submissions.pending`，持久追加 `submissions.jsonl` 并更新 `submissions.head` 的累计摘要，最终清除本次意图。重开时损坏或未决的意图一律保护，不自动恢复。重复请求只返回原状态，确认前被拒绝的记录保留版本 0。未决结束优先保留，已结束、未核实和部分成功的记录不能被迟到请求重写或误清。
- `internal/core/core.go` 的 `Open` 接入本机 `Control` 检查，运行中观察到控制文件变化后 `Check` 使旧句柄失效，拒绝本机和收到的远端写入，`cmd/task1_test.go` 覆盖中英文启动、只读 doctor、卸载预检、重启和同步隔离。尚未将正式的业务提交与控制写入编排为同一请求，API、授权续办、维护修复和三端提醒仍属后续工作。

- 文档只更新根目录 `HANDOFF.md`、`.scratch/tailcat/issues/23-release-candidate.md` 与 `.scratch/tailcat/issues/23-release-candidate-plan.md` 的进度、实现文件及验证范围。此前未跟踪的计划和 `internal/control/` 仍是本轮实现的一部分。本轮新增文件为 `cmd/task1_test.go`、`internal/control/journal.go`、`internal/control/plan.go`、`internal/core/state.go`、`internal/opstore/inspect.go`、`internal/persist/file.go`。

### 先前会话的实际改动

本次更新根目录 `HANDOFF.md`、`.scratch/tailcat/issues/23-release-candidate.md` 和新建的 `.scratch/tailcat/issues/23-release-candidate-plan.md`。核对第二十四轮和第二十五轮提问及紧随的独立答复，将 Q311–Q328、Q329–Q346 从第 4 节移入本节，保留每项决定。用户已确认共同理解，新增计划按七个可独立验证的任务分解实现范围。当前已开始内联执行 Task 1 和 Task 2 的基础部分，未改验收结论。分支 `test/t03-group-boundaries`，基线 `f1159d9`。接手时 `git status --porcelain=v1 -uall` 为 48 项，35 项修改（含本文件）、3 项删除、10 项未跟踪。不要回滚或覆盖原有工作。历史 full / lite 命令只代表当时的验收，当前工作树已有部分单版本调整。

</details>

<a id="t23-decisions"></a>
<details>
<summary>第 2 节附录 · 已确认的 Q1–Q346 设计与此前开发记录</summary>

### 已确认设计索引（均为目标行为，尚需正式落地）

如需精确原文，在本项目 Codex 历史中按“Grill 第十八轮”“Grill 第十九轮”“Grill 第二十轮”及紧随的用户答复定位。Q185–Q214 在“继续核对 Q185 起的重新授权与恢复机制”会话，Q155–Q184 在“核对回执落盘顺序、换代恢复与身份格式切换”会话。实验观察与用户决定分开记录。

- **Q1–Q24**　首个候选 `v0.2.0-rc.1`，每平台一个 full 程序。旧 full 原地升级，旧 lite 手动重装，隔离验证。要求校验、停服、禁止跨代降级。启动检查身份和连续历史，受保护副本离网只读，冻结组操作和自动续办，保留可核实的数据与原到期时间。只有组记录异常时允许健康的本地编辑。
- **Q25–Q49**　不能承诺识别所有历史整体回退或尾部删除。非空末行缺换行符进入保护。旧合法操作缺 ID 或 HLC 来源仅在内存规范化。损坏行无可信序号时只展示该来源可确认的连续前缀。覆盖安装显式选目录和端口，全部共用实例停服，程序替换失败保持停服。只读允许必要运行时文件。三端统一提示，真实旧程序各走一遍，含共同历史、未同步修改、旧登录材料及网络无接触证据。S50 与整体验收分开。
- **Q50–Q79**　下载前绑定实例，替换前复核，启动控制锁和运行锁分开。手动无锁安装限手动维护。维护仅作用于选定副本，持久阶段 `pending → active`，退出时独占复验，不自动启动。诊断区分正常或告警 0、无法完成检查 1、确认异常 2。只允许找回可信原始材料，不能修复则保留旧目录另建新副本。写入结果不确定立即停止写入、同步和组变更。
- **Q80–Q109**　由安装器显式转为受管理安装，暂停外部自动启动。协调记录和两把锁整体发布，中断后指定原目标版本、原任务续办。维护记录及独立身份依据整体发布与解除。副本所有业务写入共用保护，单步持久化后发布，允许保留部分成功。超时和未收到响应不能证明未执行。
- **Q110–Q139**　客户端确认后生成 128 位提交标识，发送前持久保存最少待核对信息，无额外正文。绑定原副本、提交代次及规范化请求摘要。相同标识不同内容返回 409。业务操作与本机成功回执同行，回执不进入同步、SSE 或业务前缀。停止提醒与结束提交分开。尚未查到也可请求结束。服务端统一编排清单和待办，先严格校验参数。部分完成只能明确续办，正文重新提供后核摘要，校验已完成步骤、实际实体 ID 和完整字段版本。旧代次永久禁止执行，缺失范围不得抹除。
- **Q140–Q154**　旧副本显式授权后先准备、再切换身份、最后正式启用。完整检查后按本机来源最大序号设首次分界。正式准备后只续办原转换。启用依据独立可识别。提交依据异常时整个副本离网保护。优先用可信最新原件恢复。Q149 的显式换代要求原副本与维护身份可信、业务历史独立检查通过、保留异常原件、用户确认旧提交可能永久无法核验。不能把这一授权自动套用到未完成的首次转换。旧实例须先退出。
- **Q155–Q169**　持久化写入意图后追加记录，同步并关闭，更新独立核验依据后对外可见。完整序列累计核验。受控维护才能补齐依据。换代保留原、新、完成阶段和缺失范围，沿用原任务。新版 `state.json` 使用 format 2、结构化 node_id.value，保留原节点号和创建时间。所有入口严格解析并在执行前复核兼容能力。
- **Q170–Q184**　独立核验文件以 `stable / pending` 表达正常与写入中状态。损坏意图不得拆字段猜测结果。区分明确未执行、恢复后当前未发现和无法核验。解除意图保留提交绑定，可信结束意图不得被原业务请求抢占。永久保留换代完成链、历史起点、缺失范围。健康旧副本等待升级，可离网只读，禁止后台自动变更和直接删除数据。安装、受管理安装、指定副本格式转换分别授权。
- **Q185–Q189**　仅可信的明确未执行或告知不确定性后当前未发现操作可明确重试。暂未查到可结束但不得直接重试。授权与执行是同一请求，普通重发只查询进度。每次已受理的尝试消耗持久版本，原目标实体及清单选择须仍有效。结束授权覆盖原提交剩余步骤，不随重试版本失效。
- **Q190–Q192**　结束意图保留原确认时间及完整重建所需字段。仅有完整结束行而无可信核验依据时只展示候选结果。显式换代后旧执行资格永久失效，无法核验的旧结果仍然未知。
- **Q193–Q199**　`upgrade-format` 和 `upgrade-format --resume` 为拟议 CLI。每次显式指定唯一 `--state-dir` 与 `--local-port`，拒绝重复、空值或隐式替代。准备正式发布前的授权只限原流程，发布后仅可显式续办。复核目录文件身份、历史及维护阶段等变化。单独升级 A 使用程序共享保护与 A 独占保护，允许 B 正常运行。程序替换要求全部相关实例停服。分阶段报告，失败不跨阶段自动回滚。
- **Q200–Q205**　提交状态版本从 1 连续递增，0 表示无正式受理记录，内部 uint64，JSON 为规范十进制字符串。未执行和结束结果共用本机控制日志。业务意图直接转为同一版本的控制结果意图，禁止中间恢复旧 stable。重启按版本合并业务同行回执与控制结果，并独立验证两个日志内的顺序和摘要。旧响应不能覆盖新状态。
- **Q206–Q209**　以统一提交保护内实际受理顺序处理结束与重试。每个活跃提交最多一个执行者，每一步重新检查资格、目标及版本。进程退出后运行中的执行资格消失。客户端断开不会自动结束，原执行者在进程存活且符合条件时仍可继续。
- **Q210–Q214**　正式准备后禁止取消转换或回退旧身份。首次准备记录、控制记录、初始核验依据及本机控制日志整体发布，再切换身份并核验生效。允许经核验的兼容新版按原副本转换协议续办，程序安装转换仍固定原版本和摘要。发现新增操作、原历史重写、身份变化或准备材料损坏，即停止普通续办，保留全部材料。禁止普通续办扩大首次分界。Q199、Q214 的反例已纳入 S50 强制验收范围，未完成正式验收。

### 第十八轮 Q215–Q229 · 用户回复“全部 yes”

- **Q215**　正式准备保存原来源和文件集合、各文件身份、原字节长度与摘要、每来源连续最大序号与逻辑摘要、本机来源和首次分界、转换标识与提交代次。转换及恢复时同时核对原始字节和业务语义，不改同步协议，不引入日常远端检查点。
- **Q216**　区分未变、原字节前缀相同的连续合法追加、从 1 开始的新远端来源、等价改写、完全相同的重复、内容冲突、缺口或损坏、文件消失或缩短或身份替换。普通加载的兼容规则不能替代转换授权。
- **Q217**　仅旧身份、尚未切换或启用、原副本及维护身份和原转换材料可信、旧实例全退出、原前缀不变、本机追加连续合法且无回执或启用迹象时，允许独立维护授权接纳。永久保留原分界、调整分界及授权，原转换标识和提交代次不变。Q236 进一步限制为 prepared 阶段。
- **Q218**　远端已有来源追加和新来源分别核验后明确接纳，不提高本机分界，不授予成员资格或恢复旧网络。混合追加各项都通过才整体接纳。
- **Q219**　已切换、正式启用或无法确认是否曾启用时，禁止扩大首次分界，保留全部异常材料。
- **Q220、Q221**　已知正式准备后原转换依据永久丢失，无论仍为旧身份或已切换但可确认未启用，都不能重新发起首次转换、补造原授权或套用 Q149。找回可信原件续办，否则保留旧目录另建新副本。
- **Q222、Q223**　能证明曾启用且身份回退时，先恢复正确的新版原身份、核验业务历史，再按条件恢复原件或按 Q149 显式换代。无法确认启用阶段时离网只读，禁止自动选择恢复路径。保留 Q25 的整套材料回退识别限制。
- **Q224、Q225**　首次受理时持久化原步骤计划，含版本、原请求摘要、步骤总数与顺序、类型、清单选择方式、已确定的实体 ID 及版本和前置条件。成功回执补充实际操作、实体与清单 ID。重启按计划、可信回执与控制记录判定部分完成、未执行、待核验、已完成或已结束。缺计划、缺前步、证据冲突不能猜测执行结果。
- **Q226**　原清单 ID 和相关版本未变时，后续新增同名清单不改变已绑定目标。原目标已失效则停下，原拟新建却已有匹配项时重新确认。
- **Q227、Q228**　持久进度与内存执行者分开。重启不增加提交版本，旧执行者及旧实例授权失效。即使版本未变也须重新核对当前实例、原副本、代次、标识、摘要、计划、进度和目标版本，由用户明确确认续办。
- **Q229**　以上正反例纳入 S50 强制验收，含历史变化、材料丢失、同名目标、重启及旧确认迟到。尚未正式验收。

### 第十九轮 Q230–Q245 · 用户回复“全部 yes”

- **Q230**　增加 `tsdo maintenance accept-history --state-dir <目录> --local-port <端口>`。仅在 active 维护状态接纳指定历史，不切换身份、不完成转换、不退出维护。另行显式执行 `upgrade-format --resume` 和 `maintenance exit`。
- **Q231**　二次授权绑定原副本、维护与转换标识、原授权及最近调整、完整来源集合、每来源原范围与当前范围和新增数量、文件身份、字节与逻辑摘要、身份格式及阶段。独占执行前全量复核，发生变化须重新确认。
- **Q232、Q233**　原字节前缀未改且只追加完全相同的重复操作时可告警并明确接纳，内存去重，不提高分界。混合追加分别核验。业务或回执冲突拒绝。等价改写不能使用该命令，保留异常原件并寻找可信原始材料。
- **Q234、Q235**　每次调整含独立标识、维护与转换标识、前次依据、完整范围、新分界、确认时间与核验依据。同一文件系统内整体持久发布，不覆盖原记录。可在仍有资格时多次明确授权，每次从最近一次有效调整向后核验，必要记录缺失不得跳过或重建。
- **Q236、Q237**　转换阶段为 `prepared → sealed → identity-switched → active`。替换身份前先持久化 sealed，永久关闭追加授权。原授权、调整记录、原身份及目标格式、正式完成依据永久保留，当前阶段单独受控原子更新，核验其引用关系。最新提交核验依据另行随写入更新。转换 active 与维护 active 含义不同。
- **Q238**　根据完整阶段、身份及授权材料判断进度。可信正式启用完成记录、正式业务回执或结束记录可证明已经进入对应受保护阶段。旧身份、新版身份、空控制日志都不能单独证明从未切换或已正式启用。矛盾或缺件时保持保护。
- **Q239、Q240**　原计划在首次 pending 中完整保存，第一条正式业务同行回执或控制结果永久承接计划及版本、摘要，后续步骤引用并补充结果。只有业务从未正式受理就已结束的提交可明确记录为无计划，保留归属、摘要、结束时间和版本，阻止迟到请求。
- **Q241**　兼容程序须能保持原执行语义才允许续办。仅能核验结果时可查询并在依据可信时结束。无法核验必要内容时保持保护，需要兼容程序。禁止自动改写旧计划。
- **Q242**　首次解析明确有效 ID 或唯一名称。多个同名、大小写匹配或多个默认 Inbox 须明确选择，三端均能区分候选项，确认不存在后才允许按原意创建。
- **Q243**　TUI、Web 从开始输入时绑定清单，刷新重排不改目标，目标丢失时保留内存输入并停止提交。主动切换才更新选择，默认候选变化须复核，失败恢复输入时保留原目标，不额外持久化正文。
- **Q244**　首次编辑从用户看到的完整实体版本开始核验。未改内容不发 PATCH、不产生提交。目标变化时保留输入并展示冲突，用户基于最新状态重新明确发起修改，服务端写入保护内最终核验。无关实体变化不阻止操作。
- **Q245**　上述授权中断、阶段关闭、计划异常、清单歧义、输入期间变化及旧编辑覆盖等反例纳入 S50 强制验收。尚未正式验收。

### 第二十轮 Q246–Q261 · 用户回复“全部 yes”

- **Q246**　`prepared` → 持久化 `sealed` → 替换并持久化新版身份 → 更新为 `identity-switched` → 完整复验 → 持久化正式完成记录 → 更新为 `active` → 再次复验。未退出维护仍不可启动服务。
- **Q247**　只允许下表 6 种组合续办或返回原完成结果。还须核对原转换归属、历史、控制记录及文件身份。其余 10 种组合均保持保护。

| 阶段 | 身份 | 完成记录 | 处理 |
|---|---|---|---|
| prepared | 旧 | 无 | 复核原范围 |
| sealed | 旧 | 无 | 复核后切换身份 |
| sealed | 新 | 无 | 核验已完成的替换 |
| identity-switched | 新 | 无 | 复验后完成启用 |
| identity-switched | 新 | 有 | 核验后更新阶段 |
| active | 新 | 有 | 返回原完成结果 |

- **Q248**　封存后到正式启用前，即使仍见旧身份，发现本机或远端追加、新来源、完全相同的重复或等价改写均保持保护。不得退回 prepared、删尾或再次接纳。恢复可信原件后仍无法解释则保留原目录另建副本。
- **Q249**　永久保留原授权、全部必要调整记录、最终分界及对应历史范围的核验依据。启用后的正常增长由最新依据核验，不固定整个现文件摘要，不增加持续远端检查点。
- **Q250**　区分受理前结束与已受理但零步骤结束。仅前者可无计划，明确未执行或恢复后未发现操作再结束均须保留原计划。
- **Q251**　当前代次必要计划缺失、摘要或类型冲突、引用不存在时，保护整个副本，可展示独立可核验的业务历史。合法无计划结束及已处理的历史缺失范围除外，必要时沿用显式换代。
- **Q252**　成功回执核对代次、提交 ID、请求摘要、计划版本及摘要、步骤顺序和类型、实际操作与实体 ID、清单 ID、进度和版本连续性。同一业务记录不得由不同计划重复认领。
- **Q253**　旧代次计划不完整时只展示独立可核验步骤，标明整体结果未知、执行资格永久失效。
- **Q254**　本机 API 增加稳定的不透明 `entity_version`，覆盖实体类型、完整 ID、字段集合、逐字段完整 HLC 和删除状态。同一历史重放稳定、由服务端复核，与提交状态版本分开，不改同步协议。
- **Q255**　版本检查覆盖针对已有实体的全部本机写入。编辑、完成状态、优先级、删除、恢复、清单改名和删除、移动及添加到已有清单均核验各自依赖的目标。无关变化不阻止，跨设备同步仍逐字段合并。
- **Q256**　首次受理前目标变化返回 `409 target_changed`，不消耗提交状态版本。`412` 仍专用于实例变化。部分完成保留原步骤，已受理意图按恢复规则处理，已完成返回原结果，标识冲突单独报告。
- **Q257**　明确覆盖须先处理原请求，展示原值、当前值及用户修改。用户确认后用新提交 ID 绑定刚展示的最新版本，再次变化须重新确认，不提供无条件强制覆盖。
- **Q258**　仅恢复精确完整 ID、当前确实已删除且业务内容与删除证据可核验的待办。未知 ID 拒绝，已恢复不重复写，内容不足禁止恢复。保留 Q28 的旧历史兼容及合法的跨副本恢复能力。
- **Q259**　Web 撤销绑定刚执行的删除提交 ID、操作 ID、删除后实体版本、原副本及当前服务实例。期间曾恢复、再删或改字段须重新核对。
- **Q260**　清单删除保留待办的 `list_id`，不级联删除、不自动迁移或重建。提供「未归属」视图，恢复时原清单失效须明确选有效归属。保留移动和恢复历史。
- **Q261**　转换矩阵及封存后变化、零步骤结束、计划损坏与回执冲突、旧代次、版本重放与同值重写、首次冲突与再次覆盖、异常及跨副本恢复、撤销和未归属场景均纳入 S50 强制验收。设计确认不代表产品验收通过。

### 第二十一轮 Q262–Q278 · 用户回复“全部 yes”

以下 17 项均已确认，尚待实现。第 3 节记录实验条件和限制。沿用 Q119 的显式空清单语义、Q200 的连续提交版本、Q250 的计划规则和 Q256 的首次冲突语义。

#### 首次受理之前

- **Q262**　在统一写入保护内，先查原结果，再做最终检查。若首次受理前确认目标已变，在返回 `409 target_changed` 前持久化独立的受理前拒绝凭据。绑定原副本、代次、提交 ID、摘要和原因，纳入本机控制材料的完整性核验。它单独证明该请求未被受理且不能再执行，区别于用户主动结束。提交状态仍为版本 0，不占业务序号，不同步、不存正文。相同请求只返回拒绝，异摘要报告标识冲突。先受理或结束的按原进度处理。写入不确定时保持保护，不宣称已阻止。
- **Q263**　可持久确认的受理前拒绝限于实例、副本、代次、标识和规范化内容均可信，且在写入保护内判定的业务前提冲突，包括原拟新建却已有匹配项。格式错误、路由错误、实例不符、标识冲突、未获得写入资格、超时和只读保护均不能代替原提交的终局证据。查不到仍可明确结束。查询须区分受理前已拒绝和暂未查到，旧的未查到响应不能覆盖可信拒绝。
- **Q264**　规范化请求摘要还绑定用户确认的完整实体 ID 和版本、清单选择方式及候选条件、删除操作 ID 和撤销所需原提交引用。修改条件即新意图。另行检查当前服务实例和本次执行资格，不把临时连接信息写入可跨重启核对的业务摘要。
- **Q265**　仅凭摘要不能还原差异时禁用直接覆盖，先查清旧请求已无法继续，再展示可核验现状、让用户重新输入并以新提交 ID 确认。若旧请求已成功或部分完成，先展示实际结果。不得把不确定状态当失败或从历史日志拼造原输入。

#### 查询与恢复资格

- **Q266**　增加绑定当前实例的本机 `GET /deleted/todos`、`GET /todos/{id}` 和 `GET /lists/{id}`。已删除待办列表分页，只列标题、完整 ID、删除时间和归属提示，详情按类型和完整 ID 精确查询。普通列表、事件快照和来源记录不扩大内容范围，禁止缓存，不向同步端开放。CLI 提供 `tsdo deleted` 和 `tsdo show <完整待办ID>`，TUI、Web 提供已删除视图。已删清单仅供查证。
- **Q267**　在一致读视图内返回可核实的当前字段、实体版本、当前生效的删除操作 ID、归属状态及相关清单版本，区分仍可见、已删除、未知和证据不足。按类型、完整 ID 和规范化的逐字段 HLC 回查真实操作，不能仅取最后一条来源。删除依据存在歧义时不签发恢复资格。写入时重新核验。
- **Q268**　直接恢复须能核验原创建操作及当前非空标题，已提供的字段及来源可解释，允许旧版缺少可选字段。仅有删除、仅有后续修改或正文尚未到齐时保留历史，说明缺项，等待补齐。缺创建本身不判整个副本损坏，跨副本原操作同等有效，不要求本机删除回执。
- **Q269**　预览并保留当前逐字段合并的内容、完成状态等，提示能核实的变化，不凭时间推断跨设备因果。恢复只解除删除并按需处理归属。删除操作没变但其他字段变了，也须重新展示确认。已恢复则提示当前状态，不写第二次。

#### 未归属、移动与撤销

- **Q270**　从同一次读取的待办和清单状态派生。区分原清单已删除、尚未找到、旧引用为空或缺失。按完整 ID 关联，同名替代不接管，原 ID 后来出现则刷新归属。已删除待办只在已删除视图标注归属，未归属不生成实体或操作。
- **Q271**　 CLI 增加 `tsdo ls --unassigned`，沿用 `--all` 包含完成项，TUI、Web 在零清单和有清单时都可访问、搜索和筛选，单列未完成数。允许对材料完整的未归属待办执行普通编辑、完成、删除和移动。虚拟视图不可作为新增或移动目标。新增先明确真实清单或新建意图，省略移动字段保留归属，显式空字符串按 Q119 解析并保存实际 Inbox ID。
- **Q272**　用完整 ID 保留可见选中项。离开可见范围即清空快捷键目标，不自动改投同一行号。已打开的编辑和删除确认保留原引用及内存输入，目标或上下文变化后停止直接提交，重新展示再确认。
- **Q273**　核对待办版本、用户看到的原归属状态和目标清单 ID、版本。原来未找到的清单到达、原归属改变或目标失效均停下复核。无关清单变化不拦截，已在目标清单时不重复移动。
- **Q274**　原清单仍有效时只恢复。失效时必须先选有效清单或明确新建，按需创建清单 → 内部 `todo.update` 写入新归属并保持删除 → `todo.restore`。共用一次提交计划，每步保存独立操作与回执，逐步复核。普通 PATCH 不开放编辑已删除项。CLI 可用 `restore <完整ID> --list <目标>`，无选择时停止，禁止默认改投。
- **Q275**　部分成功时展示并保留已成功的步骤，不自动续办。若已移动但仍隐藏，续办须核验移动后版本、生效删除、目标清单和原执行计划。目标再变或其他副本先恢复时停止，区分外部变化与本次成功。结束只阻止剩余步骤，不回滚已完成的移动。
- **Q276**　标题等必要内容尚未到达时显示只读的待补齐项，不计普通待办、不允许直接编辑或恢复。仅清单缺失、待办内容完整时按未归属展示。保留原操作、逐字段合并和迟到补齐，不承诺跨副本同时可见。
- **Q277**　Web 撤销按每次删除分别管理，旧提示、计时器和响应不能撤销或清理新删除。失效时提示重新查看，原清单失效时引导选择归属。恢复成功但被筛选隐藏时提供定位入口，不将快捷键焦点留在隐藏项。
- **Q278**　S50 强制验收加入受理前拒绝与中断、乱序响应、历史兼容、有效删除定位、无清单和隐藏焦点、重复撤销、恢复中断及跨来源迟到，三端双语覆盖。仍须用正式候选验收。

### 第二十二轮 Q279–Q294 · 用户回复“全部 yes”

以下 16 项均为已确认的设计决定。第 3 节区分现有实现、观察用覆盖层和独立模型。产品实现与正式候选验收仍待完成。

#### 受理前拒绝

- **Q279**　在本机控制日志中增加独立的 `rejected_before_acceptance` 记录。拒绝的提交状态版本保持 0。控制日志自身使用连续序号并累计核验完整性。控制日志序号、单个提交的状态版本和业务操作序号各自独立。
- **Q280**　先持久化能完整重建拒绝记录的 `pending` 意图，追加并持久化控制记录，再持久化 `stable` 核验依据。全部复核通过后才返回 `409 target_changed`。
- **Q281**　拒绝写入中断只能在维护状态下恢复。意图可信且原日志完整时，尚未追加就补原行，已恰好完整追加该行就只补核验依据。末行不完整、重复、另有记录、原前缀异常或必要意图损坏、缺失时保持保护。恢复时不得重新评估当前目标来改变原拒绝。
- **Q282**　以副本、代次、提交 ID 为互斥依据。同一归属的拒绝与受理计划、成功回执、未执行结果、结束记录或另一条持久拒绝记录共存时，整个副本进入保护。高版本不能覆盖矛盾证据，普通重复请求仍只返原结果。
- **Q283**　对可信已拒绝的提交再请求结束，返回原拒绝，不追加结束记录、不增加版本。可停止提醒，仍可查询。
- **Q284**　换代后旧拒绝依据可信时仍可证明当时未受理，依据缺失或无法核验时显示结果未知。旧代次永久失去执行资格。

#### 已删除待办分页和一致读取

- **Q285**　按当前生效删除操作的完整 HLC 降序、完整待办 ID 升序，每页固定 20 条。删除时间无法核实时单独标注并稳定排列。
- **Q286**　游标绑定服务实例、查询条件、完整排序位置和已删除列表的视图版本。视图变化时停止续读，提示从首页刷新。接受频繁变化时可能需重新翻页的代价。
- **Q287**　视图版本覆盖删除、恢复、重删、迟到并生效的删除、标题、当前删除依据、归属 ID 和提示、顺序及成员集合。无关清单修改、未胜出的操作和未展示字段的变化不使分页失效。详情和写入另行复核完整实体版本。
- **Q288**　参数重复、为空、非法或游标无效返回 `400 deleted_request`，视图已变化返回 `409 deleted_view_changed`，服务实例变化返回 `412`。正常末页返回 `200` 且无下一页游标。CLI 提供 `tsdo deleted --cursor <游标>`，TUI 和 Web 提供上一页、下一页及刷新。
- **Q289**　服务端在统一读取保护内获得展示已删除列表、详情及清单归属所需的状态和版本。普通未归属视图同样处理。禁止客户端拼接不同时间读取的待办和清单。
- **Q290**　三端将响应绑定到当前实例、查询、页面和选择目标。切换视图或重新加载后丢弃过期响应，禁止旧响应影响选择、恢复按钮和快捷键目标。

#### 中断后的恢复执行资格

- **Q291**　每一步成功回执保留实际操作 ID、涉及实体、该步执行后的完整实体版本、生效删除依据、实际归属和下一步所需清单版本。重启后继续核验原基准，不用重启时的最新状态替代。
- **Q292**　原清单在创建目标前出现时停止并重新确认。目标已建但尚未移动时保留新清单，停止并重新确认。移动正式完成后解除原清单依赖，仍须核对当前待办、目标清单、生效删除和原计划。
- **Q293**　本次执行结果与当前待办状态分别展示。可信回执证明恢复成功、随后又被删除时保留原成功，显示当前已删除及其来源。恢复新删除必须另行确认并使用新提交。其他设备先完成恢复不能算作本次成功。
- **Q294**　将版本 0 拒绝记录完整性、中断、矛盾证据、翻页期间恢复和重删、迟到响应、原清单迟到、多步恢复和成功后被覆盖等正反例纳入 S50 强制验收，覆盖 CLI、TUI、Web 的中英文交互。尚未正式验收。

#### 与前轮的衔接

| 已确认的约束 | 第二十二轮如何适用 |
|---|---|
| Q155、Q170–Q174、Q200–Q204、Q256、Q262–Q264 | 版本 0 只能说明尚无正式受理。暂未查到与可信拒绝都可为 0，须先核验完整控制日志及记录类型，再合并正版本。拒绝的 pending 必须按 Q281 恢复，不走“解除业务意图后重试”。 |
| Q111、Q189、Q204、Q238–Q240、Q250–Q251 | 相同请求重发只返回已有结果。Q204 同正版本相同结果的去重规则不适用于两条持久拒绝。先结束且从未受理可无计划，先拒绝则不再写结束。正常核验依据对同一行的引用不算第二条拒绝。 |
| Q125、Q138、Q185、Q205、Q253、Q283–Q284 | 停止提醒不取消提交。迟到的“未查到”不能清掉拒绝。拒绝无重试资格，旧代次可查的结果与永久失去执行资格分别表达。 |
| Q254–Q255、Q266–Q273、Q285–Q290 | 分页只保证展示的一致性。仅未展示字段变化时可继续翻页，已开的详情与恢复授权仍要复核。页码、行号、来源历史末项、业务向量都不能单独代替生效删除及目标版本。 |
| Q118、Q224–Q228、Q252、Q274–Q275、Q291–Q293 | 每步以该步完成时的证据为准。只在移动正式完成后解除对原清单的依赖。重启不补发、不借用最新状态重建授权。已证实成功后再被覆盖与最初写入就未生效须分开判断，后者见 Q303–Q304。 |

### 第二十三轮 Q295–Q310 · 用户回复“全部 yes”

以下 16 项均为已确认的设计，尚待实现。原提问前的实验见第 3 节“第二十三轮提问依据”。接手后的实验另列在“第二十四轮提问依据”。

#### 客户端记录与跨端找回

沿用 Q110–Q118、Q125–Q129、Q133、Q135–Q138、Q185–Q189、Q205、Q227–Q228 和 Q262–Q265。三端在发送前可靠保存最少信息，不额外保存正文。原副本换端口后须重新核验。端口、路径或复制来的身份不能单独证明归属。客户端记录只用于找回和提醒，结果以本机可信证据为准。

- **Q295**　经核验整笔成功、已结束、受理前已拒绝或整笔明确未执行后，清理客户端待核对记录。整笔明确未执行仍可从可信的原提交详情明确重试。部分完成且尚未结束时保留，不能因后一步未执行清掉整笔。
- **Q296**　停止提醒仅影响当前记录所在的客户端存储，CLI 与 TUI 共享，Web 限当前浏览器同源。提供重新显示入口。部分完成、恢复后仅知当前未发现、暂未查到、无法核验均不按时间自动清除。旧代次单列只读。
- **Q297**　只有新提交或用户明确找回才能建项。原副本、代次、提交 ID 定位唯一项，摘要另核。响应只更新仍匹配的本次记录，事务内复核先后顺序和版本。版本 0 的可信拒绝优先于未查到。清理失败仅提示本地残留，不能重发业务。
- **Q298**　CLI 和 TUI 的待核对记录放在当前用户专用、独立于副本目录的持久应用数据目录。跨进程锁内重读、合并并持久发布。保留数据重装可继续核对。彻底卸载前说明外部残留，另行明确清理该副本的客户端记录，不自动抹除其他副本或浏览器记录。
- **Q299**　Web 使用 IndexedDB，在待核对记录的事务完成后才发送业务请求。原端口换实例须重验副本，换端口或浏览器时提示本地记录可能不可见，提供手动找回。不能因换端口后列表为空就认定没有旧提交。
- **Q300**　三端均可从经过核验的本机服务分页查当前副本的提交摘要，含部分完成及可查的旧代次。按完整 ID 精确查，跨代次重名时明确选择。仅展示必要元数据，不返回原请求正文，不通过同步、SSE 或裸路径开放。
- **Q301**　不增加发送前的服务端预登记。只有原客户端留证时，自动找回限该存储。原记录丢失且服务无依据时明确说明无法还原。仅凭 ID 未查到不能重试，有原绑定时仍可按 Q126 请求结束。代价是此类请求无法保证跨端找回。
- **Q302**　从另一客户端查到原提交时，允许用户明确接手。先重新核验原绑定、当前执行者、版本与目标，补齐并核对必要输入，在本端可靠保存后再明确执行。只拿到 ID 或摘要不构成授权，依据不足只查证，不自动接手。

#### 业务写入与时钟

沿用 Q92–Q93、Q155–Q159、Q252、Q291–Q293。适用于每一步本机业务操作，包括恢复。参见[时钟](internal/clock/hlc.go#L71)、[重开](internal/core/core.go#L46)及[逐字段合并](docs/protocol.md#merge-rule)。

- **Q303**　在统一保护内，落盘前按原基准预验所需字段都能胜出，发布前复核当步结果。写后与预期矛盾时停止后续步骤，保留证据并进入保护。既不报成功也不当作未执行。后来才被覆盖仍按 Q293。
- **Q304**　本机新操作必须严格晚于已观察到的最大完整时钟。同毫秒继承计数上界，禁止回绕。计数耗尽时先拒绝本次写入，待物理时间越过该毫秒后重新核验，不自动等待重发、不人为推进墙钟。远端仍按原协议合并。

#### 默认更新与指定候选

沿用 Q2、Q4、Q6–Q7、Q15–Q16、Q45–Q46、Q51、Q62、Q83、Q97、Q121、Q152、Q182。旧程序仅作验收夹具，新版不能约束已发出的旧程序。以下选择发生在首次指定目标时，受管理安装转换续办仍固定原目标与摘要。

- **Q305**　默认仅选择合格正式版，安装过 RC 也不自动订阅。没有可用正式版则说明原因，不回退到旧登录版、不改选 RC。试用每个 RC 必须明确指定完整标签。
- **Q306**　安装器和更新命令按相同规则选版。两端省略版本或显式用 `latest` 均选择默认目标。仅安装器沿用 `TSDO_VERSION`，显式命令行优先，环境变量可明确固定 RC。显式空值、重复选项或非法选择报错，不悄悄改用默认值。
- **Q307**　发布标签限 `vX.Y.Z`、`vX.Y.Z-rc.N`，N 从 1 开始，数字不带多余前导零。构建和发布统一带 v，读取现有程序内嵌版本时允许省略 v。拒绝其他预发布别名及构建后缀作为发布目标。
- **Q308**　发布源返回不匹配的标签、草稿或与标签矛盾的预发布标记时，安装器与更新器均拒绝，下载程序和停服前给出原因。默认先解析出具体标签，显式指定必须与返回标签完全相符。工作流按标签校验预发布标记，仍保留草稿审批，不自动发布。
- **Q309**　指定更高的 RC 即可选中。同版重装、同代降级须同时显式指定目标和强制安装。单独强制不允许默认回退。`--check` 分开报告版本方向、本机能力和所需操作，不将“允许强装”报成“发现新版”。
- **Q310**　S50 强制验收加入存储失败、并发清理、换端口和换副本、跨端查证及接手、同毫秒和计数边界、旧 full 与 lite 选择 RC、发布标记错误及强制回退。三端涉及的交互及安装更新提示覆盖中英文。仍按 Q9、Q46、Q61–Q62 记录实机范围和副作用。

### 第二十四轮 Q311–Q328 · 用户回复“全部 yes”

第二十四轮发出后，用户在下一会话明确回复第 4 节“全部 yes，然后继续”。链接沿用旧行号 415，当时第 4 节已移至 480 行，列出 Q311–Q328。两次答复分属两轮。以下 18 项均已确认，尚待实现。实验范围见第 3 节。

#### 提交找回和跨端输入

Q295 要清理整笔明确未执行的提醒，Q297 要防止迟到响应重建已清理项。用户从详情重新发起同一提交后，服务仍可能暂时只知道**上一次**未执行。Q111、Q131、Q133、Q264 已要求区分字段是否提供、保留原条件并核对规范化请求。

| 题号 | 需要决定的问题 | 已确认的处理 |
|---|---|---|
| Q311 | 从详情重试后又查到原版本的“明确未执行”，是否继续提醒？ | 继续。重试、续办、结束前记录本次动作、原状态版本和本次本地记录标识。同版本的旧结果只说明上次尝试。可能已发出时，等到有可信的新结果再按 Q295 清理，部分完成仍保留。结束还要核对整笔已结束、已完成或原本就被永久拒绝。当前实例已失效时重新核验，不自动重发。 |
| Q312 | 跨端接手是否要能补齐另一个客户端才有的输入？ | 三端都提供专门的续办输入。可信计划保留所需字段名、是否提供、规范化规则版本和原目标条件，沿用原计划核验，不额外存正文。需要时能重新输入多行备注、日期、优先级、清单选择等。不得静默补默认值。缺少必要能力或原依据时只允许核对和符合条件的结束。 |
| Q313 | 标题和清单名的首尾空白按哪一端处理？ | 新输入的新增、改名、修改和续办统一按 Go 的 Unicode 空白规则处理首尾，保留内部字符和备注原文。三端从同一规则计算摘要，显示确认内容。保留 U+FEFF，不按客户端各自的 trim 改写。不重写历史，未修改的旧内容不触发写入。 |
| Q314 | 新输入的截止时间带有非零小数秒时，是否拒绝静默丢失精度？ | 保持按整秒存 UTC。非零小数秒明确报错并提示改为整秒，零小数可规范化。日期仍按 UTC 零点，等价时区表示得到同一时间。严格校验在创建清单之前完成，历史不改。 |
| Q315 | 服务端提交摘要翻页期间进度改变，是否要求刷新？ | 待核对提醒与服务端历史分开展示。后者每页 20 笔，按最近可核验的结果时间降序，同值按代次及完整提交 ID 稳定排列，时间未知单列。游标绑定实例、查询、位置和展示内容版本。成员、排序或展示进度变化就从首页刷新。详情和执行资格单独复核，不把历史页当作授权。 |

#### 客户端记录和卸载

Q114 允许原目录换端口后重验。Q298 要求独立存放记录，彻底卸载与额外清理分开。[T22](.scratch/tailcat/issues/22-safe-uninstall.md) 的删除资格、旧格式保护和维护限制全部保留。客户端只能看到本用户当前存储，不能证明其他用户或浏览器没有记录。

| 题号 | 需要决定的问题 | 已确认的处理 |
|---|---|---|
| Q316 | 原副本已删除或服务不可用时，能否离线处理本端提醒？ | 提供无需启动服务或创建目录的本地入口，可查看最少信息、停止或恢复提醒、单独确认清理指定记录。Web 在可用的同源界面处理。清理前说明可能丢失唯一线索，按原副本、代次和本次记录复核，记录变化则停止。清理从不代表结束或授权重试。 |
| Q317 | 彻底卸载时，未解决的提交是否需要额外损失确认？ | 在原本允许删除的前提下，显示服务端未解决项和本用户可见的待核对项，说明其他存储不可见。仍有未解决项或不能确定本端提醒范围时，单独确认放弃核验与续办机会，普通 `--yes` 不代答。确认后及停服独占时复核，范围变化则中止删除。服务端依据异常按原规则保留副本。保留数据卸载不受此项影响。 |
| Q318 | 记录目录与副本重叠，或原目录改名后，如何认领和保护记录？ | CLI/TUI 记录目录无法可靠定位时不回退工作目录。与副本同址或嵌套（含别名）时禁止依赖该存储发送请求，阻止有误删风险的递归卸载，仍允许安全读取和保留数据停服。同一目录改名在独立身份与原绑定全部复核后允许找回。复制或跨卷迁移缺少连续证明时不继承执行权。 |

#### 业务时钟和同步进度

Q303–Q304 确定本机新操作必须生效，计数耗尽拒绝、不回绕。以下不改变逐字段合并规则、同步消息格式或现有远端五分钟偏差上限。Q321 的前提只用已确认的计数耗尽场景。Q322–Q323 处理远端已有超前记录，独立于本机回拨的选择。

| 题号 | 需要决定的问题 | 已确认的处理 |
|---|---|---|
| Q319 | 哪些操作推进业务时钟，观察本身是否消耗最后一个计数？ | 重放及运行时按已核验、连续落盘的业务历史维护上界，包括未胜出的字段写入。缺口缓存和跳过的记录不计。观察只抬高上界，同毫秒见到 4,294,967,294 后仍能写一次。耗尽只挡需要新业务时钟的步骤，其他条件满足时仍可查证、结束、接收远端合法历史。 |
| Q320 | 系统时间回拨使历史领先本机超过五分钟时，是否暂缓新的本机业务写入？ | 暂缓，告知偏差和恢复条件。差值回到五分钟以内（含边界）后，用户再发起时复核计数和目标。保留原历史、读取和符合条件的同步，不因时间偏差单独判损坏或改系统时钟。代价是严重回拨期间也无法离线编辑。 |
| Q321 | 时钟计数耗尽时，已经符合受理条件的提交是否要留下可核对的结果？ | 通过归属、内容和目标核验且允许写控制记录时，在统一保护内正式登记尝试，持久化该步明确未执行，消耗一个提交版本，不占业务序号。已成功步骤保留。普通迟到请求只查结果，须用户明确重试或续办。无法受理或不能完成持久化时沿用原不确定性及保护规则。该结果不使用版本 0 的受理前业务冲突拒绝。 |
| Q322 | 同一来源同一序号出现两份不同内容，其中一份时间超限，是否先处理冲突？ | 对来源、序号和时钟归属均合法的操作，先和本批、已有日志、缺口缓存比较。发现矛盾仍整批拒绝，沿用直接对端隔离。单纯超前则暂缓该操作，不推进向量，不据此隔离对端。 |
| Q323 | 单个来源因时钟偏差积压时，是否让其他来源继续补齐？ | 是。在现有授权、前缀核验、批量和并发限制内分来源推进，不伪造向量、不跳过同来源缺口。区分可达、同步仍未补齐和历史告警。仅报告有依据的原因，重复告警有界汇总，补齐后解除当前提示。 |

#### 发布候选和续办

Q16 已禁止当前版本无法识别时自动覆盖，Q45 规定本地候选目录恰有三程序和校验清单，Q97、Q121 已固定原目标及离线原件要求，Q152 限定兼容能力。下列决定不增加自动覆盖例外。Q305–Q309 只授权选版，未授权发版。

| 题号 | 需要决定的问题 | 已确认的处理 |
|---|---|---|
| Q324 | 发布标签和校验都对，程序内嵌版本或能力不符，是否仍要阻止替换？ | 是。候选带可离线读取的版本、平台、发布类型和兼容能力说明，随程序一起校验。正式替换前核验，冲突、缺失或不兼容均在停服前停止。未注入版本的源码构建标为开发版，避免被识别为旧正式版。保留 Q16 手动安装及 Q31 旧版路径。 |
| Q325 | 是否保留自定义发布仓库，并让更换发布源成为单独确认的动作？ | 保留 `TSDO_UPDATE_REPO`。检查和首次安装显示来源。受管理安装记录已确认的仓库，变更时明确确认并复核，`--force` 不代答。转换续办不因环境变化切换来源，Q121 的原件离线续办仍可用。 |
| Q326 | 转受管理安装时，是否为中断续办保留已校验的候选原件？ | 在正式转换前保存已核验的目标程序原件、校验依据和原目标绑定，保存失败不进入转换。仅供用户显式续办时重新核验，不能直接运行遗留临时程序。完成后清理本次专用副本，不删用户原件。接受临时增加磁盘占用。 |
| Q327 | 发布草稿是否与受验候选共用同一批文件，安装脚本如何提供？ | 草稿仅附 Q45 的四个受验文件，安装脚本由对应版本源码提供，在发布说明列出固定版本入口。验收绑定实际程序字节、源码版本和脚本。重建导致文件改变须复验受影响项，禁止用相同标签沿用旧通过结论。仍由用户另行授权创建草稿及发布。 |
| Q328 | 本轮决定对应的正反例是否全部列为 S50 必测项？ | 本轮各项确定后对应的正反例都纳入。覆盖同版本迟到查询、跨端补输入、分页变化、记录残留和误删、回拨与计数、冲突及跨来源补齐、候选身份、换源、中断和重建。沿用 Q9、Q46、Q61–Q62、Q310 的平台、真实升级、副作用及三端双语要求。 |

### 以前各轮已保留的开发记录

### 本轮双机复验与反例

- `cmd/s30_test.go` 的 TestS30 加入 `separate` 异网模式，s30Setup 在真机排除传输调试开关。s30RejectedUnseen、s30Peer、s30Admin 和 TestS30UnseenRefusal 要求本机 API 明确返回 HTTP 409 与 `nearby_closed`，再次核对申请和历史。对端只传固定错误类别。
- `cmd/s39_test.go` 的 s39HadContact、offline、TestS39 在恢复计时前重新核对双方状态与本地修改，先前有过成功联系也拒绝。s39WatchPath、path 持续采样直至双方收敛，短暂中断不能被后续样本覆盖。新增 TestS39WatchPath、TestS39OutageContact。`internal/netx/s39.go` 的 s39Sample、ObserveS39 与 `internal/netx/s39_test.go` 的 TestS39ControlPathExcluded 在真机排除无效、回环和控制隧道地址。
- 新增 `test/testdata/s39_fedora.sh`，用普通用户的 pasta 私有网络及用户命名空间运行 Linux 测试程序，验证隔离后才在内部阻断双向 UDP，复核规则与出站丢包计数。脚本只用于预部署的 `direct-relay`。宿主网络无改动。正式应用逻辑无新改动。
- 对齐 `.scratch/tailcat/README.md`、`.scratch/tailcat/spec.md`、`.scratch/tailcat/acceptance.md`、`.scratch/tailcat/issues/07-nearby-pairing.md`、`.scratch/tailcat/issues/10-reconnect.md`、`docs/tailcat.md` 与 `HANDOFF.md`。未暂存、提交、推送、创建 PR 或发布。
- 以下是原工作树与既有提交的历史记录。早先“未执行双机命令”只描述当时的运行，最新结论以上方和第 3 节为准。

2026-12-31，已将 [PR #5](https://github.com/Tao31415/tsdo/pull/5) 的 6 个提交 squash 合入 `main`，合并提交 `f1159d9` 与 `eef2736` 文件树相同。本地和远端 `main` 均已更新，旧功能分支已删除。随后从最新 `main` 创建 `test/t03-group-boundaries`。以下 T03 及 S30、S39 验收改动均只在本地工作树，未提交、未推送、未创建新 PR。

### 2026-12-31 续验改动

- `cmd/s30_test.go` 的 s30Original、s30Result 复核原清单、待办和逐条来源。s30Loopback、s30Admin、s30Peer 与 `internal/discovery/s30.go` 的 S30Loopback 给每次回环演练安排临时端口。真机的标准组播端口、TTL、严格列表断言均保留。
- `cmd/s39_test.go` 的 s39Run.local、transportOK、s39Replica.path、TestS39、TestS39Configuration 和 TestS39TransportOverrides 增加本机指定路径、两端调试设置检查和写入前重新采样。`internal/netx/s39.go` 的 S39Sample.Continues、Advanced 及 `internal/netx/s39_test.go` 验证路径、身份和计数连续性。
- `internal/testrelay/relay.go` 抽出 newWithGate。新增 `internal/testrelay/s39.go` 的 NewMetered，只读专用 DERP 发出的汇总包数。新增 `test/s39_switch_test.go` 的 TestS39Switch 与 `test/testdata/s39_switch_test.go` 的 TestS39LoopbackSwitch。只在本机临时依赖副本的两个 UDP 发送函数处丢包，同一对后台直连、中继、恢复直连。无产品行为变更。
- 更新 `.scratch/tailcat/README.md`、`.scratch/tailcat/acceptance.md`、`.scratch/tailcat/issues/07-nearby-pairing.md`、`.scratch/tailcat/issues/10-reconnect.md`、`docs/tailcat.md` 和本文件。未进行远程操作、提交或发布。

### 前轮 S30、S39 验收工具

- 新增 `cmd/s39_test.go` 的 TestS39、TestS39Configuration、s39Replica。用两个独立进程的正式后台，核对签名名单、连续向量、各自写入的实体和逐条历史。默认仅回环，真机模式需选择并确认外部环境。新增 `internal/netx/s39.go` 的 ObserveS39、S39Sample.Advanced 与 `internal/netx/s39_test.go` 的 TestS39PathEvidence。只读当前获授权的同步连接，不主动发探测包，均受 `s39` 构建标签限制。
- `cmd/server.go` 的 serveReplicaWithInfo 接收 networkFactory，正式入口仍传 netx.NewTailcat。`cmd/group_test.go` 的 startReplicaWithNetwork 供测试观测同一服务实例，启动、退出和快照请求错误只报告错误类型。S39 写入操作时只用合成来源。
- 原 `cmd/s15_remote_test.go` 移至 `cmd/test_peer_remote_test.go` 并共用 workerCommand、linuxWorker、uploadTestPeer 和 testWorkerLifecycle。`cmd/test_peer_test.go` 统一 startTestPeer、peerTimeout、useTestAdapter。`cmd/s15_test.go`、`cmd/s30_test.go`、`cmd/s39_test.go` 各自提供对应的 WorkerLifecycle 测试。保留预部署方式，使用本地 Linux 程序时以同一 SSH 连接校验、运行和清理。
- 已更新 `.scratch/tailcat/README.md`、`.scratch/tailcat/acceptance.md`、`.scratch/tailcat/issues/07-nearby-pairing.md`、`.scratch/tailcat/issues/10-reconnect.md`、`.scratch/tailcat/issues/19-remote-migration.md` 的共用程序链接、`docs/tailcat.md` 和 `HANDOFF.md`。保留原 T03 修改。

### T03 原有改动

- `cmd/devices.go` 的 newDevicesCmd 与 `internal/i18n/i18n.go` 的 group.leaveAdmin、group.endAlone 分别提示多人组先转交和单人组显式结束。未修改权限或组记录。
- `internal/tui/devices.go` 的 devicePanel.render 在保留离线状态的同时显示转交要求。`internal/api/web/app.js` 的 renderDevices 和 `internal/api/web/index.html` 增加中英文提示，签发邀请按钮也关联双向合并警告。
- `cmd/handoff_test.go` 抽出 executeDeviceCLI。新增未跟踪文件 `cmd/group_boundaries_test.go`，包含 TestAdminExitOfflineRoster、TestOrdinaryJoinHistoryBoundary。提交时包含此文件。`internal/tui/devices_test.go` 增加 TestAdministratorExitPanel、TestOrdinaryInvitationWarnings。
- 更新 `README.md`、`docs/README.zh-CN.md`、`docs/tailcat.md`、`CHANGELOG.md`、`.scratch/tailcat/README.md`、`.scratch/tailcat/acceptance.md`、`.scratch/tailcat/issues/03-ordinary-invitation.md` 和 `HANDOFF.md`。以下 T10 和 T17–T22 为已合并的历史改动。

### T10 自动重连与十副本恢复

- `internal/sync/engine.go` 的 cycle、enqueueLocked、dispatchLocked、syncPeer、OnLocalOp 和 recordLocked 让周期补齐、即时推送和仅核验共用四个名额。每成员最多一个在途和一个合并等待项，已知不可达的重试最多占三个名额。每成员独立指数退避至 30 秒，成功清零，允许显式提前重试。
- `internal/netx/tailcat.go` 的 tunnel.roundTrip、TailcatNet.Peers、RoundTrip 及 `internal/netx/verify.go` 的 link.exchange 在传输错误后标记失效，下次发现时按原身份重建该对端的核验和同步通道。未改凭据、名单、授权或超时。保留 T19 和 T22 原有改动。`internal/testrelay/relay.go` 的 NewWithGate 只控制测试中继的新会话。
- 新增 `cmd/reconnect_test.go` 的 TestTailcatRestoreRelay、continuousOrigins，`internal/netx/reconnect_test.go` 的 TestTailcatReconnectOneWay，`test/schedule_test.go` 的 TestOfflineBackoff 和 TestBoundedFanout。额外标签 `s49` 启用新增的 `cmd/scale_test.go` 的 TestS49、checkScale 和 `internal/netx/scale_test.go` 的 TestS49RetryTraffic、trafficMeter。
- 本轮修改 `README.md`、`docs/README.zh-CN.md`、`docs/architecture.md`、`docs/protocol.md`、`docs/tailcat.md`、`CHANGELOG.md`、`.scratch/tailcat/README.md`、`.scratch/tailcat/spec.md`、`.scratch/tailcat/acceptance.md`、`.scratch/tailcat/issues/10-reconnect.md`、`.scratch/tailcat/issues/07-nearby-pairing.md` 和本文件。S30 准备和清理命令与控制进程一样禁用 SSH 转发。本轮未运行双机命令。以下 T17–T22 为承接的历史。

### T22 安全卸载

- `cmd/ops.go` 的 newUninstallCmd 用 Cobra 输入输出，检查参数，支持中英文确认。`internal/i18n/i18n.go` 补充删除损失、先转交和续办提示。`--yes` 仍显示损失并执行全部检查。
- `internal/proc/remove.go` 的 PrepareUninstall、Uninstall.checkRemovable、checkMembership、Uninstall.Run、removeStopped 在确认前核对服务、目录与角色，确认后重查原实例与目录，停服后独占端口和目录再复核。复用 CanEnd、CanInvite、CanLeave 与已核验的持久交接状态，未改组协议。保留数据只检查服务。`internal/proc/replica.go` 抽出 stopBound 共用停服和等待逻辑，错误仅报告类型、超时或 HTTP 状态码。
- `internal/netx/tailcat.go` 的 VerifyMember 在成功且原连接仍匹配时保留新的验证通道，关闭旧验证通道，沿用同一同步通道。解决离线成员重开后新核验成功、旧连接发不出转交提议的问题。
- 新增 `cmd/uninstall_test.go` 的 TestUninstallMember、TestUninstallAdmin、TestUninstallKeepData、TestUninstallSafety、TestUninstallReplacedDirectory、TestUninstallReplacedService、TestUninstallKeepTransfer、TestUninstallRoleChanged。`cmd/group_test.go` 的 startReplicaWithInfo 支持命令先停服。新增 `internal/netx/uninstall_test.go` 的 TestTailcatUninstallHandoff、uninstallStopped、wrongReceipt。`internal/netx/tailcat_test.go` 和 `internal/netx/nearby_test.go` 的 replica 夹具支持关闭本机监听，`internal/netx/succession_test.go` 复验缺件与冲突下拒绝删除。
- 文档更新涉及 `README.md`、`docs/README.zh-CN.md`、`docs/architecture.md`、`docs/protocol.md`、`docs/tailcat.md`、`CHANGELOG.md`、`.scratch/tailcat/README.md`、`.scratch/tailcat/spec.md`、`.scratch/tailcat/acceptance.md`、`.scratch/tailcat/issues/01-local-replica.md`、`.scratch/tailcat/issues/16-succession.md`、`.scratch/tailcat/issues/22-safe-uninstall.md` 和本文件。以下 T17–T21 均为原有工作树历史。

### T20 中断恢复

- 新增 `internal/group/migration_recovery.go` 的 migrationReturn、rememberMigration、matchesMigration、destination、canReplaceMigration。原成员签署仅针对同一重建组的重新核验依据，本机另签登记信息。修改 `internal/group/record.go`、`internal/group/group.go`、`internal/group/join.go`、`internal/group/rejoin.go`、`internal/group/nearby.go` 的记录校验、独立状态、ResumeJoin、CancelJoin、clearJoin、成对互斥与申请身份检查。
- `internal/group/migration.go` 和 `internal/group/migration_commit.go` 的 StartMigration、CheckMigration、ShowMigration、ApproveMigrationTarget、DetachMigration、resumeRotation、BindMigration、RedeemMigration 绑定原签名、原期限、指定登记和原副本。仅在持久退组前签署重新核验依据。修改 `internal/group/rebuild.go`、`internal/group/handoff.go`、`internal/group/migration_handoff.go` 的 priorGroup.ReplaceAfter 和 preparePrior，仅向接任者补充必要的替换期限。
- `internal/api/migration.go` 和 `internal/api/delivery.go` 的 migrationLocal、exchangeMigration、exchange 和 retrieve 复用交付路径，先查已绑定申请的原结果，签名证明无结果才允许在原期限内重发。本机取消中断在途请求。`internal/apiclient/client.go`、`internal/apiclient/migration.go`、`cmd/devices.go`、`cmd/migration.go`、`internal/tui/devices.go`、`internal/tui/migration.go`、`internal/i18n/i18n.go`、`internal/api/web/app.js`、`internal/api/web/index.html` 补充两端的明确选择、剩余登记和三端双语反馈。
- 新增 `internal/group/migration_recovery_test.go`、`internal/netx/migration_recovery_test.go`，扩展 `internal/tui/migration_test.go`。更新 `.scratch/tailcat/issues/20-migration-recovery.md`、`.scratch/tailcat/README.md`、`.scratch/tailcat/spec.md`、`.scratch/tailcat/acceptance.md`、`README.md`、`docs/README.zh-CN.md`、`docs/tailcat.md`、`docs/protocol.md`、`docs/architecture.md`、`CHANGELOG.md` 和本文件。
- 以下 T17–T19、T21 记录均来自此前工作树，勿重复改动或部署。

### T19 异网复验

- `internal/netx/tailcat.go` 的 newTunnelWithDialTimeout 让调用者选择拨号时限，newTunnel 仍默认 5 秒。`internal/netx/migration.go` 的 MigrationClient、`internal/api/api.go` 的 Pairing 接口和 `internal/api/migration.go` 的 migrationLocal 给首次核验及原通道查询留出最多 9 秒拨号、9.5 秒请求时间。普通配对、确认和兑换未变。不重复提交，不改签名、窗口或结果期限。
- `internal/testrelay/relay.go` 增加 NewWithConnectHook。`internal/netx/remote_migration_test.go` 的 TestTailcatMigrationSlowRelay 真实延迟新 DERP 连接 5.5 秒。修复前后和异网对照详见 [T19 异网复验](.scratch/tailcat/issues/19-remote-migration.md#异网复验通过)。

### T21 重建后转交

- 新增 `internal/group/migration_handoff.go` 的 originMessage、preparePrior、acceptPrior 和 priorGroup.digest。`internal/group/rebuild.go` 的 validPrior 分开验证原始重建关系和当前副本保管的记录。`internal/group/handoff.go` 的 succession.PriorDigest、ChangeAdmin、receiveHandoff 和 `internal/group/sync.go` 的 Present、Accept 把摘要绑定到确切提议，只在已持久交出时发给选定接任者。接任记录和重新签署的前组证据一次落盘。`internal/group/migration.go` 的 MigrationProposal.valid 与 CheckMigration 验证创组证明和现任副本签名。
- 新增 `internal/group/migration_handoff_test.go` 的 TestMigrationHandoffProof、TestMigrationHandoffRemoval，`internal/netx/migration_handoff_test.go` 的 TestTailcatMigrationHandoff、TestTailcatMigrationHandoffDelivery。`cmd/migration_test.go` 增加 TestMigrationHandoffCLI。`internal/i18n/i18n.go`、`internal/api/web/app.js` 的 transfer.confirm.start、transfer.confirm.accept 在 CLI、TUI、Web 中英文说明核验失效和接任后重新核验。
- 更新 `.scratch/tailcat/issues/19-remote-migration.md`、`.scratch/tailcat/issues/21-migration-transfer.md`、`.scratch/tailcat/README.md`、`.scratch/tailcat/spec.md`、`.scratch/tailcat/acceptance.md`、`docs/tailcat.md`、`docs/architecture.md`、`docs/protocol.md`、`docs/README.zh-CN.md`、`README.md`、`CHANGELOG.md` 和本文件。

### 先前工作树的改动

#### 2026-12-31 首次异网实测（历史记录）

- 仅更新 `.scratch/tailcat/issues/19-remote-migration.md` 的异网实测、慢速链路复现，`.scratch/tailcat/acceptance.md` 的 S15，`.scratch/tailcat/README.md`、`.scratch/tailcat/spec.md`、`docs/tailcat.md` 的 T19 状态及本文件。
- 本轮未改工作树代码。用临时 Go overlay 在 `internal/api/migration.go` 的 migrationLocal 申请分支区分解析、StartMigration、callback 和 ShowMigration 四阶段，`cmd/s15_test.go` 的 TestS15 只记录固定错误类别、窗口及申请是否存在。覆盖层已删除。

#### T19 续验改动

- 新增 `cmd/s15_remote_test.go`。s15Peer、s15LinuxWorker、s15Command 使用一条 SSH 连接准备、核对摘要、运行和清理临时程序，保留原预部署模式。TestS15WorkerLifecycle 检查正常退出、程序失败、传输截断及校验失败。
- `cmd/test_peer_test.go` 抽出 testPeerSSH 和 runTestPeer，共用主机限定与进程管道。`cmd/s15_test.go` 的 TestS15 在对端就绪后才创建旧组测试邀请。
- 更新 `.scratch/tailcat/issues/19-remote-migration.md` 的双机步骤、`.scratch/tailcat/acceptance.md` 的 S15 证据和本文件。业务代码未在本次续验中改动。

#### T19 本次改动

- `internal/group/migration.go` 的 currentMigration、MigrationRemaining、Withdrawal、recheckPrior 及 conflicts 区分开窗和签发期限，拒绝后续申请，使用迟到的可信移除和冲突终止原申请。`internal/group/migration_commit.go` 的 ApproveMigration、ReceiveMigration、DetachMigration 固定签发截止和同一次签名结果。beforeMigrationSend、stopBeforeSend 阻止排空期间仍有冲突的申请发出。
- `internal/group/sync.go` 的 Accept、`internal/group/revoke.go` 的 AcceptRemoval、`internal/group/rejoin.go` 的 NoteConflict 处理迟到证据，保持已退组状态。`internal/api/migration.go` 的 watchMigration 在原通道接收邀请，确认时再次查询，申请端变化时尽力撤回。`internal/netx/migration.go` 的 OpenMigration 根据同一组时钟重新安排监听关闭。
- `cmd/migration.go`、`internal/apiclient/migration.go`、`internal/tui/migration.go`、`internal/i18n/i18n.go`、`internal/api/web/app.js` 分别显示核验截止与兑换截止。申请端收到批准仍须自己确认。修复网页连续 Escape 关闭整个面板。
- 新增 `internal/group/remote_migration_test.go`、`internal/netx/remote_migration_test.go` 和 `cmd/s15_test.go`。从 `cmd/s30_test.go` 抽出 `cmd/test_peer_test.go` 共用测试进程、控制管道、摘要、监听就绪检查。更新 `internal/netx/tailcat_test.go`、`internal/netx/nearby_test.go`、`internal/netx/migration_test.go` 的时钟、服务与合成签名夹具，补充 `cmd/migration_test.go`、`internal/tui/migration_test.go` 的双语期限与权限断言。
- 更新 `CHANGELOG.md`、`README.md`、`docs/README.zh-CN.md`、`docs/architecture.md`、`docs/protocol.md`、`docs/tailcat.md`、`.scratch/tailcat/README.md`、`.scratch/tailcat/spec.md`、`.scratch/tailcat/acceptance.md`、`.scratch/tailcat/issues/19-remote-migration.md` 和本文件。

#### T17、T18 原有未提交改动

- T17 的 `internal/group/rebuild.go`、`internal/group/group.go`、`internal/group/record.go` 保存签名的直接前组证据并以格式 4 记录重建断点。`cmd/server.go` 在取得租约后调用 ResumeRebuild。`internal/netx/identity.go` 和 `internal/netx/tailcat.go` 负责离线更换三个服务身份并断开连接。
- T18 新增 `internal/group/migration.go` 和 `internal/group/migration_commit.go`。StartMigration、CheckMigration、ShowMigration 互验旧名单、交接、移除、原成员与副本持有证明。ApproveMigration、GrantMigration、DetachMigration、BindMigration、RedeemMigration 分别绑定审批、先断旧组、轮换地址和复核新登记。advancePrior 保存可信补充记录。已核实的移除不会因申请撤回而消失。
- `internal/group/record.go` 的 checkedAdmissions 复用名单结构核验。`internal/group/rebuild.go` 的 disconnectLocked 共用断开与排空。`internal/group/group.go` 增加迁移状态。`internal/group/join.go`、`internal/group/rejoin.go` 以已签名的退组记录作为断开后取消的回退状态，CommitJoin 按新组重签原暂停。`internal/group/nearby.go` 限制窗口互斥。
- 新增 `internal/netx/migration.go` 的独立私密核验监听和 `internal/api/migration.go` 的五条本机路由、临时核验与私有兑换。更新 `internal/api/api.go`、`internal/api/group.go`、`internal/api/delivery.go`。新组授权前不提供待办。
- 新增 `internal/apiclient/migration.go`、`cmd/migration.go`、`internal/tui/migration.go`。更新 `internal/apiclient/client.go`、`cmd/devices.go`、`internal/tui/app.go`、`internal/tui/devices.go`、`internal/i18n/i18n.go`、`internal/api/web/app.js`、`internal/api/web/index.html`。三端支持中英文警告、核对完整目标、批准、确认和取消。
- 新增 `cmd/rebuild_test.go`、`cmd/migration_test.go`、`internal/group/rebuild_test.go`、`internal/group/migration_test.go`、`internal/netx/rebuild_test.go`、`internal/netx/migration_test.go`、`internal/tui/rebuild_test.go`、`internal/tui/migration_test.go`。更新 `internal/netx/succession_test.go`、`internal/netx/tailcat_test.go`。
- 更新 `README.md`、`CHANGELOG.md`、`docs/README.zh-CN.md`、`docs/architecture.md`、`docs/protocol.md`、`docs/tailcat.md`、`.scratch/tailcat/README.md`、`.scratch/tailcat/spec.md`、`.scratch/tailcat/acceptance.md`、`.scratch/tailcat/issues/17-rebuild.md`、`.scratch/tailcat/issues/18-previous-group.md` 和本文件。

### 第二十五轮 Q329–Q346 · 用户回复“全部 yes”

按问题发出顺序、轮次和题号核对，不能只按当前行号推断。第二十四轮的答复只覆盖 Q311–Q328，本轮答复覆盖 Q329–Q346。以下 18 项均已确认。第 3 节区分实际代码、临时测试和顺序模型。

#### 提交提醒与历史

Q189、Q206 已确定结束覆盖原提交剩余步骤，由服务端实际受理顺序决定结果。Q295–Q297、Q311、Q316 约束本端持久记录与清理。本端没有证据证明其他浏览器或存储中不存在操作。

| 题号 | 需要决定的问题 | 建议答 yes 时采用的处理 |
|---|---|---|
| Q329 | 同一存储里的结束请求尚无回执，另一窗口又确认重试，是否优先保留结束提醒？ | 保留尚未核实的结束动作，另记已经发出的执行尝试。阻止该存储再发新的重试或续办，允许查证和明确再次请求结束。更高版本的“明确未执行”也不能清掉未决的结束提醒。查到可信整笔成功、已结束或永久拒绝后清理。旧代次只读。其他存储已发出的请求仍按 Q206 处理。 |
| Q330 | 离线清理与发送交错时，是否让用户看见请求可能发出的分界？ | 新建记录先标记为准备发送。实际发出前在同一存储事务内复核本次记录和动作，持久标记“可能已发出”。清理先完成则原发送者停下。标记先完成则清理须按新状态确认，明确即使清理后请求也可能送达。中断后仅查证，不自动补发。只约束本端，清理不能取消业务。 |
| Q331 | 系统回拨时，新的进度是否允许在历史页排得更靠后？ | 先按可信提交状态版本确定当前结果，再用该结果的原记录时间排序。即使较早步骤的墙钟更大也不用它替代。当前结果时间不可信时归入时间未知区，保留可核验进度。适用 Q315 的稳定排序与游标失效规则。 |

#### 跨端续办与卸载

Q131、Q264、Q312–Q314 已要求输入语义一致、保留备注原文和原目标。以下只涉及新增本机写入和明确续办，不重写旧历史。Q22、Q69、Q183、Q317–Q318 以及 [T22](.scratch/tailcat/issues/22-safe-uninstall.md) 的禁止删除条件优先。

| 题号 | 需要决定的问题 | 建议答 yes 时采用的处理 |
|---|---|---|
| Q332 | 普通输入框或命令行无法逐字还原内容时，是否提供按字段读取原文的入口？ | 三端均允许用户显式选择本地 UTF-8 文本补入指定字段。严格解码，保留 CR、LF、末尾换行和开头的 U+FEFF。预览时标示不可见字符和规范化差异，标题、清单名仍按 Q313 处理。只在内存使用，不记录原文件路径或另存正文，摘要不符禁止续办。 |
| Q333 | 同一内容是否统一按规范编码计量，给提交控制信息另留空间？ | 新版三端对同一规范化业务请求采用紧凑 UTF-8 JSON，只做必要转义，保留字段是否提供的区别。业务部分上限 1 MiB。含提交绑定、版本等的完整本机请求上限建议为 2 MiB，首次发送前保证重试和续办所需数据也能装下。超限在建清单、正式受理前明确拒绝。旧操作仍可查阅。代价是完整请求的读取上限提高。 |
| Q334 | 卸载时哪些事项需要 Q317 的单独损失确认？ | 包含正在处理、未结束的部分完成、无法判断结果、仅本端有线索和尚未核实的重试或结束，包括已静音的记录与旧代次仍未知的结果。整笔已有可信终局且无新待核对动作时不重复确认。整笔明确未执行且没有新尝试时只提示会失去原提交重试入口。对比原副本、代次、完整 ID、版本、进度、本端动作与记录标识等实质内容，只有提醒开关变化不重新确认。无法确定本端范围仍须单独提示确认。 |
| Q335 | 选定目录内还包含其他副本或安装材料时，是否拒绝递归卸载？ | 有另一副本、程序或安装协调材料、待核对存储，或无法判断可疑子目录归属时拒绝。检查确认前后及停服独占阶段，识别实际目录和别名，不跟随链接删除外部目标，不读取旧登录材料。不能凭父目录租约、普通确认或放弃核验机会放行。仍允许核实后只停选定服务。正常并列目录互不影响。 |

#### 业务时钟与同步

继续使用现有消息和[逐字段合并规则](docs/protocol.md#merge-rule)。Q319–Q323 已确认计数边界、超过五分钟暂缓本机业务写入、冲突优先和分来源补齐。不得为补齐而虚报向量或改变组授权。

| 题号 | 需要决定的问题 | 建议答 yes 时采用的处理 |
|---|---|---|
| Q336 | 回拨超过五分钟时，符合受理条件的请求是否也留下明确未执行的结果？ | 沿用 Q321。可受理且控制材料可写时，持久记录本步因回拨未执行，消耗提交版本，保留前步，不占业务序号。时间恢复不会让迟到副本执行。须明确重试或续办。未取得资格或持久化结果不明时不承诺未执行。 |
| Q337 | 缺口缓存中的操作到达落盘位置时，是否再检查一次五分钟上限？ | 逐条复核，恰好五分钟可接收，超过则暂缓该项及同来源后续项。已核验的前段照常保留，不推进受阻位置的向量或时钟。后续授权同步重新检查，不因单纯回拨隔离对端。 |
| Q338 | 先前单独跳过的超前项，是否保留有限证据用于跨批次冲突核对？ | 在内存中有界保留每个受阻来源最靠前位置的规范化业务摘要，设总量上限。若同一位置再现，先核冲突。证据仍在且内容不同按 Q322 处理，相同则按时间重新判断。不保存额外正文，不推进向量，不新增永久日志。明确已淘汰或重启后不能保证识别此前仅跳过的矛盾。 |
| Q339 | 普通拉取被一个来源堵住时，是否允许单独补其他来源并继续反向推送？ | 用正常拉取取得的真实向量和前缀做基准，对可推进来源轮流使用现有范围接口。核验直接对端、来源、连续范围、可比前缀及当前授权，范围应答不能单独证明前缀一致，须保留常规前缀复核。反向可独立推进。只限已核实的局部积压，权限变化、冲突或无法核实对端时停止。范围读取计入现有轮数限制，不增加并发。 |
| Q340 | 同步批次是否同时限制操作数和实际编码字节数？ | 沿用至多 500 条，并将新版发送的推送请求、拉取与范围响应分别限制在完整 JSON 8 MiB 内，计入向量、前缀和包装。按完整操作分批。单条旧操作或必要元数据已超限则说明具体阻塞范围，不截断、不改写、不假报完成。只在其余来源仍可安全核验时继续。兼容旧对端的接收行为另行验证。 |

#### 受管理安装与候选发布

Q9、Q31、Q34、Q37、Q45、Q46、Q62、Q63、Q83、Q95–Q99、Q121–Q122、Q152、Q305–Q309、Q324–Q327 继续有效。新版可控入口须遵守校验和停服规则。旧版只用于兼容性验收。

| 题号 | 需要决定的问题 | 建议答 yes 时采用的处理 |
|---|---|---|
| Q341 | `update --check` 是否只查发布信息和本机条件，明确提示尚未验包？ | 检查标签、草稿与预发布状态、四个附件名及唯一性、本机安装状态和版本方向。只查询时不下载程序，不创建锁或改记录。安装时重新核对发布信息、清单中三个唯一平台条目、本平台程序字节及离线能力，停服前完成。三平台实际字节由候选验收逐一核对。 |
| Q342 | 已确认来源与环境、程序内置值不同时，以哪个为准？ | 受管理安装默认使用记录中的仓库，环境未设置时不切回内置值。显式改源先展示原仓库和新仓库，在访问新来源前确认。只检查时授权仅限本次查询。正式变更在程序和安装记录均已核验时生效，中断可辨原、新状态，禁止混用两个来源的材料。 |
| Q343 | 共用程序的其他副本已停机、无法逐一检查时，是否限制自动替换造成的能力缩减？ | 除复核指定副本外，受管理程序自动替换须保留当前程序声明支持的身份、提交控制、历史及未完转换的兼容能力。能力缩减或不可比较时拒绝原地自动替换，即使指定副本可用。可另装到独立位置并逐副本核验。代价是部分同代回退也需另装。不增加全局副本登记或扫描。 |
| Q344 | 原转换已保存候选原件，续办时是否优先离线复核？ | 明确续办后先核验本次专用副本及原转换记录，不默认联网。专用副本单独缺失或损坏时，保留异常材料，只有其他独立依据仍完整可信，才可明确指定 Q121 的匹配原件或从原来源重新取得完全一致的材料。已知校验依据冲突或归属不明时停止。已完成但清理失败只报残留，禁止重装或删除用户原件。 |
| Q345 | 候选验收和创建草稿分开时，是否将验收记录与具体源码提交及四个文件逐一绑定？ | 在四个附件之外保存可复核记录，列明完整源码提交、标签、构建参数、脚本与四个文件的长度、摘要及各项验收范围。草稿阶段只核验并取用这批文件，脚本入口固定到对应源码提交。提交、脚本、产物或验收依据缺失或不符时停止，变更后按 Q327 补验。不自行创建草稿或发布。 |
| Q346 | 本轮选定的各项正反例是否全部纳入 S50 强制验收？ | 纳入并逐项注明适用范围。覆盖共享存储与独立存储、清理和发送交错、跨端逐字输入与大小边界、嵌套目录和损失确认、时钟回拨和缓存补齐、双向进度与字节上限、换源和能力变化、离线续办和候选交付。沿用 Q9、Q46、Q61–Q62、Q310 的实机、双语和副作用要求。 |

</details>

<a id="t23-local-checks"></a>
<details>
<summary>第 3 节附录 · 本次本机验证详情</summary>

### 本轮 T7 本机证据与文档复核（2027-01-02）

macOS arm64、Go 1.27.5，`GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local GOWORK=off`。单会话串行，使用隔离临时目录和合成数据。下方[上轮实际运行](#t23-managed-run)的四套全仓、扩展组和两套完整脚本本轮未重跑。

- 两组指定离线检查先后执行 `go vet -tags 's50 s15 s30 s39 s49 s39switch' ./...`、`go vet -tags 'lite s50 s15 s30 s39 s49 s39switch' ./...`，均退出 0。普通与 lite 的 vet、`go mod verify`、`go mod tidy -diff`、`make -s fmt-check`、JS 与 Python 语法、四个脚本的 `sh -n` 和 ShellCheck 0.12.0、两份工作流的 actionlint 1.7.12 均通过。
- 原 `docs/tailcat.md` 的中文指南链接 `#已发布的-v014` 失效，在历史标题加兼容锚点。`git diff --no-index --check` 报 `internal/api/web/submission.js:156: new blank line at EOF.`。修正前两版各重建一次并与上轮各 6 项绑定核对一致。修正后每版在两个新目录用 `make -s release-local verify-local` 和 `shasum -a 256 -c checksums.txt` 复核，四附件与外置记录同版逐字节一致，两个版本的程序均与修正前不同。
- [修正后命令、摘要和实际结果](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-managed-recheck)单列。新增实跑安装与候选 13 项、受管理安装 12 项（含两种语言各 5 个子测试）、更新器及能力与 CLI 53 项、旧标签双路径 1 项、API 135 项、涉及内嵌网页的五组 19 项，均无跳过。Node Web 18 项通过。未报告数据竞争。只有 macOS 实际运行，rc.2 为同源码夹具。
- `go list` 分别枚举默认、lite、扩展、扩展加 lite、s39switch 和 s50 的测试源文件。按实际包名和顶层函数核对[通过清单](#t23-passed-tests)，四套原 run、pass、skip 的 377、376、1 项摘要逐一相符。原扩展两套 15 项及单独切换 1 项与指定标签相符。两套脚本选中的 25 个 s50 顶层入口均能在对应包中定位。唯一在四套中跳过的 TestReleaseCandidate 仅按另设目录的结果计证。
- 对照场景原文、用户故事、验收表和接手时矩阵，53 条编号、标题、顺序及原状态一致。157 处关联链接对应 133 个不同测试，均核对包、标签、声明行和记录来源，另列 8 个扩展辅助检查。矩阵题号 Q1–346 连续。全仓 44 份 Markdown 的本地链接、锚点、源码行号范围与交接及 T23 文档中 18 段 shell 命令语法通过。`git diff --check` 与 116 个未跟踪文件的空白检查通过。没有未处理的本机检查失败。

</details>

<a id="t23-managed-run"></a>
<details>
<summary>第 3 节附录 · 受管理安装原批次、四套全仓与扩展组实测</summary>

### 上轮 T7 受管理安装与场景复核（2027-01-02）

macOS arm64，Go 1.27.5，Node 26.15.0，本机 Playwright Core 1.66.1 与匹配 Chromium。已核对 v0.1.4 本地标签指向 `6cb6db9f6575f60bc426ed81ad1d11472bc357ec`。设置 `GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local GOWORK=off`，状态、提醒及构建目录均临时隔离。对 v0.2.0-rc.1 和同源码兼容夹具 v0.2.0-rc.2 各用两个新目录执行 `make -s release-local verify-local DIST=… VERSION=…`、`shasum -a 256 -c checksums.txt`。四次均通过，逐项 cmp 各自四附件及外置记录相同，另核对两份记录的提交、构建参数、安装脚本及文件长度与 SHA-256，Dirty 均为 true。尚未取得正式受验程序或审批。

全仓和扩展组运行在新增 s50 专项断言之前，不含 s50 标签。

- `default` 用时 208.8 秒，通过 19 个测试包、1,031 项测试及子测试。顶层运行 377 项，通过 376 项，跳过 1 项。
- `lite` 用时 212.2 秒，通过 19 个测试包、1,031 项测试及子测试。顶层运行 377 项，通过 376 项，跳过 1 项。
- `race` 用时 232.9 秒，通过 19 个测试包、1,031 项测试及子测试。顶层运行 377 项，通过 376 项，跳过 1 项。
- `race-lite` 用时 229.0 秒，通过 19 个测试包、1,031 项测试及子测试。顶层运行 377 项，通过 376 项，跳过 1 项。
- `extra-race` 用时 67.1 秒，通过 2 个测试包、35 项测试及子测试。顶层运行 15 项，通过 15 项，跳过 0 项。
- `extra-lite` 用时 55.6 秒，通过 2 个测试包、35 项测试及子测试。顶层运行 15 项，通过 15 项，跳过 0 项。
- `switch` 用时 45.5 秒，通过 1 个测试包、1 项测试及子测试。顶层运行 1 项，通过 1 项，跳过 0 项。

全仓按 [Task 7](.scratch/tailcat/issues/23-release-candidate-plan.md#task-7--t23-scenario-matrix-documentation-and-final-gates) 命令加 `-json` 串行执行。以包路径和顶层名称排序，逐行 cmp 四套 run、pass、skip，三组均相同且无重复。19 个有测试的包之外，各有 8 包无测试。仅跳过 tsdo/test 的 TestReleaseCandidate。指定本批 rc.1 后运行 `go test -json -race -count=1 -run '^Test(ReleaseCandidate|Installer)' ./test`，7.9 秒，13 项均通过。未报告数据竞争。

扩展组为 `go test -json -count=1 -race -timeout=600s -tags 's15 s30 s39 s49' -run '^Test(S15|S30|S39|S49)' ./cmd ./internal/netx` 和去掉 -race、标签增加 lite 的同一命令。两套 15 项顶层通过名单一致。另跑 `go test -json -count=1 -race -timeout=720s -tags s39switch -run '^TestS39Switch$' ./test`，受控回环中继在写入及收敛期间发出 24 个包。均为本机测试，无真机网络结论。

以[首次转换的本地驱动步骤](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-shutdown)编译 v0.1.4 驱动，在驱动同级放本批 successor。执行 `go test -json -race -tags s50 -count=1 -timeout=210s -run '^TestS50Managed' ./test`，10 项通过，19.6 秒。此轮为补核前基线。补核后同一命令 26.5 秒，12 项通过，无跳过。

新增断言后用同一 rc.1 设置 `TSDO_TEST_CANDIDATE`，两套脚本均退出 0。旧标签脚本 `sh test/testdata/s50.sh` 135.1 秒（旧同步 10.637 秒，候选 109.758 秒），脚本独立构建同源码 rc.2。再跑 `sh test/testdata/s50clients.sh` 102.0 秒（测试包 100.296 秒）。`gofmt -l test/s50_update_darwin_test.go` 无输出，`git diff --check` 通过。本轮无遗留测试失败。make check、四组 vet、Linux 和 Windows 交叉编译是上轮结果，本轮未重跑这三组。

**Q341–344 实测范围**　TestS50ManagedReplacement 用候选 CLI 验证中英文拒绝换源，即使 --force 也须单独确认。封闭响应下 update.Run 只检查时仅取元数据，安装重新确认，内嵌版本不符不停止 A。B 运行时不替换程序，A 已停而 B 可写。拒绝错副本续办。依次阻止程序替换、安装记录替换、清理文件移除、清理后的记录写回。相同字节的替换文件被保留。放回原件并移除后记录写入失败，重试仅清理、未重装。两副本重开保留原历史，每份副本各有替换前后共两笔本机提交。TestS50ManagedOriginal 中英文分别核对缺失、损坏、同字节异文件、显式重取四类情况。清单冲突在下载程序前停止，清单一致但程序不符时保留原记录和程序。显式重取使用原来源和标签，无视变更的环境选项。仅匹配原件完成更新。能力缩减拒绝见 TestCapabilityFloor 与 TestUpdateManaged/capability 的合成夹具。实际 rc.1 与 rc.2 能力相同。

<details>
<summary>本批受管理安装文件绑定</summary>

基线 `f1159d92a1a966e49c6cc3466f90d121c75aa6b3`，提交时间 `2026-12-31T14:34:12+08:00`。采用 [releasecmd](internal/releasecmd/main.go) 默认仓库及参数，三平台 CGO_ENABLED=0、GOAMD64=v1、GOARM64=v8.0、-trimpath、-buildvcs=false、-s -w。各版本四附件和外置记录均与上批 [s50-conversion](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-conversion) 不同。脚本相同。脚本和外置记录不在四附件内。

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

</details>

</details>

<a id="t23-passed-tests"></a>
<details>
<summary>本批实际通过的顶层用例，按包分组，供 53 条矩阵逐项取证</summary>

下表由 go test -json 的 pass 事件按包分组，剔除名称含 / 的子测试。还原清单时每个测试单独一行，包名、一个制表符、完整名称、LF，按 UTF-8 字节排序。独立计算三列的 SHA-256，包含末尾 LF。

| 四套相同的清单 | 项数 | SHA-256 |
| --- | ---: | --- |
| run | 377 | `08068cf40f9fc5c12d7a5c7fea3dc07cc47ef4b5c64e646d6715ef4aa25b451b` |
| pass | 376 | `d04820247f7e0b04a9218968e3d81845dd7f00ed650752c7ed394beff1c812e2` |
| skip | 1 | `d5cbaee0890c140b2ede14545ef30d87d266bc51ea9a09ab643cdb4d1f571d83` |

四套共同通过，19 包 376 项。另有唯一跳过的 `tsdo/test TestReleaseCandidate`，单独指定候选后已通过。

```text
tsdo/cmd TestAdminExitOfflineRoster TestCLIValidatesBeforeListCreation TestControlRestartAndIsolation TestCreateGroupOnce TestDevicesCLI TestDoctorDoesNotInitializeReplica TestEndGroup TestGroupPrivacy TestGroupRemoval TestHandoffCLI TestInputCLIFiles TestInputCLISelection TestInputCLIUnassigned TestLocalShutdown TestLocalShutdownLateAccept TestMaintenanceDamagedWitness TestMaintenanceDoctor TestMaintenanceExclusiveExit TestMaintenanceGuard TestMaintenanceLifecycle TestMaintenancePending TestMaintenancePortConflict TestMaintenanceSelection TestMigrationCLI TestMigrationHandoffCLI TestOfflineProtection TestOfflineProtectionRuntime TestOfflineStartup TestOrdinaryInvitation TestOrdinaryJoinHistoryBoundary TestOriginsCLIShowsPerOperationSource TestPauseCLI TestProtectedReplicaRefusesWritableStartupAndRemoval TestRebuildCLI TestRecoveryCLI TestRejoinAfterDetectedConflict TestRemoveOnlyCurrentMember TestReplicaPortReuse TestResetSubmissionsCommand TestStopRequiresConfirmedExit TestSubmissionCLI TestSuccessionDeviceOutput TestTailcatDuplicateOrigin TestTailcatHandoff TestTailcatHandoffNearby TestTailcatLeaveLocally TestTailcatLostRelayOnRestart TestTailcatNearby TestTailcatNearbyDuplicateSource TestTailcatNearbyOriginRefresh TestTailcatNearbyRejection TestTailcatNearbyRejoin TestTailcatOfflineAdmin TestTailcatPause TestTailcatRejoin TestTailcatRejoinBoundaries TestTailcatRemoveKeepsRelayedHistory TestTailcatReplacement TestTailcatReplacementPause TestTailcatRestoreRelay TestTailcatRosterAckRestart TestTailcatSyncAndRestart TestTailcatUnavailableLocalEditing TestTailcatUpgradeAndRelay TestUninstallAdmin TestUninstallClientLoss TestUninstallDirectoryChecks TestUninstallDuringShutdown TestUninstallKeepData TestUninstallKeepTransfer TestUninstallLossRecheck TestUninstallMember TestUninstallReplacedDirectory TestUninstallReplacedService TestUninstallRoleChanged TestUninstallSafety TestUninstallServerLoss TestUnverifiedPort TestUpdateCommand TestUpgradeFormatCommand TestUpgradeFormatDoctor
tsdo/internal/api TestClockAdmissionBeforeListCreation TestConcurrentMutationHasOneWinner TestConditionalHeaders TestDeletedDetailIsInstanceBound TestEntityVersionGuardsExistingTodoMutation TestExistingWritesRequireVersionAndRestoreChecksTombstone TestIncompleteRestoreAndInvalidAssignment TestInputBoundUndo TestInputSnapshotAndContext TestIssuerRestartBeforeRedemption TestListConditionsAndNoOp TestLocalJSONBusinessAndCompleteLimits TestLocalJSONRejectsInvalidUTF8AndTwoMiBPayloads TestLocalJSONWhitespaceAndUnicode TestMutationResponseUsesCommittedSnapshot TestNoOpPatchDoesNotAppend TestNormalizeDueRejectsNonZeroFraction TestNormalizeDueUTC TestNormalizedBusinessBytes TestOldUndoCannotRestoreNewDeletion TestOriginHistoryLocalOnly TestRecoveryAfterLocalStorageFault TestRecoveryAfterLostAck TestRecoveryAfterLostResponse TestRecoveryAtDeadline TestRejoinReceiptAfterRestart TestRemovedRecoveryAfterRestart TestReplacementRecovery TestStrictBodyBeforeInbox TestSubmissionCrossClientResume TestSubmissionHistoryProjection TestSubmissionInterruption TestSubmissionLostResponseAndConflict TestSubmissionNoAnonymousWrites TestSubmissionOversizeBeforeAcceptance TestSubmissionPagingAndEnvelope TestSubmissionPermanentRefusal TestSubmissionProofs TestSubmissionRefusalWithoutBusinessRows TestSubmissionTwoWindows TestTargetChangedPrecedesMutation
tsdo/internal/apiclient TestLocalBusinessEncodingAndBindings TestProgressDelayLabels TestReadUTF8FilePreservesBytesAndRejectsInvalidUTF8
tsdo/internal/candidate TestCapabilityFloor TestManifest
tsdo/internal/clock TestBusinessReadyObservationAndRollback TestNowConcurrentUnique TestNowMonotonic TestObserveAdvancesPastRemote TestObserveLeavesFinalCounterAvailable TestObserveNeverGoesBackwards TestObserveSaturatesCounterWithoutWrap
tsdo/internal/control TestBeginIsIdempotentButDigestConflictIsRejected TestCorruptControlRecordRefusesToOpen TestExclusiveWriterAndDirectoryBinding TestIllegalTransitionWithMatchingCheckpoint TestMissingAndInvalidTransitionsDoNotCreateRecords TestPlanAndTerminalGuards TestRecoveryControl TestRefusalAndPendingProtection TestReopenProtectsIncompleteOrEditedHistory TestReplayPolicyAndReceiptBinding TestRetryEndAndLostResponses TestStorePersistsEveryTransitionAndReplaysLatest TestSubmissionPriorHeadReadOnly TestVersionJSONIsCanonicalDecimalString TestVersionRangeAndEscapes
tsdo/internal/core TestClockGuardBoundedEvidence TestClockGuardConflictFirst TestClockGuardDurableRefusal TestClockGuardGapRecheck TestClockGuardSkipped TestConflictConverges TestConflictRejectsWholeBatch TestControlFaultBlocksBothWriters TestConversionHistory TestConversionLoss TestConversionMatrix TestConversionSealed TestGuardPreflightAndClockObservation TestHistoryProtectionAndLegacyClockReplay TestLegacyStateRequiresExplicitUpgrade TestLocalMutateAndReplay TestMaintenanceBusinessRecovery TestMissingIdentityWithHistoryAndSymlinks TestMutateIfVersionRejectsStaleTargetWithoutAppending TestMutateRefusesObservedClockTooFarAhead TestOriginMetadataKeepsLegacyFieldsAndSeparatesTunnelAddresses TestOriginsPreservePerOperationSnapshotsAndCursor TestReceiveOpsWithGap TestRejectBadNodeAndSkew TestReplayedClockAndLastCounterRestore TestResetChain TestResetChainCorruption TestResetInterruptions TestResetRejects TestRollbackAdmissionUsesDurableHistory TestStateFormatTwoRejectsUnstructuredNodeID TestStateStrictReadAndOpen
tsdo/internal/discovery TestDiscoveryLoopback TestDiscoveryWire
tsdo/internal/group TestHandoffAbandonedRegistration TestHandoffCancel TestHandoffCancelRacesConsent TestHandoffDelayedPresentations TestHandoffLastReceiptLost TestHandoffRemovalHistory TestHandoffResult TestHandoffResume TestHandoffSupersededTarget TestInvitationExpiryAndIssuerValidation TestIssuerRejectsDuplicateSource TestJoinRequestRejectsAmbiguousJSON TestMigrationCutover TestMigrationDeadlineAtRedemption TestMigrationDifferentSignedRosters TestMigrationEvidence TestMigrationExpires TestMigrationHandoffProof TestMigrationHandoffRemoval TestMigrationLateProofDuringDrain TestMigrationRecoveryChangedTarget TestMigrationRecoveryRetention TestMigrationRecoveryUnsentExpiry TestMigrationRememberKnownRemoval TestMigrationSignedDeadline TestNearbyBindingAndDeadline TestPauseDuringReceipt TestRebuildCrashRecovery TestRebuildDrainAndRestart TestRebuildOneGeneration TestRebuildSelection TestRedemptionWriteFault TestRejoinIssuerConflict TestRejoinProof TestRejoinRejectAmbiguousProof TestRemovalHistoryAndProof TestReplacementAdmission TestReplacementCompetingApplications TestReplacementHistory TestResultBoundToReplicaAndApplication TestResultsSurviveLaterRosterAndConcurrentReads TestRosterAckEvidence TestScheduledResultExpiry TestSuccessionConflictPersistsAndBlocksSync TestSuccessionGapOnlyHoldsSender TestSuccessionGapRevealsFork TestSuccessionRejectsFormerAdministrator TestSuccessionThirdPartyRelay TestSuccessionWrongGroupDoesNotBlock TestUnusedInvitationDiesWithIssuer
tsdo/internal/i18n TestDisplayListName TestDisplayTime TestInitLangAndT TestResolveLangPrecedence
tsdo/internal/netx TestNodeInfoCandidatesNormalizeCachedValues TestNodeInfoWithAddressesKeepsFourAvailabilityStates TestOriginInfoRefreshesAfterPersistentTailcatStarts TestPairAfterRelayMapPortReuse TestParseAddressDropsPortZoneAndCIDR TestPublicCandidatesIgnoreSharedAndMappedDuplicates TestPublicCandidatesOnlyUseLocalGlobalIPs TestTailcatContactIsNotConfirmation TestTailcatDivergentPrefix TestTailcatEntranceIsolation TestTailcatFirstContact TestTailcatHandoffGap TestTailcatHandoffRecovery TestTailcatImmediateGapRepair TestTailcatMigrationCancel TestTailcatMigrationCancelDuringRecovery TestTailcatMigrationDeadlines TestTailcatMigrationEvidence TestTailcatMigrationHandoff TestTailcatMigrationHandoffDelivery TestTailcatMigrationHistory TestTailcatMigrationInterrupted TestTailcatMigrationOneGeneration TestTailcatMigrationRecheck TestTailcatMigrationRecovery TestTailcatMigrationRemoval TestTailcatMigrationResumeBeforeSend TestTailcatMigrationReviewEnds TestTailcatMigrationSlowRelay TestTailcatNearbyCanceledOpen TestTailcatNearbyIsolationAndRecovery TestTailcatPauseExistingConnection TestTailcatPauseInFlight TestTailcatPauseInterruptedPush TestTailcatPauseRosterOnly TestTailcatPeriodicPull TestTailcatProgressWhileClockBlocked TestTailcatRebuildInterrupted TestTailcatRebuildLateTransfer TestTailcatRebuildLostAdmin TestTailcatRebuildOffline TestTailcatRebuildReleased TestTailcatReconnectOneWay TestTailcatRecoveryRequiresCurrentRoster TestTailcatRelayMultiPage TestTailcatRemoveDuringPull TestTailcatRemoveIdleAndRedial TestTailcatRemoveInFlight TestTailcatRemoveInterruptedPush TestTailcatRemovedReceipt TestTailcatRosterAckRelay TestTailcatSuccessionFork TestTailcatSuccessionRelay TestTailcatUninstallHandoff
tsdo/internal/opstore TestAppendContinuityAndImmutableHistory TestInspectClassifiesStablePendingInvalidAndUnknownFiles TestInspectedFileIdentityAndContent TestPrefixesAcrossRestart TestReadOnlyEvidencePreservesOtherOrigins TestValidatedPrefixAndReplayAgree
tsdo/internal/proc TestSpawnRechecksProgramAfterLogOpen TestUninstallScope TestUninstallScopeChanges TestUninstallSibling
tsdo/internal/reminder TestCleanBeforeMarkAndIsolation TestSubmissionEndRequiresDisplayedReminder TestSubmissionMutedEndIgnoresOlderObservation TestSubmissionRemovalBarrier TestTwoWindows
tsdo/internal/store TestAssignmentSnapshotIsSeparateFromTodoVersion TestConvergence TestEntityVersionIsStableAcrossReplayAndTracksFullState TestFieldLevelLWW TestIdempotentApply TestListsDeterministicOrder TestTodoOrderOnEqualTimestamps TestVersionFollowsOnlyWinningFieldsAndFullIdentity
tsdo/internal/sync TestProgressBytes TestProgressCompleteBody TestProgressDuplex TestProgressEmptyPullBudget TestProgressExactEncoding TestProgressLegacyLargePull TestProgressMetadataNoContact TestProgressPushLimits TestProgressRangeBudgetAndFairness TestProgressRangeGuards TestProgressReverseBlocked TestProgressSingleOversize
tsdo/internal/tui TestAdministratorExitPanel TestDevicePanel TestDeviceRecoveryPanel TestHandoffPanel TestInputStreamDiscardsLargeSnapshot TestInputTUICorrectLocalSize TestInputTUIDraft TestInputTUIEmptyFirstAdd TestInputTUIFileAndFailure TestInputTUIIdentity TestInputTUIInboxChanges TestInputTUILateFetch TestInputTUIMoveAndVisibility TestListSwitchKeys TestMigrationPanel TestMigrationRecoveryPanel TestMutationUsesDisplayedVersions TestNearbyPanel TestOfflineDevicesAndPendingConfirmation TestOfflineHistoryAndOpenDraft TestOfflineProtectionPanel TestOrdinaryInvitationWarnings TestOriginsPanelFitsTerminal TestPausePanel TestRTTLabel TestRebuildPanel TestRejoinPanel TestReplacementPanel TestRosterAckPanel TestSameNameDevicePanel TestSubmissionLossShowsBothActions TestSubmissionPanel TestSubmissionPanelNavigation TestSubmissionPanelRetired TestSubmissionTUIResume TestSuccessionPanel TestViewFitsTerminal
tsdo/internal/update TestAssetName TestCompare TestUpdateLargeVersions TestUpdateManaged TestUpdateManagedProgramIdentity TestUpdateManagedSavedOwnership TestUpdateMetadata
tsdo/test TestBoundedFanout TestInstallerHelpIsSingleRelease TestInstallerRejectsLegacyLite TestInstallerRejectsSelections TestOfflineBackoff TestSyncBidirectional
```

扩展两套共同通过 15 项。单独启用 s39switch 通过 1 项。

```text
tsdo/cmd TestS15 TestS15WorkerLifecycle TestS30 TestS30UnseenRefusal TestS30WorkerLifecycle TestS39 TestS39Configuration TestS39OutageContact TestS39TransportOverrides TestS39WatchPath TestS39WorkerLifecycle TestS49
tsdo/internal/netx TestS39ControlPathExcluded TestS39PathEvidence TestS49RetryTraffic
tsdo/test TestS39Switch
```

</details>

<a id="t23-previous-gates"></a>
<details>
<summary>第 3 节附录 · 修复前反例、此前各轮验证结果与复现记录</summary>

### 上轮 T7 证据复核（2027-01-02）

macOS arm64、Go 1.27.5。已核对本地 v0.1.4 标签解引用提交。新临时 DIST 执行 `make -s release-local verify-local` 和 `shasum -a 256 -c checksums.txt` 通过。逐一复算四附件、安装器与外置记录长度和 SHA-256，与上轮最终 rc.1 全部一致。带未提交标志，不能发布。指定本次 TSDO_TEST_CANDIDATE 后 `go test -json -race -count=1 -run '^Test(ReleaseCandidate|Installer)' ./test` 13 项通过。

四组 vet、模块、tidy -diff、格式、脚本语法、ShellCheck、actionlint 与差异检查通过。Linux 和 Windows amd64 各七包测试交叉编译通过。第二份 rc.1 的四附件与外置记录逐字节一致，同源码 rc.2 夹具的六项长度与摘要也全部吻合。对照验收表，矩阵 53 条编号、标题和原状态一致，首轮 11 份文档 678 个本地链接与锚点通过。以上均对应本次继续开发前的程序。

修复前 `go test -race -count=1 -run '^TestUpdateManagedSavedOwnership$' -v ./internal/update` 在 pending、during-stop、cleanup、changed-program 报 `removed saved file after ownership changed`。另两项正常清理和已删除后的收尾通过。

初版实现先改变内存 SavedID 再比较旧记录，正常更新在 stage 失败。已改为与原安装记录比较，`go test -race -count=1 -run '^TestUpdateManaged' ./internal/update` 通过。后续改为直接用写入句柄获取身份，须按最终程序重建。

改为用写入句柄后更新包竞态两轮 104 项通过，重建同源码 rc.1、rc.2。TestS50ManagedReplacement 中英文首轮 7.01 秒通过。追加清理文案断言后两种语言均报 `cleanup reported a new installation`，TestS50ManagedOriginal 中英文三种情况共六例通过。已分开清理完成和成功安装提示。

清理提示修复后 `go test -json -race -count=1 -timeout=240s -run '^Test(Update|Capability|Installer|Descriptor|Manifest|LocalShutdown|UpgradeFormat|MaintenanceDoctor|ControlRestart|OfflineProtection)' ./internal/update ./internal/candidate ./cmd ./test` 85 项通过。空目录重建并校验两版本。按上轮方式准备旧驱动，把兼容夹具置于其同级 successor。最终候选 `go test -json -tags s50 -race -count=2 -timeout=210s -run '^TestS50Managed' ./test` 20 项通过（35.6 秒）。同批安装与候选 13 项通过。

最新本机候选 `sh test/testdata/s50.sh` 133 秒通过（旧同步驱动 9.916 秒，候选联测 108.381 秒），`sh test/testdata/s50clients.sh` 104 秒通过（测试包 101.742 秒）。Playwright Core 1.66.1，本机匹配的 Chromium。仅限本轮合成数据与回环。

本轮全仓按 Task 7 四套命令加 -json，未设候选目录。候选测试已单独运行。
- make check 224.1 秒通过，退出码 0。Go 19 个测试包，Web 18 项通过。
- default 215.4 秒通过，退出码 0。19 个有测试包，1031 项测试及子测试通过，另 8 包无测试。跳过 TestReleaseCandidate。
- lite 212.5 秒通过，退出码 0。19 个有测试包，1031 项测试及子测试通过，另 8 包无测试。跳过 TestReleaseCandidate。
- race 239.7 秒通过，退出码 0。19 个有测试包，1031 项测试及子测试通过，另 8 包无测试。跳过 TestReleaseCandidate。
- race-lite 241.5 秒通过，退出码 0。19 个有测试包，1031 项测试及子测试通过，另 8 包无测试。跳过 TestReleaseCandidate。

四套顶层通过用例按包、名称比对完全一致（各 376 项）。最终四组 vet、模块、格式与脚本、ShellCheck、actionlint 和 git diff --check 通过。Linux 和 Windows amd64 各七包交叉编译通过。两个版本各独立重建一次，各自四附件和外置记录均与本轮对应第一份逐字节一致。原场景文件与 `docs/tailcat.md` 保持不变。
- extra-race 111.0 秒通过，退出码 0。2 个有测试包，35 项测试及子测试通过，另 0 包无测试。
- extra-lite 83.2 秒通过，退出码 0。2 个有测试包，35 项测试及子测试通过，另 0 包无测试。
- switch 57.1 秒通过，退出码 0。1 个有测试包，1 项测试及子测试通过，另 0 包无测试。

### 上轮 T7 首次转换复验（2027-01-02）

按第 4 节在 macOS arm64 和 Go 1.27.5 上运行 `make release-local verify-local` 及三平台 `shasum -a 256 -c checksums.txt`，全部通过。候选四文件、安装脚本、外置记录的长度和摘要均匹配[上轮文件绑定](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-shutdown)。本地 v0.1.4 提交已核对，旧驱动编译成功。`go test -race -count=1 -tags s50 -timeout=120s -run '^TestS50LegacyConversion$' -v ./test` 中英文首轮通过。已测目录发布失败、六处进程中断或操作失败（含替换身份前 SIGKILL）、普通启动只读、显式续办、首次提交与完成后重复续办。另跑 `go test -race -count=1 -tags s50 -timeout=180s -run '^TestS50Legacy(Conversion(Adjustment|Sealed)|SharedProgram)$' ./test` 首轮通过，耗时 11.371 秒。三次接纳分别保持 3、3 和调整至 4。sealed 仍为旧身份时六种变化均被拒绝。另跑 `go test -race -count=1 -tags s50 -timeout=180s -run '^TestS50LegacyConversion(Switched|Loss)$' ./test`，14.037 秒通过。三种身份已替换但未启用的组合均拒绝完全重复的追加。八种异常保留后放回移出的确切原件才能沿用原任务。未测真实断电。

诊断修复前，`go test -race -count=1 -run '^TestUpgradeFormatDoctor$' ./cmd` 中英文均报 `unexpected first-upgrade advice`。TestS50LegacyConversion 对修复前程序在 prepared 报 `doctor offered fresh upgrade during conversion`。修复后 `go test -race -count=1 -timeout=180s -run '^Test(Conversion|UpgradeFormat|MaintenanceDoctor|OfflineProtection)' ./internal/core ./cmd` 通过。在另一个空目录重建新候选并验证后，`go test -race -count=1 -tags s50 -timeout=240s -run '^TestS50LegacyConversion' ./test` 27.761 秒通过。

扩展后复跑首次转换组 32.302 秒通过。修复后同批候选 `sh test/testdata/s50.sh` 约 63.0 秒，`sh test/testdata/s50clients.sh` 约 98.3 秒，均通过。安装及候选 13 项通过，六包定向竞态筛选 189 项通过（其中 proc 和 opstore 未匹配），随后这两个完整包竞态 62 项通过。已单独核对异副本授权及九类原件异常。

按 Task 7 的命令加 -json 串行汇总。make check 约 211.8 秒通过，Web 18 项通过。默认、lite、默认竞态、lite 竞态分别约 206.9、208.6、242.4、236.4 秒。每套 19 个测试包的 1,024 项测试及子测试通过，8 包无测试。每套仅跳过要求显式指定候选的 TestReleaseCandidate，已单独通过。没有数据竞争报告。

静态检查与附加标签、Linux 和 Windows amd64 各七包测试交叉编译通过。独立空目录重建后四附件与外置记录逐字节一致。仅在本机运行。

附加检查 TestS50LegacyConversionContradictions 首轮中英文 20 个子测试全部通过。随后附加 info 断言，前一候选中英文在 prepared 均报 `info gave wrong conversion advice`，须以最新工作树重建复验。

info 修复后 `go test -race -count=1 -timeout=180s -run '^Test(UpgradeFormat|MaintenanceDoctor|DoctorDoesNot)' ./cmd` 通过。在两个新目录分别构建并校验最新 rc.1 和兼容夹具 rc.2。显式设置旧驱动目录后 `go test -race -tags s50 -run '^TestS50Legacy(Conversion|CompatibleResume)$' -count=1 -timeout=120s ./test` 10 项通过。

最终批次 `sh test/testdata/s50.sh` 约 84.8 秒通过，候选与安装 13 项、四包定向 190 项、opstore 和 proc 完整包 62 项通过。最后 `sh test/testdata/s50clients.sh` 约 92.7 秒通过。同批文件与命令见[本轮最终验证](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-conversion)。

最终工作树 make check 206.0 秒通过，Web 18 项通过。默认、lite、默认竞态、lite 竞态各 19 个有测试的包、1,024 项测试及子测试通过，另有 8 包无测试。用时分别 208.2、212.3、244.1、239.2 秒。未报告数据竞争。四套均不含 s50 标签，唯一跳过的 TestReleaseCandidate 已在指定目录单独通过。

### 上轮 T7 停服和程序锁（2027-01-02）

macOS arm64，Go 1.27.5、Node 26.15.0、Playwright Core 1.66.0。详细[命令、四文件绑定和结果](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-shutdown)。修复前旧候选的 macOS 摘要与上轮一致。TestS50LegacySync 12 轮第 1、8、10、11 轮失败，两端各两次，`exit=1 markers=["shutting down" "context deadline exceeded"]`。临时覆盖层 10 轮复现 3 次，均为首次启动后停服，超时时本机连接只剩一个 StateNew，同步、网络和过期任务早已结束。空连接与半截请求头在最小测试报 `shutdown: context deadline exceeded`。基线真实进程三种停服方式全失败。

修复后 `go test -race -count=100 -timeout=65s -run '^TestLocalShutdown' ./cmd` 通过。新候选 TestS50LocalShutdown 三条路径各 4 轮，TestS50LegacySync 连续两组各 12 轮，TestS50LegacySharedProgram 中英文各 3 轮全部通过。两套 S50 脚本、候选与安装 13 项、九包定向竞态 243 项、make check（含 Web 18 项）通过。按 Task 7 的四套全仓命令加 -json 串行汇总，各 19 个有测试的包，1,021 项测试及子测试通过，8 个无测试包，TestReleaseCandidate 指定产物后单独通过。未报告数据竞争。

附加标签 vet、模块、格式、脚本、ShellCheck、actionlint、差异检查通过。Linux 和 Windows amd64 各六包测试交叉编译通过。首次交叉编译后的额外 `make verify-local` 报 `make: *** [verify-local] Error 1`。已复现临时 sh 函数遗留 GOOS=windows、GOARCH=amd64，使 macOS 无法执行校验工具。交叉编译用子 shell 隔离后复跑十二项和原校验均通过。另一个空目录重建后四附件和外置记录逐字节一致。收尾执行第 4 节所列转换基线，core 和 cmd 均通过。没有未处理的本机测试失败，临时构建不作为正式原件。

### 本轮 T7 旧版处理器与候选回归（2027-01-01）

macOS arm64、Go 1.27.5、Node 26.15.0。接手四包竞态基线通过。先出现 `over-budget empty pull accepted` 和两种语言的 `launcher reached exec with replacement`，修复后通过。旧响应 9,001,651 字节，新推送分 8 条和 1 条。大操作超限时保留第 1 条，报告 2–3 受阻，另一来源 9 条及反向 1 条已到达。[命令、四文件及脚本和外置记录的长度与摘要、各阶段结果和未测范围](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-wire)。

两套 S50 脚本从头复跑通过，客户端脚本 11 组。指定同一候选目录的候选与安装检查 13 项、八包定向竞态 101 项通过。旧消息测试另跑两轮 6 项、四组候选联测另跑两轮 28 项通过。make check 含 18 项 Web 测试通过。按 Task 7 四套 go test 命令加 -json 串行汇总，默认、lite、默认竞态、lite 竞态分别约 219.7、207.8、239.0、222.6 秒，每套 19 个有测试包、1,015 项测试及子测试通过，另 8 包无测试。TestReleaseCandidate 在全仓时跳过，指定产物后已单测。未报告数据竞争。lite 及 s50 s15 s30 s39 s49 s39switch 两套附加标签 vet、模块校验、tidy -diff、脚本语法、ShellCheck、差异检查通过。Linux 和 Windows amd64 各交叉编译 cmd、proc、sync、update、netx、test，未运行。四套默认门禁不包含额外的 s50 标签。

**仍有失败。** 首次整套脚本在接收端报 `server did not exit cleanly`。单独 3 轮、脚本复跑及四组 2 轮均通过。随后单独 12 轮中 9 轮通过、3 轮失败，接收端两次、发送端一次，系统等待状态 256（退出码 1），未见 panic 或 Go 栈。最后增加固定类别诊断，单独再跑 8 轮，5 轮通过、3 轮失败。按失败顺序得到 `exit=1 markers=["shutting down" "context deadline exceeded"]`、`exit=1 markers=["shutting down" "context deadline exceeded"]`、`exit=1 markers=["shutting down" "context deadline exceeded"]`。已观察到超时，尚未证实哪个连接或处理步骤导致超时。最后一组仅扩展错误诊断，候选二进制未改。

### 本轮 T7 大小与发送门禁（2027-01-01）

macOS arm64，Go 1.27.5、Node 26.15.0，隔离临时目录、合成数据、本地回环。上轮首条六包定向竞态通过。原候选先报 `tty-limits: exact-preview`，模型测试三种草稿均报 `local validation locked draft`，API 三条路径报 `missing complete request limit`。修复后在另一个空目录重建候选。换代复验首次中文测试报 `ambiguous generation chosen`，修正 CLI 和网页的中文占位符断言后通过。

[命令、文件长度和摘要、逐项范围](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-boundaries)。`make release-local verify-local`、三平台校验、`sh test/testdata/s50clients.sh` 九组、`sh test/testdata/s50.sh`、单独指定候选的安装检查和七包定向竞态均通过。六组另以 `go test -race -count=2 -tags s50 -timeout=480s -run '^TestS50(Send|Progress|RequestLimits|Retired|Limits|Interrupted)$' ./test` 指定同一候选复跑两轮通过。

`make check` 含 Web 18 项、lite 和附加标签两套 vet、模块校验、tidy -diff、ShellCheck、脚本语法、差异检查通过。全仓按 `go test -json -count=1 -timeout=480s ./...`、加 `-tags lite`、改用 600s 加 `-race`、600s 加 `-race -tags lite` 依次运行，每套 19 个测试包 1,013 项通过，另 8 包无测试，需指定程序的 TestReleaseCandidate 单独通过。未报告数据竞争。Linux、Windows amd64 各交叉编译 6 个测试程序。无本机遗留失败，不计为正式验收。

### 本轮 T7 客户端及中断验证（2027-01-01）

[完整复现命令、四附件和故障边界](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-clients)。上轮第 4 节首条命令成功，apiclient 未匹配测试，另跑整包及 LocalBusiness。最初 Go 测试驱动未使用 os/exec，后续真实驱动已接入。原候选中英文均复现 `stale end recreated a cleared reminder and reached the server`，网页 `stale-end-after-clear` 等待拦截超时。终端另见 `incomplete action summary` 和 `confirmed without complete action summary`，浏览器模拟迟到事务 `1 !== 0`。修复后重建空目录候选。最初日志沙箱导致 `fault affected startup`，已改为隔离文件就绪后临时只读。只观察到写入失败后的进程终止，未测硬件断电。

最终两套 S50 脚本通过。候选与安装 13 项、定向竞态 146 项、Web 18 项通过。`make check`、附加标签 vet、模块校验、tidy -diff、脚本语法、差异检查通过。沿用原四套全仓命令，默认、lite 各跑普通和竞态，每套 19 个有测试包、1,011 项通过、8 包无测试，候选需指定目录另跑。Linux 和 Windows amd64 各交叉编译五个测试程序。没有未解决的本机测试失败。

### 上轮 Task 7 本机演练与四套全仓（2027-01-01）

- 第 4 节上轮首条 `git ls-tree --name-only v0.1.4 -- Makefile go.mod go.sum cmd internal` 返回全部五项。标签解引用到 `6cb6db9f6575f60bc426ed81ad1d11472bc357ec`。离线依赖和三平台旧版六文件构建、校验通过，真实运行 macOS arm64。最初测试编译报 `"io" imported and not used`，已移除。用 [本轮命令与候选记录](.scratch/tailcat/issues/23-release-candidate-evidence.md#s50-local) 中的 `make release-local verify-local`、`sh test/testdata/s50.sh`、单独指定候选的安装测试均通过。两端停机重启后均见第 2 版名单、两来源各 6 条操作，两张清单、4 条可见待办和 2 条删除。控制回执各自 1 条。强制终止只在确认前及已写入后，不是物理断电。
- 首次 118×32 伪终端中英文都出现只读模式仍提示恢复。新回归先报 `protected history advertises pending or submission actions`、`protected details advertise restore`、`offline detail lost recovery guidance` 和 `protected draft advanced`。修改后 `go test -race -count=1 ./internal/tui ./internal/i18n` 通过。伪终端可写首屏曾报 `initial-en`，夹具没有显式选中两个非默认清单之一，改成按 Tab 后通过。重建之后，伪终端两种语言与 Chromium 1120×800 英文、390×800 中文均通过。受保护阶段网页没有写请求，转换后两条新增刷新可见。临时界面驱动未入仓，演练步骤已记入证据。
- Go 1.27.5、Node 26.15.0、GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local GOWORK=off，状态与提醒分离。拨号故障 `go test -race -count=10 -timeout=180s -run '^TestTailcatRemoveIdleAndRedial$' ./internal/netx` 10 次通过，未定位上轮原因。候选和安装 13 项、五包定向竞态 133 项、Web 16 项均通过。make check、四套常规与附加标签 vet、模块验证、tidy -diff、gofmt、sh -n、git diff --check 均通过。ShellCheck 默认 shim 初报 `No version is set for shim: shellcheck`，直接使用已安装 0.12.0 检查两个脚本通过。Linux/Windows amd64 各交叉编译 cmd、tui、netx、test 四包测试程序。最终 `go test -json -count=1 -timeout=480s ./...` 和 lite 普通、600s 的默认竞态和 lite 竞态分别约 207、206、241、233 秒。每次 19 个有测试的包、1,009 项通过，8 包无测试，独立的候选测试按指定目录另跑。没有当前未解决的本地测试失败。

### 本轮换代链验证（2027-01-01）

接手时第 4 节第一条六包竞态命令退出 0。core 55、control 21、proc 0、tui 1、update 18、cmd 35，共 130 项。仅为变更前基线。

- 新增 `internal/core/reset_test.go` 先报 `undefined: ReviewReset` 及缺少 LookupSubmission、ErrGeneration、Gaps。最初两例 `missing independent old receipt` 是首行仍有独立见证，改成首条拒绝与第二条成功。连续两次换代、损坏与四个中断点复验通过。旧提醒越过归属使 TUI 报 `followed foreign ID`，Web 两种语言断言失败，已恢复提醒入口限制。新增 `cmd/reset_test.go` 联测真实回环后台。11 包定向竞态 304 项、Node 16 项通过。未计为 S50 正式验收。
- 运行期异常测试先复现 `transport still active`、`runtime damage ignored`。调整 `internal/opstore/log.go` 的 CheckFiles、Core.Offline、cmd/server.go、internal/api 与 internal/sync，在已发现异常时取消在线上下文并排空 worker，保留本机读取。8 包定向竞态共 153 项通过。补控制恢复反例，先见 `controlled recovery`、`replaced intent inherited authorization`，复核已有原稳定头、原前缀和文件身份后，三包 82 项通过。程序实体复核、维护和更新三包定向竞态 73 项通过。

- 首次全仓普通套 18 个测试包通过，core 失败。单独复现 `TestClockGuardGapRecheck/false` 的 `fatal error: receive on synctest channel from outside bubble`，当时为 `internal/core/submission.go:80`。已将观测离网状态和订阅停止信号分开，保留跨虚拟时间测试。修复后 ClockGuard、OfflineProtection、Reset、RecoveryControl 三包定向竞态 87 项通过。

- 设置 `GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local`，临时专用 TSDO_REMINDER_DIR、TSDO_STATE_DIR 和 DIST。最终串行 `go test -json -count=1 -timeout=600s ./...`、分别加 `-tags lite`、`-race`、`-race -tags lite`，四套各 19 个有测试的包、1,007 项通过，另 8 包无测试。正常、lite、竞态复跑、lite 竞态分别用时约 209、208、227、229 秒。各套均跳过要求单独指定产物的 TestReleaseCandidate。未见数据竞争报告。
- 首次全仓竞态约 240 秒，18 包 1,006 项通过，`TestTailcatRemoveIdleAndRedial` 在 `internal/netx/revoke_test.go:47` 报 `authorized dial failed`。未修改时限、凭据、断言或连接逻辑。单独 `go test -json -race -count=4 -timeout=240s -run '^TestTailcatRemoveIdleAndRedial$' ./internal/netx` 四次通过，全仓竞态从头复跑通过。根因仍未确认，若再现先保留脱敏连接阶段和失败行，不能判定已修复。
- `make check`、lite 和 `s15 s30 s39 s49 s39switch` 两套附加 vet、`go mod verify`、`go mod tidy -diff`、`sh -n install.sh`、`git diff --check` 均通过。新临时 DIST 执行 `make release-local`、`make verify-local`、`shasum -a 256 -c checksums.txt` 通过，指定 `TSDO_TEST_CANDIDATE="$DIST"` 后 `go test -race -json -count=1 -run '^Test(ReleaseCandidate|Installer)' ./test` 13 项通过。Linux、Windows amd64 各用 CGO_ENABLED=0 构建主程序及 cmd、control、core、proc、opstore、tui、api、apiclient、update、reminder、candidate、sync、test 的测试程序，仅交叉编译。见[本轮记录](.scratch/tailcat/issues/23-release-candidate-evidence.md)。临时构建仅用于本地检查，未保留为可发布包。
- 未实跑两条正式旧程序路径、本轮真实浏览器与伪终端、外平台运行、断电、外部网络或正式候选验收。S30、S39 仍部分通过，S47、S48 限合成和本机，S50 待验，未改变 53 项原结论。

### 本轮维护及转换验证（2027-01-01，macOS arm64，Go 1.27.5）

- 统一 `GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local`，合成副本和本机回环。先跑上轮指定四包竞态 142 项通过。新增维护反例先见 `cannot activate maintenance`、`missing pending`、`confirmation not bound to instance and directory`、`port conflict created identity`。实现中曾有未使用导入及 JSON 数组表示差异，改为规范十六进制校验。维护、诊断、原保护用例 16 项通过。四类离网后台最初均拒绝启动，改为可读后相关三包 58 项通过。
- 转换初报 `undefined: ReviewFormat` 和 `undefined: ReviewAdjustment`。补实现后 `go test -race -count=1 -run '^Test(UpgradeFormat|Conversion)' ./cmd ./internal/core` 共 54 项通过。含 16 组合、连续多次接纳、确认后变化、封存后变动、缺件、旧副本直接或维护中或已运行时转换、取消、零操作、新增后回执和重启。控制恢复最初 `undefined: ReviewRecovery`，补齐后四包定向 128 项通过。受损原件测试扩展曾报 `undefined: missing`、`interruption`，已修正变量位置及夹具中断条件，UpdateManaged 18 项通过。终端、受损见证与保护测试 16 项通过。Web `make fmt-check js-check` 14 项通过。CLI 走实际本机服务，TUI 使用模型，Web 为 Node VM，未跑浏览器和真实终端。
- 最终串行 `go test -json -count=1 -timeout=600s ./...` 及分别加 `-tags lite`、`-race`、`-race -tags lite` 均退出 0。各 19 个有测试的包，958 项通过，另 8 包无测试。用时约 207、202、235、233 秒，无竞态报告。TestReleaseCandidate 缺单独指定产物而跳过，本轮没有新候选验收。 `go build ./...` 退出 0、 `go vet ./...` 退出 0、 `git diff --check` 退出 0。未跑本轮 make check、跨平台构建、真实多进程中断、断电、原版 full/lite 升级或正式 S50。

### Task 6 本轮验证（2027-01-01，macOS arm64、Go 1.27.5）

统一设置 `GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local`。仅使用本次隔离临时目录、合成数据、模拟发布响应、本机服务和回环。测试命令输出按类别脱敏。

- 接手五包卸载、控制和提醒定向竞态基线 38 项通过，proc 当时无测试。新增反例先报 `accepted ambiguous deletion scope`、`stale selection allowed`、`ordinary yes erased a pending action` 和 `wrong server loss decision`。修复后又发现 `changed scope inherited consent`，原路径同内容替换提醒目录未被识别，已加目录与锁身份。扩展 5 包定向竞态 113 项通过。正常并列、仅切换静音、用户其他副本新动作不会误拦。未模拟真实 Windows 重解析点。
- 更新检查新增回归初报 `wrong release decision` 和 `overflow in component`，含 --force 同版及回退、默认 RC、草稿、错标签、附件和超长数字。新增受管理测试最初 `wrong repository`，模拟传输误拦真实回环 /local/instance，改为仅将本机实例探测交回原传输。编译中间报 `opt.Original undefined`，接入字段后通过。最终补齐受损原件显式重取和独占后的目录复核。更新命令、安装器及候选相关四包定向竞态 46 项通过。
- 串行 `go test -json -count=1 -timeout=600s ./...`，其余三次分别加 `-tags lite`、`-race`、`-race -tags lite`。四轮约 205、197、228、226 秒，每套 19 个有测试包，851 项测试及子测试通过，另 8 包无测试。各轮 TestReleaseCandidate 需要独立指定候选产物，单独运行如下。无竞态报告。本轮无未解决的本机测试失败。
- `make check` 退出 0，Web 13 项和 Go 19 个有测试包通过。另跑 `make fmt-check js-check`、`go build ./...`、`go vet ./...` 及 lite 和 `s15 s30 s39 s49 s39switch` 标签、`go mod verify`、`go mod tidy -diff`、`sh -n install.sh`、ShellCheck、actionlint 检查两份工作流、`git diff --check` 通过。actionlint 默认 shim 报未设版本，改用本机已安装的 1.7.12 与 ShellCheck 0.12.0，未安装或更改工具。Linux、Windows amd64 各以 CGO_ENABLED=0 交叉构建主程序和 cmd、proc、reminder、candidate、update、test 六个测试程序，未运行外平台产物。
- [隔离候选命令与范围](.scratch/tailcat/issues/23-release-candidate-evidence.md)。两次独立 `make release-local`、`make verify-local`、三平台校验、macOS version 实跑、指定 TSDO_TEST_CANDIDATE 后 `go test -race -count=1 -run '^Test(ReleaseCandidate|Installer)' ./test` 共 13 项通过。两批清单及外置记录一致，额外别名、程序字节、清单、记录变化和缺验收依据均被拦截。真实运行的是 macOS 首装和版本检查。受管理替换用合成 Go 程序，未实跑旧 full 或 lite 升级。没有使用正式发布源或正式验收包。两批产物已清理。
- 收尾复跑第 4 节第一条命令，4 包竞态 142 项通过。

### Task 4 收尾与 Task 5 本轮验证（2027-01-01，macOS arm64，Go 1.27.5）

- 统一 `GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local`。按接手指令先跑五包定向竞态 47 项、`make js-check` 9 项，均通过。新增反例复现 `read-only check treated lost refusal as empty`、`writable restart lost durable refusal`、`off-scope action offered for execution`、`clipped loss warning`、`mute left active reminder`、`missing reload`。空游标未报错，已改为直接读取 Cobra 字符串切片。修正界面及 Node 夹具缺少的提醒回调后，Task 4 定向竞态 60 项、Node 13 项通过。
- `go test -count=1 -run '^TestClockGuard' ./internal/core` 初报 `drained a newly over-limit gap`、`time filter hid a conflicting position`、`unbounded or missing skew summary`。`go test -count=1 -run '^TestProgress' ./internal/sync` 初报 `pull made no progress`、`complete message exceeded 8 MiB`、`8-plus-1 delivery failed`、`invalid operation-count boundary`。单条超限测试初次复用了前一场景写过的来源和序号而时间不同，触发真实冲突。改成独立副本通过，未放宽冲突判定。
- `go test -json -race -count=1 -timeout=600s ./internal/clock ./internal/core ./internal/sync ./internal/opstore ./internal/netx` 通过 214 项。随后新加本机 Tailcat 真实授权回环，500 条超前、另一来源 1 条和反向 1 条，范围调用 1 次，状态在线且报告 1–500 受阻。单独回环和调度等 5 项通过。最后如下定向全功能竞态和 lite 普通各 10 包 119 项通过。

```sh
export GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local
go test -json -race -count=1 -timeout=600s -run '^Test(Progress|ClockGuard|Tailcat(ProgressWhileClockBlocked|ImmediateGapRepair|RelayMultiPage|DivergentPrefix|Pause|RemoveInFlight|RemoveInterruptedPush|ReconnectOneWay|PeriodicPull)|BoundedFanout|OfflineBackoff|Submission|Input|LocalBusiness|CLIValidates|ControlRestart|TwoWindows|CleanBefore)' ./internal/{sync,core,api,apiclient,netx,control,reminder,tui} ./test ./cmd
```

- 上条命令将 `-race` 替换为 `-tags lite` 为 lite 定向。全仓依次执行 `go test -json -count=1 -timeout=600s ./...` 以及分别加 `-tags lite`、`-race`、`-race -tags lite`，耗时约 200、191、237、222 秒。每套通过 17 个有测试包、734 项测试及子测试，另 8 包无测试。未出现数据竞争，无本轮遗留失败。
- `make fmt-check js-check`、`go build ./...`、`go vet ./...` 及分别加 `-tags lite`、`-tags 's15 s30 s39 s49 s39switch'`、`go mod verify`、`go mod tidy -diff`、`sh -n install.sh` 和 `git diff --check` 通过。Linux、Windows amd64 各用 `CGO_ENABLED=0` 交叉构建主程序和 cmd、internal 下的 api、apiclient、control、core、netx、opstore、reminder、sync、tui 以及 test 共 11 个测试程序，未运行外平台产物。
- 本轮只用临时合成数据、隔离副本和本机回环。Web 新交互为 Node 模拟页面，TUI 为 Bubble Tea 模型，CLI 有真实后台。未重跑前轮 Chromium 和伪终端。大响应兼容为模拟旧发送端。未验证外平台运行、实际旧程序升级、真实断电、真机网络或正式 S50。

### Task 4 本轮验证（2027-01-01，macOS arm64，Go 1.27.5）

- 设置 `GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local`。接手与收尾按原第 4 节执行四包定向竞态，13 项均通过。修改前新增 API 测试复现 `lost reply repeated the business operation`、`unverified submission read, HTTP 200`（旧兜底跳转）、`late request escaped permanent refusal`。新增提醒测试先报 `undefined: Store` 和 `undefined: Binding`。实现后均通过。
- 定向 `go test -json -race -count=1 -run '^Test(Submission|Input|LocalBusiness|CLIValidates|ControlRestart|TwoWindows|CleanBefore)' ./internal/api ./internal/apiclient ./internal/tui ./internal/reminder ./cmd` 通过 47 项。跨端重启、匿名写入另跑两轮竞态通过。含清单创建后结束、移动后原清单到达、外部先恢复、控制与业务证据损坏和目录复制。Go 客户端及 Bubble Tea 模型从重启前时钟拒绝续办，原始字段核对通过。未跑本轮真实伪终端。
- `make fmt-check js-check` 的 9 项 Node 测试、`go build ./...`、`go vet ./...` 及分别带 `-tags lite` 和 `-tags 's15 s30 s39 s49 s39switch'`、`go mod verify`、`go mod tidy -diff`（无差异）、`sh -n install.sh` 和 `git diff --check` 通过。Linux、Windows amd64 分别以 CGO_ENABLED=0 交叉编译主程序及 cmd、api、apiclient、control、core、opstore、reminder、tui 测试程序，均通过，未运行外平台产物。
- 用离线 Playwright CLI、Chromium 和模块内临时 LocalMux 夹具实测中英文新增、删除、查历史、恢复、刷新、两页 IndexedDB 未决结束及阻止新重试。另预置虚拟时钟偏差下的未执行结果，重开后从 Web 补输入，普通换行不匹配被拒，设置真实 UTF-8 文件后完成两步，日期等价、显式优先级 0 和 CRLF 均保留。最初原生确认框中断 CLI，改由页面夹具代答。最初调用未导出函数报 `Submissions.start is not a function`，改由公开 request 注入丢响应。未操作系统文件选择窗口，未验证真实断电。夹具已清理。一次包含强制删除的整条命令被自动审批拒绝，未执行。已改用测试框架和隔离临时目录完成验证。
- 四套全仓按顺序执行 `go test -json -count=1 -timeout=600s ./...` 以及分别加 `-tags lite`、`-race`、`-race -tags lite`，各 16 个有测试的包、676 项测试及子测试通过，另 9 包无测试。约 189.3、184.1、220.8、205.8 秒，均退出 0，无竞态报告。没有未解决的本轮测试失败。仅本机合成数据，S50 和原真机网络缺口仍待验。

### Task 3 本轮验证（2027-01-01，macOS arm64、Go 1.27.5、Node 26.15.0）

- 设 `GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local`。接手和收尾均执行 `go test -count=1 ./internal/api ./internal/apiclient ./internal/tui ./cmd -run 'Test(CLIValidatesBeforeListCreation|LocalBusinessEncodingAndBindings|MutationUsesDisplayedVersions|ListConditionsAndNoOp|OldUndoCannotRestoreNewDeletion)'`，四包通过。
- 初始 `go test -count=1 -run '^TestInput(CLI|TUI)' ./cmd ./internal/tui` 失败，包含 `case-only selection needs explicit ID`、`missing full ID treated as new name`、`bad input wrote data`、`unassigned filter` 和 `refresh followed row index`。修复后 `go test -race -count=1 -run '^Test(Input|CLIValidates|MutationUses|ListSwitch|LocalBusiness|DeletedDetail|OldUndo|ConcurrentMutation|ListConditions|AssignmentSnapshot)' ./internal/api ./internal/apiclient ./internal/tui ./internal/store ./cmd` 五包 39 项通过。第 4 节首条命令四包 13 项通过。
- `node --check internal/api/web/app.js`、`node --test internal/api/web/input.test.js` 六项、`make fmt-check js-check`、`go vet ./...` 及 `-tags lite`、`-tags 's15 s30 s39 s49 s39switch'`、`go mod verify`、`go mod tidy -diff`、`go build ./...`、`sh -n install.sh` 和 `git diff --check` 均通过。以 `GOOS=linux`、`GOOS=windows` 分别搭配 `GOARCH=amd64 CGO_ENABLED=0` 交叉编译主程序及 cmd、api、apiclient、tui、store 五包测试程序通过，未执行目标平台产物。
- 串行执行 `go test -json -count=1 -timeout=600s ./...`，另三套分别增加 `-tags lite`、`-race`、`-race -tags lite`。依次用时约 181.7、181.1、222.0、216.2 秒。每套 15 个测试包共 645 项测试及子测试通过，另 9 包无测试文件，均退出 0，无竞态报告。
- 使用临时 Go overlay 在模块内编译真实 LocalMux 夹具，最初直接在模块外编译报 `use of internal package tsdo/internal/api not allowed`。Chromium 初验 POST 已返回 201 却看不到待办，复现 `waiting for locator('#todos .todo') to be visible`。已移除误插在 renderNodes 的待办变量访问。两页中英文联测通过，覆盖 1100 和 390 像素宽，20 次主页面写请求，跨页目标变化、草稿、旧撤销 409、新撤销、移动和原文。先用合成 File，再用 Playwright setInputFiles 设置真实临时文件。第二种夹具最初把转义写成字面字符，报 `CHECK-preview`，修正后通过。未自动操作系统文件选择窗口。
- 用本轮二进制和实际目录租约在 112×30 伪终端测试文件新增、原清单删除、未归属及完成切换。首次退出报 `TimeoutExpired`，已按本次测试程序和参数精确终止残留夹具。退出时继续排空伪终端输出后中英文各连续两轮退出 0。未改产品退出逻辑。全部夹具仅使用新建的临时目录、回环和合成数据。当前无遗留测试失败，未验收正式候选、跨重启提交或真机网络。

### Task 2 本轮验证（2027-01-01，macOS arm64、Go 1.27.5）

- 接手后按第 4 节执行 `GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local go test -count=1 ./internal/api ./internal/clock ./internal/core ./internal/store`，四包均通过。未覆盖下述新增反例。

- 新增 `internal/api/version_test.go` 的目标冲突、恢复证据、输入及两种字节边界用例，扩展 `internal/api/api_test.go` 的严格日期和 `internal/clock/hlc_test.go` 的虚拟时间边界。修复前 `go test -count=1 -run '^Test(TargetChanged|IncompleteRestore|StrictBody|NormalizedBusiness|NormalizeDueUTC|ObserveLeaves)' ./internal/api ./internal/clock` 两包均失败。包括 `got HTTP 200, want 409 target_changed`、`got HTTP 201, want 409 target_changed`、`unexpected restore status 200`、`bad request status 201`、`last available counter lost: hybrid logical clock counter exhausted`，以及转义、版本开销、日期扩展后字节数误判。

- Unicode 正例最初共用已建 Inbox，第二次未带清单版本实际报 `428 list_version required`。改为每个输入隔离建副本，另测已有 Inbox 强制版本。第一次四包竞态的 `TestRecoveryAfterLostResponse` 失败，单独复现 `delivery_test.go:217: POST /todos: list_version required`。更新 Go 客户端后，`go test -count=1 -race ./internal/api ./internal/core ./internal/store ./internal/clock ./internal/apiclient ./internal/i18n` 六包通过。

- 首轮 `go test -json -count=1 -timeout=600s ./...` 通过 14 包，`cmd` 中 TestTailcatNearby、TestTailcatRestoreRelay、TestTailcatRejoin 两分支和 TestTailcatSyncAndRestart 报多个 Inbox、`offline creation failed` 或目标变化。改为选原清单，跨副本重加场景先等初始删除收敛。随后 `go test -race -count=1 -run '^Test(TailcatSyncAndRestart|TailcatRejoin|TailcatNearby|TailcatRestoreRelay|ListSwitchKeys)$' ./cmd ./internal/tui` 两包 7 项通过。

- 写入竞争、旧撤销、响应锁内快照、重启最后计数、模拟回拨和条件请求头已有回归。`go test -race -count=3 -run 'Test(ReplayedClock|RollbackAdmission|GuardPreflight|ConcurrentMutation|OldUndo|ConditionalHeaders)' ./internal/core ./internal/api` 通过。CLI 双语错误与无副作用、Go 客户端编码通过。调整为追加成功后提交计数，再跑六包相关定向竞态 10 项通过。未改系统时钟。

- `go test -race -count=1 ./internal/api ./internal/core ./internal/store ./internal/clock ./internal/apiclient ./internal/tui ./internal/i18n` 七包通过。`go vet ./...`、`go vet -tags lite ./...`、`go vet -tags 's15 s30 s39 s49 s39switch' ./...`、`go mod verify`、`go mod tidy -diff`、`go build ./...`、`make fmt-check js-check`、`node --check internal/api/web/app.js`、`sh -n install.sh`、`git diff --check` 通过。Node VM 直接提取 Web 的新增与撤销函数，在模拟 DOM 与 API 下复核原输入和两次独立撤销，已通过。后续真实浏览器验证见下。
- 修复后 `go test -json -count=1 -timeout=600s ./...` 与增加 `-tags lite` 的普通回归串行通过，每套 15 个测试包、632 项测试及子测试，另 9 包无测试文件。

- `go test -json -count=1 -timeout=600s -race ./...` 和 `go test -json -count=1 -timeout=600s -race -tags lite ./...` 串行通过。每套 15 个测试包、632 项测试及子测试，另 9 包无测试文件，均无竞态报告。四套全仓当前无遗留失败。

- `go test -json -count=1 -timeout=600s -race -tags 's15 s30 s39 s49' -run '^Test(S15|S30|S39|S49)' ./cmd ./internal/netx` 本机默认回环与合成十副本共 35 项通过。未执行外部真机场景。
- Linux、Windows amd64 均以 `CGO_ENABLED=0`、相应 `GOOS`、`GOARCH=amd64` 运行 `go build -o <临时程序> .`，再用 `go test -c -o <临时测试程序> <包>` 编译 clock、core、store、api、apiclient、tui 和 cmd。两平台主程序和七个测试程序均通过，只编译，未运行外平台程序。临时产物已清理。
- Playwright CLI 离线驱动 Chromium，使用隔离目录和合成副本，经真实 `api.New(...).LocalMux` 回环服务打开内嵌页面。首次临时夹具未创建状态目录，服务启动前置断言报 `AssertionError`，补建独占空目录后通过。两种语言各新增、删除并撤销一条待办，核对 HTTP 201/200/200、恢复后的原 ID 和可见状态，重载后两条均在，日志为创建 Inbox 一条加两轮各三条，共 7 条。临时服务、浏览器会话和目录已清理。没有验证完整三端续办、真实断电或候选升级。

- 最终复跑第 4 节首条定向命令，API、apiclient、TUI 和 cmd 全部通过。新旧文件移动后已修正交接里的相关源码链接。五节结构、Task 1 和 Task 2 各 7 项已勾选、Task 3 的 7 项仍待办。本次本地工作到此交接。

### Task 1 本轮验证（2027-01-01，macOS arm64、Go 1.27.5）

- 设 `GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local`。接手基线 `go test -count=1 ./internal/control ./internal/core ./internal/opstore ./internal/store` 与 `git diff --check` 通过。原测试误将旧身份自动改写当作通过，后续按 Q140、Q180、Q193–Q199 和计划改为验证保护。

- 修改前新增反例实际报 `legacy identity opened for writing without upgrade authorization`、`startup accepted invalid state`、`created a replacement identity`。修复后 `go test -count=1 ./internal/core ./internal/proc ./cmd -run 'Test(LegacyState|StateStrict|MissingIdentity|LocalMutate|UninstallDirectoryChecks)'` 通过（proc 无测试文件）。

- 新增历史和版本测试先报 `history exceeded verified prefix`、`replacement not detected`、`read did not include the version of the returned fields`。修改后 `go test -count=1 -race ./internal/control ./internal/core ./internal/opstore ./internal/store ./internal/api ./cmd -run 'Test(Validated|Inspected|Append|Legacy|State|History|EntityVersion|Version|Missing|LocalMutate|UninstallDirectoryChecks|GroupPrivacy|TailcatUpgradeAndRelay)'` 六包通过。仅为定向回归。

- 控制反例修改前实际报 `unverified control history accepted`、`unsafe transition accepted`。修复后 `go test -race -count=3 ./internal/control` 通过。新增 cmd 联测因使用端口 0 未到达目录检查，首轮报 `destructive preflight did not report protection`。改为动态分配后释放的回环端口，`go test -race -count=1 -run '^Test(ProtectedReplica|ControlRestart|DoctorDoesNot)' ./cmd` 通过。
- 完整 `go test -json -count=1 -timeout=600s ./cmd` 通过 118 项测试及子测试（173.654 秒）。其间补充运行期控制异常保护。之后四包 `go test -count=1 ./internal/control ./internal/core ./internal/opstore ./internal/store` 和同命令加 `-race` 均通过。`go vet ./...`、`go mod verify`、`gofmt -l .`、`node --check internal/api/web/app.js`、`sh -n install.sh`、`git diff --check` 通过。
- 额外 `go test -race -count=1 -run '^Test(IllegalTransition|VersionRange|ReadOnlyEvidence|ProtectedReplica|ControlRestart|DoctorDoesNot|ControlFault)' ./internal/{core,control,opstore} ./cmd` 共 21 项通过。含独立重新计算外层核验摘要后仍须拒绝的非法状态转换，以及多来源、运行期控制异常、整数精度和输入转义。
- 已通过 `go build ./...`、`go vet ./...`、`go vet -tags lite ./...`、`go mod verify`、`go mod tidy -diff`、格式、Web 与 shell 语法和差异检查。Linux amd64、Windows amd64 使用 `CGO_ENABLED=0` 构建主程序及五包测试程序（control、core、opstore、store、cmd）通过，只交叉编译，未执行外平台产物。
- 最终四套全仓串行回归全部通过。每套各 15 个测试包、542 项测试及子测试，另 9 包无测试文件。无未解决的本轮失败。两套竞态没有报告数据竞争。复现命令如下。

```sh
export GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local
go test -json -count=1 -timeout=600s ./...
go test -json -count=1 -timeout=600s -tags lite ./...
go test -json -count=1 -timeout=600s -race ./...
go test -json -count=1 -timeout=600s -race -tags lite ./...
```

- `lite` 仅用于兼容构建标签回归。使用合成副本和本机回环，未验证物理断电、实际旧程序转换、跨平台运行或真机网络。没有接触日常安装、真实发布源或额外远端。未生成发布候选，S50 仍待验。文档五节结构、计划 7 项、三个文件的链接及新文件行尾空白均已核对。

### T23 先前内联实现阶段（Task 1 与 Task 2 基础部分，2027-01-01）

- 新增 `internal/control/types.go`、`internal/control/store.go` 及 `internal/control/store_test.go`。本机提交控制日志按每个提交连续递增的十进制字符串版本保存完整计划、发送前“可能已发出”标记、步骤回执、结束意图和清理证明。重复相同摘要幂等，标识或摘要冲突拒绝，损坏日志拒绝打开，清理后的记录拒绝继续写入。
- `internal/core/core.go` 的 `State` 以 format 2 写入结构化 `node_id.value`。旧字符串节点只在严格读取后转换并回写，format 2 的字符串节点和未知字段拒绝。新增只读 `ReadState`，`cmd/misc.go` 与 `cmd/ops.go` 共用该解析器。
- `internal/store/store.go` 新增稳定 `EntityVersion`，覆盖完整字段、字段 HLC 和删除状态。`internal/core/core.go` 新增 `EntityVersion` 与 `MutateIfVersion`，过期目标返回 `ErrTargetChanged` 且不追加业务日志。
- `internal/api/api.go` 在列表和待办响应中返回 `entity_version`，带正确版本的编辑可写，过期版本返回 HTTP 409 `target_changed`。截止时间拒绝非零小数秒。`internal/opstore/log.go` 新增只读 `Inspect`，区分 stable、pending、invalid、unknown suffix、missing 和 identity replaced。
- 已通过 `GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local go test -race ./internal/control ./internal/core ./internal/store`、`go test ./internal/opstore`、`go test ./internal/api ./internal/core ./internal/opstore ./internal/control ./internal/store`，以及 `go test ./cmd -run '^TestUninstallDirectoryChecks$' -count=1`。完整 `go test ./cmd` 在修复状态未知字段检查后需重新执行。尚未运行全仓、lite、竞态全仓或 S50 候选验收。

### 第二十五轮提问依据（2027-01-01，macOS arm64、Go 1.27.5、Node 26.15.0）

已读完交接，核对 T23、S50、关键实现、第二十四轮原始提问及用户在下一会话对第 4 节的答复。本轮只在隔离临时目录中使用合成数据、内存 HTTP 和现有本机回环测试。Go 设 `GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local`。以下覆盖层与独立模型不入仓。通过包括复现现状，S50 仍待验。

**跨端输入和请求字节数**

- 上次中断前 `TestR25Budget` 三轮均有一项子测试失败，原汇总未显示子项。本次按原构造复查，[服务端](https://github.com/Tao31415/tsdo/blob/f1159d92a1a966e49c6cc3466f90d121c75aa6b3/internal/api/api.go#L321)会把全是 U+2028 的标题裁成空串。未转义的请求虽仅 540,012 字节，仍返回 400 和 `title required`，原临时断言误期望 201。修正临时预期，另在两端各加一个普通字符隔离空白和大小影响。
- `go test -race -count=3 -p 1 -timeout=130s -json -overlay=<临时配置> -run '^TestR25' ./internal/api`，Budget、Dates、Notes 三项及 6 个子测试各三轮通过。每轮用 LocalMux 处理 6 组各 3 种编码，另用 Node 核对 JSON.stringify 字节数。单字段标题请求恰好 1,048,576 字节时 201，多一字节时 400。18 万个 `&` 直接编码 180,012 字节，[Go 默认编码](internal/apiclient/client.go#L81) 1,080,012 字节。夹在普通字符间的 18 万个 U+2028 分别为 540,014 和 1,080,014 字节，两组均为前者 201、后者 400。禁用 HTML 转义只解决前一组。拒绝时均未建清单或待办。实验未附带尚未实现的提交条件。
- 7 组备注含不同换行、制表、U+2028 或 NUL，经 JSON 后在合成副本中逐字保留。现有 [normalizeDue](internal/api/request.go#L26) 接受 `.0000000001` 等非零小数并存为整秒。Q314 已要求拒绝此类输入，须直接检查原输入的全部小数位。此处只验证当前 API。

**双向同步和进度**

- `go test -race -count=3 -p 1 -timeout=130s -json -overlay=<临时配置> -run '^TestR25' ./internal/sync`，Duplex 和 ByteCap 共 5 个子测试各三轮通过。使用真实日志、重开、[syncPeerAddr](internal/sync/engine.go#L356) 和 [同步处理器](internal/sync/handler.go#L10)，内存传输、无名单。未验证真实通道或组权限。
- 虚拟时间下，前一来源领先 300,001 毫秒，另有正常来源 1 条、本端反向 1 条。超前 499 条时正常来源与反向各到达 1 条。超前 500 或 501 条时第一次拉取即报 `pull made no progress`，正常来源 0、反向请求 0。用测试代码另行请求正常来源的精确范围再推送反向操作，双方各到 1 条，受阻来源向量仍为 0。虚拟时间前进 1 毫秒后均能补齐。此处未实现正式调度。现有 [RangeResponse](internal/sync/proto.go#L38) 无前缀字段，不能替代正常的前缀核验。
- 每条合成业务操作带 1,000,000 个 ASCII 标题字节。8 条推送请求 8,001,155 字节，接收 8 条。9 条共 9,001,296 字节，超过[请求体限制](internal/sync/handler.go#L94)，返回 400，接收 0 条。另按 8 加 1 分批可收齐。反向新副本一次拉取的响应 9,001,416 字节，能收齐全部 9 条。500 条数量限制无法保证字节数合规。

**浏览器输入**

- 离线 Playwright CLI、Chromium 160.0.8195.19，在空白页拦截网络，重复两轮各 11 个合成字符串。单行输入框改变了含 CR、LF、CRLF 及末尾 LF 的 4 组，多行框改变了含 CR 和 CRLF 的 2 组。`File.text()` 丢掉开头的 U+FEFF。按字节读取并使用 `TextDecoder("utf-8", {fatal:true, ignoreBOM:true})` 和 JSON 往返各自保留全部 11 组。测试的是浏览器输入与读取能力，未实现或验证正式续办界面。首次直接执行 CLI 包装脚本报 `permission denied`，改用 bash 调用成功，隔离浏览器已关闭。

**提交、清理和卸载**

- 独立 Python 模型复核前次中断前的观察。共享同一存储，两端都在服务受理前保存动作，结束回包丢失，重试若先受理则再次明确未执行。保留各自“保存 → 受理 → 回包或丢包”的先后。12 种顺序中，用最后保存的动作覆盖前一动作会有 3 种丢掉仍待确认的结束提醒。单独保留结束意图为 0 种。该模型不赋予客户端决定执行顺序的权力，服务端仍按 Q206。
- 另枚举“保存 → 发送前复读 → 发送”和“保存 → 预览清理 → 确认清理”的 6 种交错。3 种清理先于发送，其中 2 种在复读后、实际发送前。仅复读时这 2 种都可能清掉仍被认为未发送的记录后发出请求。把复读改为事务内标记“可能发出”，清理时复核该阶段，则这 2 种分别需要重新确认、或在已经看到风险后清理。不能据此承诺清理能取消请求。
- 4 个连续结果版本与 4 个不同墙钟时间共 24 种对应方式，取历史最大时间有 18 种会显示成另一个版本的时间。另构造 7 个待核对记录状态，涵盖提交 ID、版本、进度、本端记录标识、动作及提醒开关。排除只有开关不同的一对，剩下 20 对实质变化，仅比较数量、仅 ID、ID 加版本分别漏掉 20、14、9 对。比较 5 项实质信息时漏 0 对。模型次数均不表示发生概率。
- 回查第二十四轮答复所在会话的临时测试 `go test -race -json -p 1 -count=3 -timeout=90s -overlay=<临时配置> -run '^TestR25Scope$' ./internal/proc`，8 项各 3 次通过。真实子目录中的合成副本持有租约，或者确认期间新建、移入子副本时，父目录仍可取得独立租约并通过 [checkRemovable](internal/proc/remove.go#L53)。同样检查了并列目录、外链、程序树和记录变化。只核对预检与锁，未调用 [removeStopped](internal/proc/remove.go#L145)，未删除实际副本。T22 已有角色和交接限制继续有效。

**乱序补齐与时钟**

- `go test -race -count=3 -p 1 -timeout=130s -json -overlay=<临时配置> -run '^TestR25' ./internal/core`，Delayed、Separate 两项及 5 个子测试最终各三轮通过。首次 Delayed 报 `R25: delayed`。复查发现第一段虚拟时间结束时其子测试临时目录已清理，改由外层测试持有目录后通过。未改系统时钟。
- 序号 2 入缓存时领先 300,000 毫秒。补到序号 1 时，分别仍领先 300,000 和已领先 300,001 毫秒，[缓存排空](internal/core/core.go#L327)均应用 2 条、告警 0 条。另测本批、已持久化、已有缺口缓存、先跳过超前项再收到正常项等顺序，当前处理都没报告时间超限那份与另一份的冲突。把原超前项在时间回到边界后再次送达才报告冲突。Q322 已覆盖有双方证据的情形，跨批次已跳过的操作是否保留证据另见第 4 节。

**候选选版和校验**

- `go test -race -count=3 -p 1 -timeout=130s -json -overlay=<临时配置> -run '^TestR25' ./internal/update`，Check 8 个子场景各三轮通过。[Run](internal/update/update.go#L50) 只调用内存 HTTP，目标是临时普通文件，停服回调只计数后立即返回固定错误。8 组检查均只取一次元数据并报告可用。实际走下载分支时，仅本平台摘要不符在回调前被拦截。正常、缺清单、同名程序重复、校验清单重复、其他平台缺条目、其他平台摘要改变、额外脚本附件均到达回调。各组原文件未变，未执行下载内容。单独安装一个平台只能验证该程序和清单结构，其他平台的实际字节须在候选验收时逐一核对。
- 未访问真实发布源或日常安装，未构建或发布正式候选。[当前更新命令](cmd/update.go#L23) 在没有环境覆盖时读构建值，[安装脚本](install.sh#L8) 自带默认仓库。两者尚无已确认来源记录。

**无覆盖层的定向回归**

本机 9 包 48 项及 20 个子测试通过，未跳过。另通过 `node --check internal/api/web/app.js`、`sh -n install.sh`、`git diff --check`。核对五节结构、Q311–Q328 的 18 条原文、Q329–Q346 的连续编号、95 处本地链接和锚点。其余 47 项工作树状态及其中 44 个现存文件的内容与接手时一致。未做全仓、真实断电、三平台正式升级、真机网络或正式 S50 验收。

```sh
GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local go test -race -count=1 -p 1 -timeout=240s -json \
  -run '^(TestLocalMutateAndReplay|TestReceiveOpsWithGap|TestConflictConverges|TestConflictRejectsWholeBatch|TestOriginsPreservePerOperationSnapshotsAndCursor|TestOriginHistoryLocalOnly|TestPrefixesAcrossRestart|TestFieldLevelLWW|TestConvergence|TestIdempotentApply|TestListsDeterministicOrder|TestTodoOrderOnEqualTimestamps|TestNormalizeDueUTC|TestListSwitchKeys|TestViewFitsTerminal|TestOriginsPanelFitsTerminal|TestOriginsCLIShowsPerOperationSource|TestTailcatSyncAndRestart|TestTailcatRejoin|TestNowMonotonic|TestNowConcurrentUnique|TestObserveAdvancesPastRemote|TestObserveNeverGoesBackwards|TestCompare|TestAssetName|TestInstallerHelpIsSingleRelease|TestInstallerRejectsLegacyLite|TestRejectBadNodeAndSkew|TestReplicaPortReuse|TestUnverifiedPort|TestStopRequiresConfirmedExit|TestUninstallDirectoryChecks|TestUninstallReplacedDirectory|TestUninstallReplacedService|TestOfflineBackoff|TestBoundedFanout|TestUninstallKeepData|TestOriginMetadataKeepsLegacyFieldsAndSeparatesTunnelAddresses|TestRTTLabel|TestUninstallSafety|TestUninstallRoleChanged|TestUninstallKeepTransfer|TestUninstallMember|TestUninstallAdmin|TestRecoveryAfterLocalStorageFault|TestRejoinAfterDetectedConflict|TestTailcatUnavailableLocalEditing|TestTailcatLostRelayOnRestart)$' \
  ./internal/api ./internal/core ./internal/store ./internal/opstore ./internal/tui ./internal/clock ./internal/update ./cmd ./test
```

### 第二十四轮提问依据（2027-01-01，macOS arm64、Go 1.27.5、Node 26.15.0）

已完整阅读交接，核对 T23、S50、原第二十三轮提问、相关前轮原答复及工作树。只用隔离临时目录、合成数据、内存 HTTP 和现有本机回环回归。Go 均设 `GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local`。下列临时覆盖测试与独立模型不入仓。观察断言通过包括复现当前缺陷，不计 S50。没有修改时钟、系统网络或日常安装，没有访问真实发布源。

**重试与分页的独立顺序模型**

- Python 枚举重试已在本端保存、响应丢失时，服务端状态由版本 1 的“明确未执行”变为版本 2，以及两组各自先读后回的全部 30 种顺序。两次查询都属于本次重新找回的记录。若看到版本 1 就清理，版本 2 为部分完成或结果不确定时，各有 24 种丢失提醒。版本 2 为已完成或再次未执行时，各有 16 种在客户端还未看见新结果时就丢失提醒。要求版本高于本次重试基准再按 Q295 处理，上述四组均无误清。此处没有模拟服务端实际写入。
- 另枚举首次计数耗尽、回复、时钟恢复、同一请求的第二份副本抵达、用户要求结束。约束首次检查早于恢复和第二份抵达，结束晚于回复。12 种顺序中，仅返回临时错误且无持久记录时有 3 种第二份会执行，其中 2 种发生在用户收到回复之后。按已受理的未执行结果阻止普通重复请求时为 0。未模拟意图写入失败。
- 40 笔提交每页 20 条，按最近进度排序，读首屏后每次选一笔更新并排到首位。40 种变更中，按偏移或旧完整排序键续页各漏读 20 种，重新定位页尾 ID 再续页漏读 21 种。最初把按页尾 ID 定位的漏读数计为 20，漏算了页尾本身移到首位的情形，修正后通过。展示投影含进度时可以识别全部 40 次变化。现有[来源页](internal/core/origins.go#L24)按操作分页，提交页要处理同一笔进度的变化。

**三端输入与卸载**

- Node 取 [Web 新增表单](internal/api/web/app.js#L1935)和 JSON 函数，以模拟输入框和请求收集 4 组数据。Go 临时测试用内存传输收集 [TUI](internal/tui/app.go#L395) 和 [CLI 共用客户端](internal/apiclient/client.go#L274)的 7 个请求，并用 [LocalMux](internal/api/api.go#L83) 在合成副本创建 8 条待办。`go test -race -count=3 -json -p 1 -timeout=90s -overlay=<临时配置> -run '^TestRound24(Input|Normalize)$' ./internal/tui ./internal/api`，两项各三次通过。首次临时测试漏传 New 的第四个参数，报 `not enough arguments in call to New`，补 nil 后重跑。未启用真实浏览器。
- Web 省略优先级，TUI 默认传 2。[服务端](https://github.com/Tao31415/tsdo/blob/f1159d92a1a966e49c6cc3466f90d121c75aa6b3/internal/api/api.go#L321)接收省略、显式默认及空可选字段时可得到相同字段。共用客户端创建时省略空备注和空截止时间，编辑时可显式清空。首尾普通空格和 U+00A0 的两端结果一致，U+0085 的发送内容不同，服务端裁剪后相同。U+FEFF 在 Web 被裁掉，在 TUI 和服务端保留。[日期转换](internal/api/request.go#L26)把带时差的 .901 秒和 UTC 的 .111 秒都转为同一 UTC 整秒。不能凭最终字段推导原请求的输入条件。
- 临时 `go test -overlay=<临时配置> -json -p 1 -race -count=3 -run '^TestQ298Paths$' -timeout=90s ./internal/proc`，5 个子项各三次通过。[配置](internal/config/config.go#L29)定位失败回退相对路径。[卸载预检](internal/proc/remove.go#L53)对合成记录目录嵌套、别名指入和确认后新增子目录均放行。[目录删除](internal/proc/remove.go#L145)会递归处理整个选定目录。原目录同卷改名保留目录身份，同内容的新目录不继承原确认，两目录可各自取得[租约](internal/proc/replica.go#L56)。本实验仅做预检和租约验证。普通[连接入口](cmd/client.go#L15)可能[创建目录并启动后台](internal/proc/proc.go#L21)，不适合作为纯本端查阅入口。

**时钟与来源补齐**

- `go test -race -json -count=3 -p 1 -timeout=90s -overlay=<临时配置> -run '^TestR24Boundary$' ./internal/sync`，6 个场景各三次通过。Go synctest 用两个虚拟时间环境模拟回拨一小时，重开并新写后仍超前一小时，本机未告警，另一端跳过两条且无缺口提示。领先 300001 毫秒仍跳过，300000 毫秒可收齐。首条超限、次条合法时次条等待补齐，首条到达后推进。在线收到同毫秒计数 17 后本机写出 1，超前 1 毫秒且计数为上限减一时写出 0，两次标题均未生效。
- [接收处理](internal/core/core.go#L234)先过滤时间再查矛盾。同位置的不同内容有一份刚好超限时，首批未报冲突且写入了其他记录，测试时间前进 1 毫秒重收才拒绝整批。参见[同一位置的冲突规则](docs/protocol.md#vector-clocks)。
- 实际调用 [syncPeerAddr](internal/sync/engine.go#L356)，使用内存传输，未用真实连接或组名单。[按来源排序](internal/opstore/log.go#L174)时，前一来源超限 499 条加后一来源正常 1 条，后者能收到，显示在线。改成 500 加 1，正常来源也收不到，出现 `pull made no progress` 并记为 [peer_unavailable](internal/sync/engine.go#L482)。连续两轮分别积累 998 和 1000 条告警。虚拟时间前进 1 毫秒后均能补齐，旧告警仍在。

**发布选择与产物**

- `go test -json -race -count=3 -overlay=<临时配置> -run '^TestR24(Unknown|Numbers)$' ./internal/update`，11 组观察各三次通过。仅内存发布响应和 CheckOnly。空版本、dev、(devel)、unknown、0.1、带自定义构建后缀及[源码默认版本](internal/buildinfo/buildinfo.go#L10)，现有更新器都报告指定候选可升级。[解析](https://github.com/Tao31415/tsdo/blob/f1159d92a1a966e49c6cc3466f90d121c75aa6b3/internal/update/update.go#L326)忽略溢出，在主、次、补丁、RC 四段都把 2^63−1 和 2^63 判为相等。Q16 仍禁止无法判断当前版本时自动覆盖，Q307 要求的十进制数字须精确比较。
- 独立小程序通过 `go build -ldflags '-s -w -X main.tag=<合成标签>'` 注入两个 RC 版本。执行这两个合成程序均能正确报告版本。使用发布命令中的 `-trimpath` 时，`go version -m` 没有显示任一注入值，去掉时两者均能看到。只证明这个构建环境下该读取方式不充分。没有运行来源不明的程序。
- 另用临时最小模块和现有 [Makefile](Makefile#L44) 两次运行 `make release-local`，同一标签及合成提交，仅 DATE 相差一秒，三平台 3/3 程序字节均改变。预放一个合成旧 lite 文件，两次校验清单都包含 4 条。当前[工作流](https://github.com/Tao31415/tsdo/blob/f1159d92a1a966e49c6cc3466f90d121c75aa6b3/.github/workflows/release.yml#L116)还会单独附加 install.sh。[安装脚本](install.sh#L8)与[更新器](cmd/update.go#L23)都允许环境指定发布仓库。未构建或发布真实候选。

**当前工作树定向回归**

无覆盖层的 9 包 37 项及 19 个子测试通过，无跳过。已核对五节结构、16 项采纳原文、18 项新题连续性、73 处本地链接及其锚点、原工作树其余 47 项的状态与现存文件内容。`node --check internal/api/web/app.js`、`sh -n install.sh`、`git diff --check` 通过。未运行全仓、真实断电、三平台正式升级、真机网络或正式 S50 验收。

```sh
GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local go test -race -count=1 -json -p 1 -timeout=210s \
  -run '^(TestLocalMutateAndReplay|TestReceiveOpsWithGap|TestConflictConverges|TestConflictRejectsWholeBatch|TestOriginsPreservePerOperationSnapshotsAndCursor|TestOriginHistoryLocalOnly|TestPrefixesAcrossRestart|TestFieldLevelLWW|TestConvergence|TestIdempotentApply|TestListsDeterministicOrder|TestTodoOrderOnEqualTimestamps|TestNormalizeDueUTC|TestListSwitchKeys|TestViewFitsTerminal|TestOriginsPanelFitsTerminal|TestOriginsCLIShowsPerOperationSource|TestTailcatSyncAndRestart|TestTailcatRejoin|TestNowMonotonic|TestNowConcurrentUnique|TestObserveAdvancesPastRemote|TestObserveNeverGoesBackwards|TestCompare|TestAssetName|TestInstallerHelpIsSingleRelease|TestInstallerRejectsLegacyLite|TestRejectBadNodeAndSkew|TestReplicaPortReuse|TestUnverifiedPort|TestStopRequiresConfirmedExit|TestUninstallDirectoryChecks|TestUninstallReplacedDirectory|TestUninstallReplacedService|TestOfflineBackoff|TestBoundedFanout|TestUninstallKeepData)$' \
  ./internal/api ./internal/core ./internal/store ./internal/opstore ./internal/tui ./cmd ./internal/clock ./internal/update ./test
```

### 第二十三轮提问依据（2027-01-01，macOS arm64、Go 1.27.5、Node 26.15.0）

核对本项目从第一轮到第二十二轮的原始问题和当前工作树。第二十二轮完整提问及紧随的“全部 yes”见本项目“继续开发”会话。另查“验证拒绝记录恢复、已删除列表翻页与中断后执行资格”会话中已完成的实验，以下分别注明来源。使用隔离临时目录和合成数据，不访问真实发布源、不操作日常安装。Go 设置 `GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local`。

**第二十二轮的补充证据**

- 先前的独立 Python 文件模型在指定写入点终止子进程。首次写拒绝、从尚未追加续办、从完整追加续办分别测试 50、34、28 个中断样本。三组分别有 4、4、0 个样本须保护，走到可见或回复时均有完整依据。另测 312 个断行和 46 个不匹配样本。它们与下文 252 个逻辑样本是两套实验，不可合并成产品通过率。
- 先前的 Store 分页模型使用 5 个同毫秒删除，遍历 120 种顺序和 480 个续页边界。仅毫秒、加计数、再加来源节点各漏 480、240、120 次，完整 HLC 加完整待办 ID 漏 0 次。39 组插入、恢复和重删都会改变视图。另 17 组中有 8 组展示投影未变，内有 4 组待办字段时钟改变。临时测试最初把紧跟游标的插入误计为漏项，修正预期后通过。覆盖的是排序及投影，不是正式游标。
- **本次复核恢复是否真正生效。** `go test -overlay=<临时配置> -race -json -count=3 -p 1 -timeout=90s -run '^TestRound23WriteEffect$' ./internal/api`。用 `testing/synctest` 固定测试时间，不动系统时钟。合成创建和删除经 ReceiveOps 到达，重开 Core，调用真实 [恢复处理器](internal/api/api.go#L263)，再重开。6 个场景各通过 3 次，全部返回 200 并追加恢复操作，只有 3 个场景恢复可见。首次对照组误期望晚 1 毫秒重开后计数为 0，实得 1。[Open](internal/core/core.go#L46) 先调用 [Observe](internal/clock/hlc.go#L101)，同一测试毫秒的 Now 再递增，修正临时断言后重跑。

| 重开时删除操作的墙钟相对测试时间 | 删除计数 | 首次恢复计数 | [按字段合并](internal/store/store.go#L32)及重放后的结果 |
|---|---:|---:|---|
| 同一毫秒 | 3 | 1 | 仍隐藏 |
| 比当前早 1 毫秒 | 3 | 1 | 可见 |
| 领先 60 秒 | 20 | 22 | 可见 |
| 领先 60 秒 | 4,294,967,295 | 1 | 仍隐藏 |
| 领先 60 秒 | 4,294,967,294 | 0 | 仍隐藏 |
| 领先 60 秒 | 4,294,967,293 | 4,294,967,295 | 可见 |

**待核对记录与候选版本的调查**

- **现状。** [CLI 与 TUI 共用的客户端](internal/apiclient/client.go#L80) 只发送本次请求，[Web](internal/api/web/app.js#L17) 用 localStorage 存偏好和当前清单，普通清单和待办尚无可跨端找回的提交记录。[实例锁](internal/proc/replica.go#L56) 每次启动重新生成实例标识。[默认副本](internal/config/config.go#L30) 在用户配置目录下，[彻底卸载](internal/proc/remove.go#L145) 会移走整个选定目录。组内申请和迁移的专用恢复流程不覆盖普通写入。
- **Web 实测。** Playwright CLI、Chromium 161.0.8219.4，隔离浏览器加载当前 index.html、app.js，拦截全部网络请求。两轮各 12 个断言通过。模拟 POST 断连后输入暂时恢复，刷新即丢失。模拟存储写入抛错仍能发 POST，请求只有标题与清单 ID。另用合成键验证同一浏览器同源换实例路径仍可读，换端口后 localStorage 与 IndexedDB 均读不到旧键。两个页面按旧值分别写 localStorage 可丢更新，IndexedDB 同一对象存储的写事务可串行递增，主动中止后保留旧值。未验证浏览器强制退出或真实断电。
- **本机独立模型。** Python 每轮用两个子进程同时读同一旧值再写不同项。仅同步文件并原子替换时 12/12 丢一项，锁内重读、合并再替换时 0/12 丢失。另对拒绝、成功、结束各枚举 3 种旧查询与清理顺序。仅比较版本且允许重新创建已清理项时，分别有 2、1、1 种把已处理事项重新显示为待核对。仅更新仍匹配的待核对项并检查可信结果时均为 0。未测试正式跨平台锁。
- **版本选择。** 对 [更新器](https://github.com/Tao31415/tsdo/blob/f1159d92a1a966e49c6cc3466f90d121c75aa6b3/internal/update/update.go#L56) 和安装脚本做离线模拟。临时 Go 覆盖层用 `go test -overlay=<临时配置> -v -count=1` 分别测 `./internal/update`、`./test/release_test.go`，4 项已有测试及 17 个合成场景通过。另用模拟 curl 在下载前截停 5 条安装路径。未传版本时更新器查 latest，显式 `--version latest` 则查名为 latest 的标签。[安装脚本](install.sh#L62) 将二者都视为默认，命令行覆盖 TSDO_VERSION。模拟 latest 错指较新的 RC 时更新器会接受。同版本 RC 可升正式版，正式版退回同版本 RC 需强制。`rc.2 → rc.10` 判为升序，`rc2 → rc10` 判为降序。
- **旧版对照。** 从本地 `v0.1.4` 标签提取更新器包的两个非 Windows 源文件，另对当前包仅叠加测试。`go test -race -json -count=3 -run '^TestR23Pinned$'` 分别在旧包和当前包执行，7 组与 6 组各三次通过。内存替代 HTTP 传输，仅执行 CheckOnly。只提供 full 资产时，旧 full 找到 `v0.2.0-rc.1`，旧 lite 报缺少资产。指定标签与返回标签不符、草稿、预发布标记与版本不符均未被两版拦下。[工作流](https://github.com/Tao31415/tsdo/blob/f1159d92a1a966e49c6cc3466f90d121c75aa6b3/.github/workflows/release.yml#L111-L112) 目前标签推送产生草稿，预发布标志仅取手动输入。[Makefile](Makefile#L3) 默认内嵌版本不带 v。没有运行完整旧程序升级，Q46 仍待验。
- **本次现有回归。** 下列命令在无覆盖层的工作树执行两次，第二次直接提取本节命令复跑。每次均通过 9 包、27 项及 2 个子测试，无跳过。另通过 `node --check internal/api/web/app.js`、`git diff --check`。已核对五节结构、决定原文、题号及 48 处本地链接。临时实验已清理。未做全仓、真机网络、跨平台升级或正式候选验收。

```sh
GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local go test -race -count=1 -json -p 1 -timeout=170s \
  -run '^(TestLocalMutateAndReplay|TestReceiveOpsWithGap|TestConflictConverges|TestConflictRejectsWholeBatch|TestOriginsPreservePerOperationSnapshotsAndCursor|TestOriginHistoryLocalOnly|TestPrefixesAcrossRestart|TestFieldLevelLWW|TestConvergence|TestIdempotentApply|TestListsDeterministicOrder|TestTodoOrderOnEqualTimestamps|TestNormalizeDueUTC|TestListSwitchKeys|TestViewFitsTerminal|TestOriginsPanelFitsTerminal|TestOriginsCLIShowsPerOperationSource|TestTailcatSyncAndRestart|TestTailcatRejoin|TestNowMonotonic|TestNowConcurrentUnique|TestObserveAdvancesPastRemote|TestObserveNeverGoesBackwards|TestCompare|TestAssetName|TestInstallerHelpIsSingleRelease|TestInstallerRejectsLegacyLite)$' \
  ./internal/api ./internal/core ./internal/store ./internal/opstore ./internal/tui ./cmd ./internal/clock ./internal/update ./test
```

### 第二十二轮设计验证（2027-01-01，macOS arm64、Go 1.27.5、Node 26.15.0）

以下回查自本项目“继续开发”会话中第二十二轮提问前的命令、实验结果及答复。只用了合成数据、隔离临时目录和本机回环。Go 使用 `GOPROXY=off GOFLAGS=-mod=readonly`。临时覆盖层和模型已清理，测试名用于定位历史实验，不能直接在仓库原样运行。通过包括成功复现现有问题。

- **拒绝与矛盾证据（Q279–Q284）**　独立模型共 252 个样本。132 个控制日志变体中，仅核对正版本漏掉 32 个异常，按提交分组核对漏掉 59 个。96 对证据中，把请求摘要也算进互斥键会漏掉 16 对冲突。24 种已知 pending 的组合中仅 2 种可受控恢复，分别是补原行和只补核验依据，其余 22 种保持保护。计数只针对该样本集。现有 [业务加载器](internal/opstore/log.go#L50) 会跳过部分异常行并排序，[业务前缀](internal/opstore/prefix.go#L16) 不能证明控制日志原始顺序。模型未验证真实断电，也不能发现所有材料一起回退。
- **分页（Q285–Q288）**　真实 Store 加临时分页模型，`go test -overlay=<临时配置> -race -count=3 -timeout=60s -run '^TestR22DeletedPage' -v ./internal/store`，3 项各通过三次。页尾项恢复会使偏移量漏读。未读项 D 在同毫秒恢复后重删，计数从 10 到 12 时显示内容和顺序不变，删除依据已变。提高到 31 时 ABCD 变成 ADBC，首项、页尾 B 的键及总数都没变，沿旧键只读到 C，漏了 D。测试未实现已删除列表 API。
- **路由和界面（Q288–Q290）**　`go test -race -count=3 -p 1 -timeout=100s -json -overlay=<临时配置> -run '^TestR22' ./internal/api ./internal/tui`。API 28 个、TUI 4 个子场景各通过三次。首次临时测试编译报 `"net/http" imported and not used`，移除临时导入后通过。在本机路由临时加 3 个 GET 占位处理器，裸 GET/HEAD 也可命中，错误实例返回 412。正式新增接口须像 `/origins` 一样单独限制裸路径。TUI 分两次读时可把恢复后的待办放在已删除清单下，迟到的旧数据也能覆盖新数据。Node 运行 Web 原函数配合模拟请求，6 种加载顺序和清单变化组合、4 种错误响应通过断言。相同正文的 400、409、503 在现有错误展示中无法区分，412 单独处理。
- **一致读取和原清单迟到（Q289、Q292）**　`go test -race -count=3 -json -p 1 -timeout=90s -overlay=<临时配置> -run '^TestR22' ./internal/core` 的 HistoryOrder、SnapshotBoundary 共 6 个子场景各三次通过。在 [Core.Snapshot](internal/core/core.go#L354) 读取实体与向量之间插入恢复或清单删除，会拿到旧行和新向量。原清单分别于建目标前、移动前、移动后到达，操作时的前提不同，重启后的分来源日志、逻辑前缀及可见清单却可以完全一致。
- **续办资格与结果（Q291–Q293）**　`go test -overlay=<临时配置> -race -count=3 -timeout=60s -run '^TestR22(InterruptedResume|ReceiptVsProjection)$' -v ./internal/store`。23 组变化、10 对执行历史各三次，共 99 个子测试通过。仅凭隐藏、目标 ID 和清单可用性误放 11 组，比较全部字段值仍漏 7 组，仅核对待办完整版本仍漏 3 组目标清单变化。10 对中有 2 对本机是否执行过恢复不同，外部恢复或重删后实体值与字段时钟却完全相同。此处用真实逐字段合并和独立资格模型，未实现正式计划或回执。
- **已有回归**　`go test -race -count=1 -json -p 1 -timeout=170s -run '<选定用例>' ./internal/api ./internal/core ./internal/store ./internal/opstore ./internal/tui ./cmd`，6 包 19 项及 2 个子测试通过。选定项为第二十一轮最后的 16 项加 TestOriginsCLIShowsPerOperationSource、TestTailcatSyncAndRestart、TestTailcatRejoin。`node --check internal/api/web/app.js`、`git diff --check` 通过。工作树 48 项及其中 45 个现存文件与当轮运行前一致。**S50 仍待验。**

### 第二十一轮设计验证（2027-01-01，macOS arm64、Go 1.27.5、Node 26.15.0）

仅使用隔离临时目录、合成数据和本机回环。临时文件均已清理。Go 设置 `GOPROXY=off GOFLAGS=-mod=readonly`。临时覆盖层与模型不入仓，以下测试名用于说明覆盖范围，仓库原样没有这些测试。通过表示观察结果符合断言，包含对现有问题的复现。

- **请求与查询**　`go test -overlay=<临时配置> -race -json -count=3 -p 1 -timeout=120s -run '^(TestRound21.*|TestLocalMutateAndReplay|TestReceiveOpsWithGap|TestConflictConverges|TestConflictRejectsWholeBatch|TestOriginsPreservePerOperationSnapshotsAndCursor|TestOriginHistoryLocalOnly|TestPrefixesAcrossRestart|TestFieldLevelLWW|TestConvergence|TestIdempotentApply|TestListsDeterministicOrder|TestTodoOrderOnEqualTimestamps|TestNormalizeDueUTC)$' ./cmd ./internal/api ./internal/core ./internal/store ./internal/opstore`。Late、Read、Legacy、Assignment、CrossOrigin、WinningDeletion 六组共 56 个子场景及 13 项已有测试各通过三次。临时读方法只在锁内复制含删除标志的合成实体。首次分段编译有未使用导入，补齐实验后已解决。
- **迟到**　用请求体读取屏障暂停同一内容的一份创建请求。另一份因目标清单缺失返回 400，没有写入。同步收到该清单后，释放迟到请求得到 201，重启仍有一条待办。先删再建同名不同 ID 不会满足原 ID。PATCH 在存在性检查后暂停，期间删除再释放，返回 200 和 `todo:null`，新标题已写入隐藏实体。当前 API 尚无拟议的提交绑定和 `409 target_changed`。
- **独立顺序模型**　以原拟新建的清单在首次检查时已有匹配项、随后匹配项消失为例。枚举冲突响应送达、用户随后结束、匹配消失、两份旧实例请求、一次重启，结束须晚于响应。360 种顺序下，等待客户端结束、实例内记拒绝、持久记拒绝分别有 66、0、0 种发生迟到写入。另加一份重启后改投新实例的同 ID 重放，1,260 种顺序分别为 416、336、0。模拟重放用于检验服务端，不授权客户端自动重发。另核对 6 种先后受理与 18 种读响应顺序。次数不是发生概率。
- **独立中断模型**　Python 子进程依次发布拒绝意图、追加控制记录、发布核验结果。在写入、同步、替换等位置暂停后强制终止，各 17 个中断点。先回冲突的模型在模拟已回复后仍有 4 个点没有任何正式阻止依据。核验完成才回复的模型中，回复后两个点都有完整依据。部分行仍须保护。仅模拟进程中断，未测试硬件断电。
- **已删除实体**　普通查询、`include_done=1`、未实现的 `include_deleted=1` 和 SSE 初始快照均不显示已删除项。现有 GET 详情路径返回 302 至 `/web/`。来源页仅给元数据，22 次后续编辑使删除落在第二页。跨类型同 ID、同毫秒、同一完整时钟的异常记录和删除期间编辑都能使“最后一条来源”不足以判定删除。旧记录缺 HLC 节点且与别处恢复同毫秒、同计数时，本地回放与转发后物化的删除状态可不同，逻辑前缀仍相同。Q28 要求的统一内存补全仍须实现。
- **归属与移动**　清单删除、原 ID 清单迟到不改变待办字段版本。全局和按旧 ID 过滤仍能查到未删除待办，原归属不会转到同名新清单。当前 PATCH 显式传空字符串或 null 可创建 Inbox 却留下空引用。直接 PATCH 已删除待办返回 404。恢复请求体附带目标清单仍返回 200 并保留旧引用。
- **合并与顺序**　另以 `go test -overlay=<临时配置> -race -json -count=3 -timeout=90s -run '^(TestR21Merge.*|TestConvergence|TestIdempotentApply|TestFieldLevelLWW|TestListsDeterministicOrder|TestTodoOrderOnEqualTimestamps)$' ./internal/store` 跑 103 个临时叶场景（含 88 个交错与重放）及 5 项原测试各三次。Store 中 `todo.restore` 忽略附带清单，先恢复会先暴露失效归属。直接构造双字段 `todo.update` 虽能一起写入，远端合并仍可只胜出一项，且没有独立恢复操作。Core 同来源先到的第二步会等第一步。跨来源先收到移动、尚无创建和删除历史时，当前实现可显示空标题，补齐后收敛。
- **双副本**　`go test -overlay=<临时配置> -race -json -count=3 -p 1 -timeout=180s -run '^TestRound21PairRecovery$' ./cmd` 三次通过。A 完成待办后删除待办与清单，再建同名清单，与 B 配对。停 B 后直接用 Core 模拟内部移动，重启 B，双方收到移动仍隐藏。再次重启 B 后经现有 API 恢复，两端均指向新 ID，保留完成状态、正文和独立移动、恢复来源，停服重开后字段时钟一致。此实验未实现提交协议或公开移动入口。另跑 `go test -race -json -count=1 -p 1 -timeout=150s -run '^(TestTailcatSyncAndRestart|TestTailcatRejoin|TestOriginsCLIShowsPerOperationSource)$' ./cmd`，3 项及 2 个子测试通过。
- **界面**　TUI 临时覆盖层 `go test -overlay=<临时配置> -count=1 -run '^TestViewProbeSynthetic$' -v ./internal/tui` 两次各 7 组，内存拦截 9 次写请求。离线 Playwright 加模拟 API 两次各 9 组、57 个断言、23 次模拟写。无清单时两端都能显示未归属项，出现正常清单后可被隐藏。Web 隐藏行仍可被快捷键修改或删除，两次同 ID 删除的旧撤销按钮可清除新记录。TUI 旧编辑与删除确认可向已隐藏的原 ID 提交。仅验证前端发出的请求。
- 移除覆盖层参数后，`go test -race -json -count=1 -p 1 -timeout=120s -run <上列 13 项加 TestListSwitchKeys、TestViewFitsTerminal、TestOriginsPanelFitsTerminal> ./internal/api ./internal/core ./internal/store ./internal/opstore ./internal/tui`，16 项通过。`node --check internal/api/web/app.js`、`git diff --check` 通过。本轮未进行全仓、跨平台、正式升级或真机网络验收。没有更改验收状态。

### 第十八至二十轮设计验证（2026-12-31 至 2027-01-01，macOS arm64、Go 1.27.5、Node 26.15.0）

使用 `GOPROXY=off GOFLAGS=-mod=readonly` 和合成数据，Go 临时覆盖层命令采用 `go test -overlay=<临时配置> -race -json -count=3 -timeout=<时限> -run '<选定测试>' <包>`。覆盖层已删除，以下临时测试名不能直接在仓库运行。通过代表观察与断言一致，包含对已有错误行为的复现，不代表修复完成或 S50 通过。

- 第十八轮 `TestR18ListResolution`，60s，`./internal/api ./internal/core ./internal/store`。临时副本选中 Inbox，接收另一个来源清单后重开，检查原字段版本和实际创建目标。新增排序靠前的同名或大小写变体时按默认名称改投新清单，靠后、无关清单、显式原 ID 时仍为原目标。5 种场景及 4 项已有测试各 3 次通过，未重做下方前缀实验。
- 第十九轮 `TestR19Draft`，80s，`./internal/tui ./internal/api ./internal/store ./cmd`，6 种 TUI 刷新场景与 8 项已有测试各 3 次。TUI 行号重排后可能改投。Node 加载 `app.js` 的 load、onsubmit、startEdit 等原函数配合模拟 DOM，7 种场景各 3 次，Web 原清单丢失会改选首项，未修改失焦 21 次均发 PATCH。另跑 `TestR19OldDraft`，60s，`./internal/api`，4 种场景各 3 次。未变标题仍追加，旧编辑覆盖新标题，其他完成状态保留，已删除目标返回 404。没有进行真机浏览器验收。
- 第十九轮 Python 独立文件模型在隔离目录强制终止子进程。逐项发布 48 个中断点中 30 个只留下部分正式材料，整体发布 42 个中断点均未出现部分正式材料。6 组旧身份恢复对照，27 组再次追加中全部保留旧前缀、18 组本机分界不变。另有 24 组简化计划状态示例。
- 第二十轮 `TestR20Restore`、`TestR20VisibleVersion`，120s，`./internal/api ./internal/core ./internal/store ./internal/opstore`，9 种恢复、5 种字段版本及 14 项已有测试各 3 次。当前 API 恢复不存在的 ID、ID 前缀、仅有删除记录的目标都返回 200 并生成空白待办。恢复仍可见或已恢复的待办会多写操作，清单已删仍保留原 list_id。标题同值重写、改后改回、删除恢复、完成后取消、同名重写清单的查询 JSON 均可完全相同，而 FieldHLC 已改变。
- 第二十轮独立文件模型在 4 类历史下每类 26 个中断点，共 104 个。按 Q246 **拟议**顺序观察到 6 种组合，其余 10 种无法由该顺序解释。恢复原件能重现 sealed 与旧身份并存。3 种零步骤结束历史中有 2 种曾经受理。没有模拟硬件断电。
- `node --check internal/api/web/app.js`、`git diff --check` 通过。无未解决的实验命令错误。上述产品缺陷仍待实现阶段处理。未做本轮全仓、跨平台或真机升级验收，未发布。

### 前会话设计验证（2026-12-31，macOS arm64，Go 1.27.5）

使用 `GOPROXY=off GOFLAGS=-mod=readonly`，只用临时合成目录。下列测试通过表示复现预期观察或模型满足断言，不能据此勾选 S50。

- 第十六轮定向竞态测试 17 项及 17 个子测试通过。HTTP 迟到创建产生两条待办，旧编辑覆盖新标题，旧实例路由返回 412。重试交错模型每种策略 18,816 个场景，只有持久版本在所测交错中未复用旧确认。结束依据损坏的 12 对现场无法区分。重试模型 60 个进程中断点。多进程锁模型首次读管道等不到 EOF，改为逐行读取后 12 种场景通过，旧辅助进程已清理。
- 第十七轮定向竞态测试 21 项及 17 个子测试通过。临时 Go 覆盖层 `TestR17StepBoundary` 五种场景、`TestR17Open` 六种场景各跑三次。删除后重建同名 Inbox，原请求仍返回 201 且指向已删除清单。仅合成准备标记不能阻止当前 Core 写入。控制结果、格式切换各 48 个进程中断点。格式模型检查 320 次缺失或改动。模型未覆盖真实断电。
- 第十八轮预检实际执行 `go test -count=1 -json -race -p 1 -timeout=120s -run '^(TestLocalMutateAndReplay|TestOriginMetadataKeepsLegacyFieldsAndSeparatesTunnelAddresses|TestReceiveOpsWithGap|TestConflictConverges|TestRejectBadNodeAndSkew|TestConflictRejectsWholeBatch|TestOriginsPreservePerOperationSnapshotsAndCursor|TestOriginHistoryLocalOnly|TestPrefixesAcrossRestart|TestReplicaPortReuse|TestUnverifiedPort|TestStopRequiresConfirmedExit|TestUninstallDirectoryChecks|TestUninstallReplacedDirectory|TestUninstallReplacedService|TestFieldLevelLWW|TestIdempotentApply|TestListsDeterministicOrder|TestTodoOrderOnEqualTimestamps|TestNormalizeDueUTC)$' ./internal/core ./internal/api ./internal/opstore ./internal/store ./cmd`，5 个包 20 项、17 个子测试通过，无失败或跳过。
- 临时覆盖层 `go test -overlay=<临时配置> -race -count=3 -json -timeout=50s -run '^TestR18Prefix$' ./internal/core`，6 种场景各 3 次通过断言。复现方法为写入两条本机操作，保存原文件字节和序号 2 的逻辑摘要，追加第 3 条，分别只追加、调换前两行、加空白、等长更改业务内容、插入损坏行、增加未知的合成本机回执字段，再重开 Core。六组向量均到 3。逻辑摘要仅业务内容更改时不同，损坏行另有告警，原始字节前缀仅纯追加组相同。**不要将逻辑前缀一致视为文件未重写或已授权的证据。** 字节前缀一致也只能证明当前可见前缀相等。
- 写交接前 `git diff --check` 通过，工作树状态和 45 个现存变更文件逐一核对一致。当前无未处理的测试报错。未实装候选协议、未做本轮跨平台或真实断电验收，S30、S39 的真机缺口仍见第 1 节。

### 2026-12-31 接手后预检与回归

- 按本文件接手步骤核对工作树，当前仍为 `test/t03-group-boundaries`，基线提交仍为 `f1159d9`。保留 26 个已跟踪文件修改、`cmd/s15_remote_test.go` 删除和 9 个新增文件。没有提交、推送、PR 或发布动作。
- 用用户指定的 fish `ssh-fedora44` 入口做脱敏预检。对端为 Linux x86_64，`pasta`、`iptables`、`ip6tables`、`awk`、`sha256sum` 和 `ip` 均可用。Mac 默认 Wi-Fi 与 Fedora WSL 活动接口处于不同私有网段，后者是虚拟以太网端点。控制通道可达，但这不能证明同一 Wi-Fi 接入点隔离组播。`TSDO_S30_SSH`、`TSDO_S39_SSH` 及接口变量未预设，两端传输调试覆盖均未启用。
- 因没有满足同一接入点隔离和同网段组播的真机条件，本轮没有运行 `isolated` 或 `outage`，也没有把它们标为通过。此前 `separate`、`direct`、`direct-relay` 的已脱敏证据保持不变。
- 接手后 `git diff --check` 通过。`go test -race -tags 's15 s30 s39 s49' -count=1 -timeout=480s -run '^Test(S15|S30|S39)' ./cmd ./internal/netx` 通过（`cmd` 44.9 秒，`internal/netx` 1.95 秒）。`make check` 通过，包含普通与 `lite` vet、全仓普通测试和两种构建。`go test -race -tags s39switch -count=1 -timeout=720s -run '^TestS39Switch$' ./test` 通过（58.96 秒）。没有发现新的本机失败或临时仓库产物。

### 本轮 Mac 与 Fedora 44 WSL

- 工作树基于 `f1159d9`，Go 1.27.5，Tailcat v0.8.0。实跑 macOS arm64 与 Linux amd64 测试程序。[S30 步骤与证据](.scratch/tailcat/issues/07-nearby-pairing.md#fedora-异网回退)使用 `-test.run '^TestS30$' -test.v -test.timeout=300s -s30-mode separate`，23.79 秒通过。两次成功空扫描，指定拒绝原因，私密邀请后每端两份清单、两条待办与四条连续操作。C 未改变。
- [S39 步骤与证据](.scratch/tailcat/issues/10-reconnect.md#fedora-跨网切换)使用 `-test.run '^TestS39$' -test.v -test.timeout=900s -s39-mode direct`，15.98 秒通过。再按[复现网络条件](.scratch/tailcat/issues/10-reconnect.md#复现网络条件)使用 `-s39-mode direct-relay` 三轮，分别 20.44、20.19、20.21 秒。实际丢弃 42、45、42 个出站 UDP 包，7.256、8.163、6.957 秒后两端中继路径均可写。每端最终两份清单、六条待办、两个来源各六条连续操作。初验用临时脚本，后两轮用工作树脚本。每轮均保留后台与配对，退出后逐一确认当次临时目录已清理。
- 三个临时 overlay 反例修正前均误通过。修正后分别拒绝错误的未发现窗口响应、计时前已收敛和写入中途短暂换路，后两者为 `unexpected contact during outage`、`sync path interrupted during writes`。S30 对端原报 `test peer did not complete withdrawal and fresh browse`，已改为 `unobserved window did not return HTTP 409 nearby_closed` 并验证。最初怀疑的上传目录前缀不符经源文件、生命周期和实际上传确认不存在。首次交互式环境查询退出 127，使用显式 POSIX shell 后系统核对成功。
- `go test -race -tags 's15 s30 s39 s49' -count=2 -timeout=480s -run '^Test(S15|S30|S39)' ./cmd ./internal/netx` 最终通过 66 项，`-tags 'lite s15 s30 s39 s49'` 无竞态一轮 33 项。指定回环直连、仅中继各三轮竞态与各一轮 lite 通过。另以 `go test -tags s39switch -count=3 -timeout=720s -run '^TestS39Switch$' ./test` 通过三轮。两套含 `s39switch` 的扩展标签 vet、`go mod verify`、格式与差异检查通过。本轮只动带标签的验收工具和文档，未重跑下方历史的四套全仓测试。无未解决的本轮测试失败。

### 2026-12-31 续验结果

- macOS arm64，Go 1.27.5，Tailcat v0.8.0，基线 `f1159d9`。仅合成数据和隔离目录。见 [S30 复现](.scratch/tailcat/issues/07-nearby-pairing.md#回环扫描串扰)和 [S39 命令](.scratch/tailcat/issues/10-reconnect.md#本机复现)、[S39 本轮数据](.scratch/tailcat/issues/10-reconnect.md#2026-12-31-指定路径与切换复验)。
- S30 单独 8 项通过，联合竞态首次 `TestS30/isolated` 在原 `s30_test.go:199` 失败。重现 `browse failed=false, expected 1 test windows, got 2`。两份同时运行分别看到 3、2 个窗口，隔离端口后均通过。临时对照篡改预期来源被 `original operation history changed` 拒绝。
- S39 新增模式前报 `unknown S39 mode` 和 `valid setup refused`。实现后 11 个配置反例通过。指定直连、中继各 full 竞态 3 轮、lite 普通 1 轮。计数固定为零的反例被 `test DERP did not forward packets during writes` 拒绝。`go test -tags s39switch -count=3 -timeout=720s -v -run '^TestS39Switch$' ./test` 三轮均通过，内部均启用竞态检测，中继阶段转发包数分别为 20、24、24。每端最终 2 份清单、8 条待办、2 个来源各 8 条连续操作。只证明受控回环。
- `go test -race -tags 's15 s30 s39 s49' -count=2 -timeout=480s -run '^Test(S15|S30|S39)' ./cmd ./internal/netx` 通过 58 项，lite 普通一轮通过 29 项。历史 TestTailcatMigrationRecheck 在 lite 竞态下单独 12 轮 84 项通过，原失败原因仍未确认。全仓 full、lite、full 竞态、lite 竞态串行各 13 包 428 项通过，另 9 包无测试。`make check`、两套附加标签 vet、模块、格式、JS、文档链接、命令语法及差异检查通过。Linux、Windows amd64 两套附加标签的 cmd 和 netx 测试程序仅交叉编译。当前没有未处理的本机测试失败。

### 前轮 S30 和 S39

- [步骤与本次结果](.scratch/tailcat/issues/10-reconnect.md#2026-12-31-本轮复验结果)。2026-12-31，macOS arm64、Go 1.27.5、Tailcat v0.8.0。仅本机隔离目录和合成数据。初版测试先报 `undefined: s39Sample`，补实现后通过。测试初编报 `"maps" imported and not used`，已移除。初版五轮 S39 竞态通过。补充新鲜流量、身份和合成来源检查后，最终 `go test -race -tags s39 -count=3 -timeout=420s -run '^TestS39' ./cmd ./internal/netx` 共 42 项通过，恢复耗时 1.083、2.203、2.071 秒。回环中两端同步服务均观察到收发增长，最终各两份清单、六条待办和十二条连续操作。回环路径采样不能证明真机结果。
- S15/S30/S39 联合 full 竞态、lite 普通各通过 28 项。Linux 和 Windows amd64 的 cmd、netx 两套标签只交叉编译。校验平台与场景匹配、空输入和配置错误拒绝、临时测试程序四种退出清理。初次空网卡预检的临时断言仍匹配旧提示，更新断言后通过。未执行双机命令或修改系统网络。
- 四套全仓测试按顺序执行。full、lite、full 竞态分别耗时 166.7、188.9、271.4 秒，各 13 包 428 项通过。**首次 lite 竞态失败**，`FAIL tsdo/internal/netx`，`TestTailcatMigrationRecheck` 和一个子用例失败，12 包 426 项通过。首次过滤器未保留子用例名和原始断言。未调整迁移逻辑或时限。单独 `go test -race -tags lite -count=10 -timeout=600s -run '^TestTailcatMigrationRecheck$' ./internal/netx` 通过 70 项，六个子用例各 10 次均通过。完整 `go test -race -tags lite -count=1 -timeout=600s ./...` 复跑 351.5 秒通过 13 包 428 项，另 9 包无测试。首次失败未复现，原因未确认。若再现，保留子用例名、失败行和脱敏类别。
- `make check`、扩展标签 vet、模块、格式、JS、文档链接、命令语法和差异检查通过。验收表 53 条状态不变。未提交、推送或发版。

### T03 前轮

- [合并后 main CI](https://github.com/Tao31415/tsdo/actions/runs/52916749373) 通过。下列结果是新分支的本地测试。
- [复现命令及证据](.scratch/tailcat/issues/03-ordinary-invitation.md#三端与复现)。修改前中英文 CLI 报 `end did not explain the required transfer`，TUI 报 `offline roster needs transfer guidance without exit controls`。修正三端提示。TUI 初版断言把边框和颜色码当成文案，已修正。定向 `go test -race -count=3` 通过 93 项测试及子测试。Chromium 两种语言的三副本回环联测通过，临时覆盖层不入仓。
- `go test -count=1 -timeout=480s ./...` 与 lite 变体、`go test -race -count=1 -timeout=600s ./...` 与 lite 变体串行通过，每套 13 个测试包、428 项测试及子测试，另 9 个包无测试。`make check`、两套附加标签 vet、模块校验、格式、JS、链接和差异检查通过。没有未解决的本机测试失败。

### T10 历史记录

- [复现命令](.scratch/tailcat/issues/10-reconnect.md#复现命令)和[实测证据](.scratch/tailcat/issues/10-reconnect.md#本次验证结果)。先复现 `unexpected retry seconds [0 1 2 3 4 5 6 7 8]`、`got 76 simultaneous requests, want 4` 和 `original sender failed to reconnect to a restarted listener`。新测试观测变量最初报告 `WARNING: DATA RACE`，已加锁。调度竞态 20 轮通过。独立单向和中继恢复各三轮竞态通过。
- S39 双端重启、拒绝 DERP、各自浏览第三方窗口并离线新增修改、恢复后自动合并。单向复验排除重启端主动回拨。S49 按 4 → 6 → 8 → 10 台分批交换，最终每个目录独自重开，第 10 版名单、10 个连续来源各 5 条操作、10 个清单、20 条待办和逐条历史完全一致。独立十副本观测连接复用、峰值 4、离线退避和在线写入。

- 快速连续增员首批三轮竞态的第二轮在断网前报 `ordinary join failed … context deadline exceeded`。根因未确认。仅调整 `s49` 验收流程，逐次核对上一版名单和全部历史已到齐，失败日志只保留类别。未自动重试、未放宽凭据或请求时限。S49 两项最终通过 5 轮 full 竞态与 2 轮 lite，另用临时 Go overlay 恢复快速连续增员，两项各 5 轮竞态通过，未再复现。覆盖层已清理。首次超时不能据此判定已修复。
- 四套全仓串行通过 13 个测试包，另有 9 个包无测试，full、lite、full 竞态、lite 竞态耗时 159、162、178、189 秒。S15、S30 两套本机双进程、`make check`、两套扩展标签 vet、模块、格式、JS、链接与差异检查均通过。三平台双版本共六个临时产物校验通过，Linux 和 Windows 的 cmd、netx 两种扩展标签测试程序只交叉编译。未部署、未改网络、未提交。

### T22 历史记录

- [S51–S53 复现步骤、原始失败与结果](.scratch/tailcat/issues/22-safe-uninstall.md#本次验证结果)。基线复现普通成员误拒、缺损失提示、管理端被停服和确认期间目录替换误删。仅使用临时合成副本。另复现 `handoff phase not reached offered`，仅关闭空闲 HTTP 连接无效。修复后验证真实回环、正确和不匹配的接任记录，双方保留目录后原申请续办、错端口和实际 5 秒停服超时。三包定向竞态三轮通过。
- 临时构建六个产物并逐一核对 SHA-256。macOS arm64 的两种程序实跑 version、卸载帮助和六个隔离卸载场景。Linux amd64、Windows amd64 的程序与 cmd、internal/netx 测试仅交叉编译。未执行远端部署或系统网络配置。
- 全仓 full、lite、full 竞态、lite 竞态串行各通过 13 个测试包，另有 9 个包无测试，分别耗时 147、156、175、179 秒。两套 S15、S30 本机双进程测试通过。补充的确认期间身份变化、缺件与冲突用例另跑三轮竞态通过。`make check`、两套额外标签 vet、模块、格式、JS、文档本地链接、差异检查均通过。没有待处理的本机测试失败。临时诊断和构建产物已清理，工作树未提交。

### T20 历史记录

- [T20 验收记录](.scratch/tailcat/issues/20-migration-recovery.md#本次验证结果)含原样失败和复现命令。先复现 `could not finish the original application after restart`、`offline cancellation lost ability to verify again` 和 `replacement offered while original result is retained`。修复后三包定向竞态三轮通过。真实 Tailcat 回环及中英文 CLI、60×18 伪终端、Chromium 双页面通过。初次终端驱动退出超时，已核实并停止其测试后台，用新目录复测通过。孤立临时目录内按约束只保留服务锁。不需要手工清除锁。
- T20 最终 full、lite、full 竞态和 lite 竞态各 13 个测试包通过，另有 9 个包无测试。S15/S30 两套本机标签、`make check`、vet、模块、格式、JS、文档链接、差异检查和临时三平台六产物校验均通过。复现命令见[复现与全仓结果](.scratch/tailcat/issues/20-migration-recovery.md#复现与全仓结果)。本机验证不代替跨网切换、接入点隔离或 Linux、Windows 实机。

### T17–T19、T21 历史记录

- macOS arm64、Go 1.27.5、Tailcat v0.8.0，使用 `GOPROXY=off GOFLAGS=-mod=readonly`。T17、T18 历史验证见 [T17](.scratch/tailcat/issues/17-rebuild.md#本次验证结果) 和 [T18](.scratch/tailcat/issues/18-previous-group.md#本次验证结果)。
- T19 首次双机验证曾报 `test peer did not complete private verification`。本轮临时覆盖层两次确认 B 监听仍在，已收到 Tailcat 握手，HTTP 申请未到，C 拨号超时。原配置延迟入场通过一次，立即入场延长连接等待通过两次。本机新回归先报 `verification did not bind the same selection`，修复后通过。正式双机程序无覆盖层，编译于 T19 修复后、T21 改动前。`./local.test -test.run '^TestS15$' -test.v -test.timeout=300s -s15-remote` 三轮分别在 29.79、30.58、27.33 秒通过。S15、S16、S20 已通过。旧文件及本轮临时远端目录均已逐个确认清理，控制连接已关闭。无需再检查旧路径或重复远端部署。
- [T21 复现与证据](.scratch/tailcat/issues/21-migration-transfer.md#本次验证结果)。首轮待批和已签发均报 `successor did not inherit verification authority`。加入实现后，真实回环五个分支及组内证明竞态通过，D 可在 B 下线后独立重核迁移。夹具误用同一合成签发地址导致 `old issuer copied`，已改用不同合成地址并通过。CLI 实际转交、TUI 面板及 Web 渲染函数两种语言均通过。Web 采用 Node 与模拟 DOM，未做 T21 真机浏览器演示。
- 早期一次 lite 竞态测试编译时 T21 尚未加入实现，两个新用例失败。补入实现后单独回归和最终全仓均通过。最终工作树按 [T19 复现命令](.scratch/tailcat/issues/19-remote-migration.md#可复现验证) 串行执行。四包定向竞态 3 次通过。S15/S30 的 full 竞态和 lite 普通测试通过。全仓 `go test -count=1 -timeout=480s ./...`、`go test -tags lite -count=1 -timeout=480s ./...`、`go test -race -count=1 -timeout=600s ./...`、`go test -race -tags lite -count=1 -timeout=600s ./...` 均通过，每次覆盖 22 个包（含无测试文件的包），分别用时 132、133、162、162 秒。
- `make check`、两套 S15/S30 标签的 vet、`go mod verify`、`go mod tidy -diff`、`gofmt -l .`、`node --check internal/api/web/app.js`、`git diff --check` 均通过。指定临时 DIST 的 `make release-local` 及 `sha256sum -c checksums.txt` 通过，macOS arm64、Linux amd64、Windows amd64 各两个产物，未发布。Windows 只交叉编译，Linux 双机实测为 T19 的测试程序。临时诊断与构建产物已清理。无待处理的测试失败。

</details>

<a id="t23-prior-limits"></a>
<details>
<summary>第 5 节附录 · 早期约束与排查记录，冲突时以本次交接为准</summary>

- **本轮复核优先。** [内嵌网页](internal/api/api.go#L21)即使只改文件末尾一个字节，也须按实际构建重新绑定。区别“损坏件保留、安装已完成且无待办”和“清理标记未清、可继续仅清理”。同内容异文件属于归属冲突，不能换原件或联网绕过，不能按路径删除。以下各批“本轮”仅指当时的验证。

- **本次交接约束优先。** 受管理安装实测包含临时 macOS 程序的本地替换。准备和显式重取由测试驱动提供封闭响应，未联系线上仓库。候选 CLI 在沙箱内执行离线续办。rc.2 只是同源码夹具。临时构建与测试目录不作受验原件。正式验收仍缺独立旧版发布程序、干净受验提交与绑定的四附件、真实发布源、真实断电、Windows 等平台实机、完整访问审计及独立审阅。外部条件未变，不执行 S30 isolated 与 S39 outage 真机模式。未经另行授权，禁止任何远端操作、暂存、提交、推送、标签、PR、审批、发布或改变场景结果。

- 本轮遵守用户最新 AGENTS.md 单会话串行和 85% 交接规则（GPT 约 119 次调用、111 轮助手回复或 340K 输入令牌，任一先到即更新交接并停下）。下文旧轮次要求已失效。不得使用子代理、操作远端、提交或发布。候选进程故障与真实断电分开计证。

- **2027-01-02 结论优先。** 新连接仍在等第一个请求头时处于 StateNew。Go 1.27.5 把这类连接作为空闲连接处理的时间晚于本机 3 秒停服期限。只清理尚未开始的连接，不强关已在处理的请求，不吞超时或进程退出错误。仍须核验端口和目录锁，共用安装只停指定副本。实测仅覆盖两进程共用安装时程序运行锁的排他性，没有执行真实发布替换。交叉编译命令放在子 shell 中，避免目标平台变量污染本机程序。只用独立临时目录、回环及合成数据。全程单会话串行，遵守 78–80 轮交接规则。

- **本轮结论优先。** 旧标签只测真实处理器及旧 Core 生成历史，不能直接参加新组。旧范围响应可解码但缺少前缀证明时不得用于范围补齐。登录目录和限定网络尝试的信号检查仅覆盖所列候选路径，旧版会查询目录元数据，完整访问审计尚缺。普通与竞态全仓不包含 s50，不能将偶发停服失败销项。无真实断电或外部升级验收。临时构建与测试进程均只用一次性路径，原 dist 和日常目录不动。全部工作在单会话串行执行，严禁子代理与未授权的仓库、远端或发布操作。

- **本轮发送和恢复边界优先。** 客户端原地修正草稿的依据限于明确的本地大小错误，不能根据错误文案推断请求未发出。TestS50Send 只在隔离编译的测试发送进程内暂停，清理无法取消已标记的请求。核验头故障发生在维护恢复进程，不能当作正常写入期间断电。旧代次步骤有回执也不能推出整笔完成。原 53 条验收结论保持不变。

- **本轮三端联测优先。** 仅使用专用临时目录及本机回环。脚本要求本机已有 Playwright Core 和匹配 Chromium，不自动安装，不读取用户浏览器配置。出现端口复用须重新核对副本。清理不能取消已标记的请求。CLI/TUI 共用存储，网页按同源及浏览器配置隔离。目录和状态保护已有本机复验，未证明整批材料回退可查。三端实际操作证据与真实断电、线上来源及审批分开记录。
- **前轮 T7 边界继续适用。** 单会话串行，无子代理。新旧程序只在全新临时目录操作，不碰现有 dist 和日常安装。候选带未提交标志，不得发版。旧 CLI 适配程序仅替换 HTTP 传输，直接测试旧更新器时另用已停服断言。两者均不是正式线上发布。真正运行的旧后台为未改动的本地标签源码构建。沙箱阻止读取合成登录数据，不声称已经审计所有读尝试。原始旧版全流程、真实断电、跨系统及完整三端矩阵仍未验收。严禁预填审批、暂存、提交、推送、打标签、PR、发布或未经授权访问远端。保留下方既定边界。

- **本轮换代记录优先。** `maintenance reset-submissions` 仅在原业务历史可信、原身份已启用、active 维护独占且既有意图无法正常恢复时单独授权。中断用同一维护任务加 `--resume`。旧代次只查证，控制缺口不等于未执行。换代不能替代首次转换或越过身份和历史损坏。独立核验依据全部同时丢失或回退仍无法普遍识别。运行期取消不能撤回已发送的数据。测试仅用隔离合成副本，不在日常目录执行恢复、替换或清理。全程单会话串行。未经另行授权禁止暂存、提交、推送、PR、标签、草稿、发布、远端操作和改变场景结果。

- **本轮维护、转换及意图恢复记录优先。** 全程单会话串行，无子代理。仅临时隔离合成副本。旧进程不理解新锁，必须先由用户停止并禁用外部重启。维护 active 与转换 active 相互独立。原始凭据或完整授权缺失时不得补造、猜测或回退，整体证据一同丢失或回退仍可能无法检测。maintenance recover 修复维护主记录，maintenance recover-submissions 只按可信意图补控制依据。二者均不授权换代。手工恢复必须是可信最新原件，不能复制另一个副本、删除锁或删尾。受保护的本机界面能读已核验前缀，普通 Core.Open 仍拒绝旧格式。升级测试合成旧历史与正式旧程序验收分开。下文早期的“未实现”及候选能力描述仅指历史阶段。


- **本轮 Task 6 记录优先。** 只在临时合成副本上运行卸载、安装和更新。不要触碰日常程序、提醒或旧登录材料。旧 tsnet/ 目录按未知归属整树保留，不进入检查。未决提交的损失确认不得用普通 --yes 代答。只有本用户当前提醒存储可见，不能推断其他用户或浏览器没有记录。
- 接管已存在的可识别新程序须先暂停外部自动启动并停所有共用实例。受管理更新记录保存在程序旁的 .install 目录，运行中与启动控制分别加锁。中断不自动重装或切换来源。--resume 默认离线，匹配原件可显式 --original，原来源重取需 --refetch。普通程序和安装记录一同回退或消失不能凭空检测。现有能力仅声明 identity1、identity2、control1、history1，不能据此声称已支持未完成的格式转换。
- 源码普通构建为 dev，隔离候选默认 v0.2.0-rc.1。外置记录含未提交标记，不能将当前构建视为已验收提交。复验使用全新的临时 DIST 与同级记录，勿改原 dist。工作流仅本地语法检查，未实际运行。首次安装器依赖 Python 3 和 curl 或 wget。审批记录必须来自真实验收，禁止预填。

- **本轮 Task 4–5 记录优先。** `submissions.first` 是首次控制行的独立核验依据，不是授权转换标志。不能发现所有依据一起消失或整体回退。不得自动补造丢失的核验依据。首次写入前的旧无标记日志也不能凭空证明从未发生过回退。
- 缺口缓存和跳过摘要均不进入业务向量。跳过证据一旦被淘汰或重启丢失，不能保证识别此前仅跳过的矛盾。范围响应不能单独替代普通前缀检查。仅本机 `/sync/status` 增加延迟范围，复制消息保持原字段。接收兼容旧大响应，发送必须按完整 JSON 计量。不要修改系统时钟或用户网络。


- **Task 4 现状优先于下方历史记录。** POST /submissions 是实际提交，不做发送前服务端预登记。typed 写入口必须有提交 ID。服务端历史和客户端动作分开，业务操作同行 local_receipt 不进入 model.Op、同步、SSE 或业务逻辑前缀。意图未决时保护，普通启动不自动补行。客户端记录只存摘要与动作，绝不保存原文或路径。当前 generation 按新副本的物理目录、身份文件和创建信息派生，不能据此声称完成了授权换代或可查历史代次。整套依据回退和真实断电仍有未测范围。
- CLI/TUI 默认用用户配置目录下独立的 tsdo-reminders。独立运行测试二进制时用本次专用绝对路径指定 TSDO_REMINDER_DIR，不能接触日常存储。Web 按浏览器同源隔离。尚未验证 Windows 实际权限与多进程锁。此文件保留所有前期决策，下方 Task 1–3 的“尚未实现”均仅指其当时阶段。

- Task 3 的 `X-Tsdo-Submission-ID` 仅标记本次新请求，服务端尚无正式提交执行协议或跨重启去重。`X-Tsdo-Delete-ID`、`X-Tsdo-Undo` 是本实例快捷撤销的额外条件，普通跨副本恢复继续独立校验创建和生效删除。目录绑定使用本次打开副本的临时不透明引用，不传路径。过期或无法核实不得重发。原清单失效时仍须留待多步恢复。预览摘要只核对当次规范化字段及目标，不能据此授权续办。CLI 文件参数互斥，输入确认后只使用已读内存内容。
- 仅在当前单一会话串行执行，不派发子代理。未经另行授权不暂存、提交、推送、开 PR、打标签、发布或改变验收状态。Q1–Q346 全部保留。下方 Task 2 “还没有正式提交 ID”指当时阶段，后续正式持久语义仍然未完成。

- Task 2 本机业务请求中，既有实体用 `entity_version` 或单个匹配的 `If-Match`，新增到已有清单和移动用 `list_version`，移动另带原归属 `assignment`（active、deleted、missing、empty）。显式新建用 `new_list`，不能同时给 `list_id`。同名默认 Inbox 不静默选第一项。条件不足为 428，目标已变为 409 `target_changed`，实例变化为 412。普通查询不展开已删除项。恢复从绑定实例的 `GET /todos/{id}` 或删除响应取得删除后版本及生效操作，原清单失效时当前直接恢复会拒绝。
- Task 2 现有写接口还没有正式提交 ID。测试验证拒绝不消耗业务序号和提交版本。Q262–Q284 的有绑定持久拒绝、Q321/Q336 已受理的时钟拒绝回执、移至新清单后再恢复的多步进度和提交 ID 绑定仍需 Task 4。Task 5 另做远端超前项、缺口排空复核、分来源进度和 8 MiB 限制。不要将这些视为已由本次回归验收。

- Task 1 只交付持久层和保护入口。普通启动遇旧身份或异常历史会拒绝启动可写服务，`ReadState`、`OpenReadOnly` 和 `doctor` 用于只读核对。尚无显式转换命令、离网只读三端服务、维护恢复或业务同行回执。控制日志的 `pending` 只保留，不在普通启动时自动续写。程序仍需后续工作将受理与业务写入串联起来。
- 文件身份、截短和等价改写的比较依靠已打开文件的基准。重开时没有额外证据就不能证明整套材料回退或合法末尾整行被删除。局部持久化测试不覆盖真实断电。先前临时控制日志没有独立核验依据，不允许将其当成空记录覆盖。不要把暂未查到当成未执行。

- 当前以第 1、2 节确认至 Q346 的 T23 设计为准。后续新问题须另行取得答复。下方早期运行规则限对应历史测试场景。确认结论与现有代码实现分开核实。尤其不可调用会自动创建身份的 Core.Open 来完成只读预检，不能凭文件时间、业务向量或逻辑前缀单独认定转换授权。旧实例在身份切换前仍然可能写入。只有用户明确确认的设计可以成为下一轮前提。
- 临时实验使用隔离目录。下一会话仍按用户的 78–80 轮交接规则执行。

- 不在宿主网络或现有命名空间运行过滤命令。Fedora 脚本必须以普通用户身份通过入口启动，不直接调用内部阶段。只使用本次独占目录，不重新登录查找旧测试路径。不得记录 SSH 目标、原始输出、目录名、地址、摘要、邀请或真实身份。

- 真机两端不要启用 `TS_DEBUG_ALWAYS_USE_DERP` 或 `TS_DEBUG_NEVER_DIRECT_UDP`。本机 `s39switch` 仅用固定版本的临时依赖副本，不得将其用于真机验证。普通回环、受控中继、受控切换均不可据此勾选真机项。无须重复本轮本机步骤或更改用户网络。
- 单连接模式使用各自的 `TSDO_S30_WORKER` 或 `TSDO_S39_WORKER` 指向本地编译的 Linux amd64 测试程序，与同场景的 `_BIN` 变量互斥。测试时用 `-test.v` 查看人工确认时点。S39 默认不访问远端。服务状态的 DERP 区域可能只是备用，读到中继类别也不能替代外部仅中继条件。路径计数必须在同一连接身份上双向增长。
- 同时重启两端再恢复中继和单端重启后仅由原发送方重连是两个不同的测试。换 TCP 连接仍可能沿用已完成握手的旧客户端。只有健康检查 ready 或发现窗口不能证明隧道已连通。退避时间从请求结束起算，拨号、周期检查和等待名额另计。
- 只用隔离临时目录和合成数据。禁止对日常安装或已有目录执行卸载。禁止记录私密入口、邀请、密钥、完整连接串、认证链接或真实身份。不要删除服务锁、更改系统网络或重新清理之前的远端路径。PR #5 的合并已完成。新分支尚未获得单独的提交、推送或合并指令，不自动发布、打标签或创建外部工单。
- 沿用原申请、原签名和原成功时间。已知资格变化时停止，未获新组授权前不传待办。先持久断开并排空，再轮换地址。网络和等待操作在组锁外执行。切勿将旧组连接信息、完整旧记录或之前的兑换结果发给接任者。
- `GOPROXY=off GOFLAGS=-mod=readonly`，全仓 full、lite 普通和竞态四套串行执行。测试时观察退出码和有限错误类别，不输出原始网络错误。不要用修改系统时钟、固定等待、自动重新申请或放宽凭据有效期掩盖网络超时。遵守 78–80 轮交接规则。

</details>
