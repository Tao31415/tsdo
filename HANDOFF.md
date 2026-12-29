# tsdo 免登录同步交接 · T02 完成

## 1. 当前总目标与验收标准

**首版设计、规格和任务划分已完成。** 2026-12-29，用户确认以 `v0.1.4`（`6cb6db9`）为基线的 Tailcat 免登录同步设计、测试边界、23 项任务及直接依赖。目标是让同一用户的可信设备无需登录即可配对，离线编辑后自动补齐全部历史。53 条场景及其反例均通过才算首版验收完成。本地副本绑定、停服核验、离线启动和单设备建组已完成（T01、T02）。剩余 21 项。下一项为 T03，尚不能配对或跨设备同步。

用户选择在仓库内用 Markdown 跟踪，不对外发布。入口为[任务总表](.scratch/tailcat/README.md)、[首版规格](.scratch/tailcat/spec.md)和[场景验收记录](.scratch/tailcat/acceptance.md)。

## 2. 已完成改动清单

用户已确认 Q42–Q48、Q49–Q54、Q55–Q60、Q61–Q64 全选 A。前 41 题包含用户的非默认选择，以设计正文为准。设计阶段只改文档。工作分支为 `main`。

- `GLOSSARY.md` 现有 32 个术语，区分来源节点、原副本证明、成员身份、替换邀请、迁移核验窗口、迁移邀请、交接凭证、接任记录及两个隧道 IP。
- `docs/tailcat.md` 记录 Q1–Q64 的设计、代码边界、53 条待实现验收场景及临时联测范围。重点是指定身份替换、连续交接、直接前一组迁移、跨版本名单确认、卸载检查。正文与末尾实测表分开阅读。
- `docs/adr/0001-use-tailcat-for-all-sync.md` 统一使用 Tailcat，保留按设备及全局暂停。
- `docs/adr/0002-separate-device-discovery-from-pairing.md` 区分发现、邀请和交付已兑换结果，明确普通、替换和迁移邀请的适用范围。
- `docs/adr/0003-single-device-group-administration.md` 明确管理设备卸载前的管理权处理。
- `docs/adr/0004-eventual-revocation-with-retained-history.md` 补充跨版本确认和证据保留。
- `docs/adr/0005-transfer-or-rebuild-device-group.md` 补充接任记录、断链和可信冲突、直接前一组、迁移中断、残留登记及管理权再次转交。
- `docs/adr/0006-isolate-roster-verification-from-sync.md` 沿用前一会话的双实例决策，已核对。
- `docs/adr/0007-separate-replica-proof-from-membership.md` 新增原副本证明与成员身份分开的理由。
- `README.md`、`docs/README.zh-CN.md` 增加设计入口，保留已发布版本的使用说明。
- `docs/architecture.md`、`docs/protocol.md` 对照 `internal/api/api.go` 的 `LocalMux`、`TailnetMux`、`mux` 更正现有路由范围，对照 `internal/sync/engine.go` 的 `syncPeerAddr`、`pushOne` 更正缺口回填方式。
- `HANDOFF.md` 记录本次交接。设计文档、ADR 和仓库内任务记录随 T01、T02 一起纳入 Git。
- 续接复核已对齐 `docs/tailcat.md` 与 ADR 0002 的核对码、批准和关窗时点，补充邀请输入限制。中英文 README 明确当前版本第二台设备仍须接入同一 tailnet。`docs/architecture.md` 和 `docs/protocol.md` 对照 `Core.ReceiveOps`、`Engine.syncPeerAddr` 和 `Engine.pushOne` 修正了重复操作、乱序缓冲及回填范围的说明。
- 整体确认后，已同步更新 `docs/tailcat.md`、中英文 README、架构与协议说明中的设计状态。
- 本次给 `docs/tailcat.md` 中的验收原文补上 S01–S53 编号与链接，保留原有场景、预期结果和设计决策。
- `.scratch/tailcat/spec.md` 按 `to-spec` 的七节结构记录 53 条用户故事、实现与测试决策、范围和依据。已确认从本机 API 驱动多个独立副本，使用真实同步引擎和 Tailcat 回环，重启后检查数据与权限。三端双语、真机发现和跨网切换另行验收。
- `.scratch/tailcat/README.md` 列出 23 项任务、36 条直接依赖、共同要求和跨任务复验。`.scratch/tailcat/issues/` 下每项一个 Markdown 文件，文件路径见总表，共 95 条可勾选条件。`.scratch/tailcat/acceptance.md` 中每条场景对应一个负责结项的任务，全部待验。T02 验证单机步骤，S01、S11 由 T03 结项。

### T01 既有实现（以 T02 更新为准）

- `internal/proc/replica.go` 的 Acquire、heldID、Probe、Stop 以目录锁和每次启动的非秘密实例标识核验归属。停服须同时确认端口拒绝连接、目录锁释放。`internal/proc/proc_unix.go`、`internal/proc/proc_windows.go` 的 tryLock 分别使用 flock 和 LockFileEx。`go.mod` 将已有 x/sys v0.50.0 调为直接依赖，go.sum 未变。`.gitignore` 忽略 server.lock。
- `internal/proc/proc.go` 的 EnsureServer 在自动启动前后核验归属，不再回显日志末尾。`cmd/server.go` 的 runServer 在打开日志前持锁。`cmd/client.go` 的 ensureClient 与 `cmd/misc.go` 的 newWebCmd 使用实例地址。
- `internal/api/api.go` 的 LocalMux 仅在回环提供实例探测，旧实例及无前缀本机写请求返回 412。`internal/apiclient/client.go`、`internal/tui/stream.go` 拒绝重定向。`internal/api/web/app.js` 的 api、connect、setConnection 固定实例、保留输入并提示重开。`internal/i18n/i18n.go` 补中英文提示。
- `cmd/ops.go` 的 newInfoCmd、stopServer、newUninstallCmd 统一核验。更新器已有的 BeforeSwap 也传播停服失败。`internal/proc/remove.go` 的 checkRemovable 和 RemoveStopped 重新占用端口、检查旧独立状态并隔离待删目录。遇到未知 group.json 或 group 条目保留目录。
- `cmd/replica_test.go` 新增 TestUnverifiedPort、TestReplicaPortReuse、TestStopRequiresConfirmedExit、TestUninstallDirectoryChecks。已更新 `README.md`、`docs/README.zh-CN.md`、`docs/architecture.md`、`docs/protocol.md`、`docs/tailcat.md`，以及 `.scratch/tailcat/` 下的 README.md、spec.md、acceptance.md 和 [T01 条件与证据](.scratch/tailcat/issues/01-local-replica.md#本次验证结果)。

### T02 本次实现

- [T02 条件与证据](.scratch/tailcat/issues/02-create-group.md#本次验证结果)四项已勾选。已更新 `.scratch/tailcat/README.md`、`spec.md`、`acceptance.md`、`issues/01-local-replica.md`，中英文 README、`docs/architecture.md`、`docs/protocol.md` 和 `docs/tailcat.md`。S01、S11 仍由 T03 结项，S29、S50、S51、S53 有单机证据，所有完整场景保持待验。
- `cmd/server.go` 的 runServer 和 `internal/config/config.go` 的 EnsureDirs 只初始化本机回环服务、日志和机器信息。移除 `internal/netx/net_tsnet.go`、`net_lite.go`、`peers.go`。简化 `internal/netx/net.go` 的 Net 和 CurrentNodeInfo，`variant_full.go`、`variant_lite.go` 暂时保留旧更新器的构建名称。两种标签都不接入旧网络。整理 `go.mod`、`go.sum`，保留 T01 的 x/sys 直接依赖。尚未添加 Tailcat。
- `internal/group/group.go` 的 Store.Status、Create、End 在目录锁内串行更新。首版组状态只接受单设备名单第 1 版。独立的 Ed25519 原副本证明和成员密钥与来源节点分开。结束要确认原组 ID 和版本，签署结束记录后去掉成员密钥，保留原副本证明和曾入组状态。新建组会换组号与成员身份。
- `internal/group/record.go` 的 read、valid、write 验证格式、来源、签名和两份材料。首次先安装 `group/replica.key`，再替换 `group.json`。后续只替换组记录。缺件、记录损坏或格式未知时仍可本地编辑，不得管理或卸载删除。`internal/proc/remove.go` 的 checkRemovable 同样核验。已更新 `.gitignore`。不要打印、复制或提交运行时文件。
- `internal/api/api.go` 拆分 LocalMux 和仅测试的 SyncMux，生产服务没有对端监听。未启用同步时手动触发返回 503。`internal/api/group.go` 提供绑定实例的 GET /group、POST /group/create、POST /group/end，拒绝重复字段，SSE 的 group 事件仅提示重读。公开状态不含私密材料。同步引擎与 Core 只有注释调整。
- `internal/apiclient/client.go`、`cmd/devices.go`、`cmd/root.go`、`cmd/misc.go`、`cmd/ops.go`、`internal/i18n/i18n.go` 提供 devices、create、join 未开放提示和 end 确认，更新诊断与状态，移除 login。`internal/tui/app.go`、`internal/tui/devices.go` 在 v 键进入。`internal/api/web/index.html`、`app.js` 实现双语设备弹窗，跨窗口变更不替换待确认的目标。
- `cmd/group_test.go`、`internal/tui/devices_test.go` 覆盖真实后台和用户操作。`test/e2e_test.go` 改从本机查看来源，另查测试对端拒绝提供本机界面、组和待办直读。

## 3. 已运行验证与真实结果

### T02 工作树

- 2026-12-29，macOS arm64、Go 1.27.5。原先在旧路径不可用时复现 `tsnet: not a directory`。中间版本出现整目录丢失误认独立、重复确认字段被接受，均已复现并修复。60×18 终端英文提示换行曾使整句匹配失败，缩短提示后通过。已废弃开发中间格式，复用其临时样本时按未知组保留，使用独立新样本复测通过。
- `GOPROXY=off GOFLAGS=-mod=readonly make check`、`go test -mod=readonly -tags lite -count=1 ./...`、`go test -mod=readonly -count=1 -race ./...`、`go test -mod=readonly -race -count=5 -timeout=130s ./cmd ./internal/tui ./test`、`git diff --check` 均通过。关闭 CGO 编译 darwin/arm64、linux/amd64、windows/amd64 两种标签的程序和 cmd 测试均通过。只在 macOS 实际运行。整理依赖时首次离线缺 golden，补齐测试依赖后 `GOPROXY=off go mod tidy -diff`、`go mod verify` 均通过。
- 临时沙箱仅允许回环出站，拒绝访问旧 tsnet。full、lite 都用空日志和 v0.1.4 Core 生成的合成旧日志验证，旧日志前缀、来源、账号、删除记录与 1–6 连续序号均正确。full、lite 各 3 轮 12 进程冷启动，每轮只启动 1 个服务、建成 1 个组、拒绝 11 次重复创建，保留数据重开后组状态未变。真实伪终端和 Chromium 通过中英文查看、禁止加入、取消和确认，网页另测旧页和双窗口。详见 T02 实测。临时脚本未入库。
- 没有遗留测试失败。本项没有接入真实 Tailcat 或验收多设备权限，不能将旧引擎回环通过当作双机入组或同步通过。

### T01 当时的工作树

- 2026-12-29，macOS arm64、Go 1.27.5。基线复现 `accepted an unrelated listener with a matching origin`、`reported an unconfirmed stop as success`、`sent a side effect to an unverified listener`，修复后全部通过。
- `GOPROXY=off GOFLAGS=-mod=readonly make check`、`go test -mod=readonly -count=1 -tags lite ./...`、`go test -mod=readonly -race -count=1 ./...`、`go test -mod=readonly -count=5 -race -timeout=90s ./cmd`、`git diff --check` 通过。关闭 CGO 为 darwin/arm64、linux/amd64、windows/amd64 编译 full、lite 和 cmd 测试均成功。初次交叉编译缺 mousetrap v1.1.0，补齐缓存后离线通过。仅 macOS 实际运行。
- 临时目录实测 lite 二进制。六进程并发首次写入、双目录错端口、中英文 TUI 读取、Chromium 旧页在端口换副本后中英文拒绝提交、节点号和待办回放、保留数据、损坏组记录拒绝删除、旧独立目录删除均通过。模拟服务关停响应 200 但继续监听，实际 uninstall --yes 等待 5 秒后拒绝删除。只操作测试目录，演练脚本未入库。
- 无遗留测试失败。T01 四项条件已勾选。S29 与 S53 当前分支有证据，完整场景待 T02、T03、T09、T11、T22 复验。

### 此前的设计与规格阶段

- macOS arm64，Go 1.27.5。`make check`、`go test -mod=readonly -count=1 ./...`、`go test -mod=readonly -tags lite -count=1 ./...` 均通过。
- 临时 Go 模块使用 Tailcat v0.8.0 与项目的 tailscale.com v1.106.4。上游七项回环及地址测试通过。临时 `TestIndependentGroupServices` 以 `-count=3` 通过，两个同端口服务的隧道 IPv6 和准入名单相互独立。
- 临时 Go 规则模型执行 `go test -count=1 -v rules_test.go`，`TestQ42`、`TestQ43`、`TestQ48` 分别通过 5、9、9 个子用例。只检验示例规则。
- 临时 `TestExistingEngineOverTailcat` 使用两个真实 Core、现有 Engine、三个同步处理函数、本机 DERP/STUN、手动准入及固定对端。执行 `go test -mod=mod -v -timeout=100s -count=3 .` 和增加 `-race` 的同一命令均通过。重开两个目录后四条待办及向量一致。临时测试已随临时目录清理，仓库内不能直接按上述名称运行。复现条件见设计末节。
- 初次离线联测缺少旧版 x/sys 模块信息，报 `module lookup disabled by GOPROXY=off`，官方代理曾报 `i/o timeout`。用已配置的 Go 代理补齐缓存后，最终 `-race` 运行离线通过，仓库的 `go.mod`、`go.sum` 未动。
- `git diff --check` 通过。临时 Python 检查覆盖交接前 14 份 Markdown、68 处本地引用、31 处固定版本上游引用，核对标题、行号、表格列数、术语和问题覆盖，零错误。两条 RFC 锚点及更新日志外链另行检查均返回 HTTP 200。
- 当前无未解决的测试失败。产品尚未实现这些流程，未做真机发现、跨网打洞与中继切换、实际配对、成员撤销、迁移或卸载验收。
- 续接时离线重跑 `make check` 和上述两套非缓存 Go 测试均通过。`go test -mod=readonly -count=3 -race -run '^(TestReceiveOpsWithGap|TestSyncBidirectional)$' ./internal/core ./test` 两项各通过三次，验证范围是 v0.1.4。复核 14 份 Markdown、78 处本地引用和 31 处模块缓存中的固定版本引用，未发现断链或越界行号。Q1–Q64、32 个术语、7 份 ADR 和 53 条待验收场景均在。
- 任务划分阶段执行 `GOPROXY=off GOFLAGS=-mod=readonly make check`、`GOPROXY=off go test -mod=readonly -tags lite -count=1 ./...` 和 `GOPROXY=off go test -mod=readonly -count=1 -race ./...` 均通过，范围仅为现有版本。`git diff --check` 通过。临时检查核对了 41 份 Markdown 中的 850 处本地引用及锚点，并渲染检查本次 28 份文档。依赖无环、无多余的间接依赖，T01 是唯一无前置项，T23 直接或间接依赖其余全部任务。原文、故事、任务和记录逐项对应。

## 4. 未完成事项与下一步第一条指令

1. 先执行 `git status --short`，先核对 main 最近一次提交，保留工作区已有改动（含未跟踪文件）。阅读[规格](.scratch/tailcat/spec.md)、[任务表](.scratch/tailcat/README.md)、[T02 实测](.scratch/tailcat/issues/02-create-group.md#本次验证结果)和 [T03 用一次性普通邀请加入已有组](.scratch/tailcat/issues/03-ordinary-invitation.md)。不重复询问 Q1–Q64、测试边界和任务粒度。
2. 继续 T03 时从两份独立目录、各有历史、显式建组及普通邀请申请切入。先核对 T03 原文和 ADR 0002、0003、0007，补充多人名单与普通成员权限，验证双方合并提示、取消、并发一次兑换、拒绝并组和多人组管理设备不得直接退出。保留 T02 的单设备组确认和故障回归。签发、兑换与重取边界还须对照 T04，实际同步由 T05 接续。
3. 尚未实施 T03。T01、T02 随本次本地提交保存，未推送、发布或改动外部跟踪器。只在仓库内用 Markdown 跟踪任务。

## 5. 关键约束与已排雷结论

- 首版只发一种 Tailcat 版本，内外网统一使用，允许依赖 DERP。旧 lite 手动重装。局域网限时发现和两屏短码，远程普通邀请直接兑换。CLI、TUI、Web 均需中英双语。
- T02 已移除旧版 TailnetMux。SyncMux 只挂载 HandlePull、HandlePush 和 HandleRange，尚无成员授权，仅供测试。不得将本机路由挂到对端。设计阶段验证过 Tailcat v0.8.0 与 tailscale.com v1.106.4，T03 引入依赖时须重新核实。原同步引擎从本地日志取缺口再次推送，不调用远端 range 完成回填。
- `internal/core/core.go` 的 `State` 只有节点号和创建时间。复制目录可能复用操作编号，不支持克隆或备份回滚。原副本证明不能单独授权。避免把邀请和完整连接串放进历史、广播、命令行、日志或 `doctor` 输出。
- 迁移核验窗口和邀请分别默认 5 分钟，结果自成功起最多保存 24 小时，收到确认即清理。仅迁移直接前一组。管理权转交后不因超时恢复。缺件可自动补齐，可信冲突须显式重建。
- T01 取代仅看 HTTP 200 的 Healthy 和出错继续删除的旧逻辑。旧版不持新锁，切换前先用原程序停止其他端口上的旧服务。实例标识仅防误连，不认证恶意本机进程。写请求需实例前缀，重启后重新打开 TUI 和网页。旧网络路径已移除。T05 须验证真实隧道和远端权限。
- 不手动移除运行中的 server.lock。真实卸载测试只用隔离临时目录。T22 继续做角色和接任检查，不能以当前保守拒绝代替最终规则。
- 状态目录内组记录与证明只要仍有一份，就不能按未建组清除。两份一起丢失无法与旧目录区分。不支持目录克隆或旧备份回滚。T02 的 previous_group 表示已结束单设备组，不能用它绕过 T03 的历史隔离。
