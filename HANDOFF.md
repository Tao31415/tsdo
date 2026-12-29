# tsdo 免登录同步交接 · T09 暂停与恢复已通过，S30 真机待验

## 1. 当前总目标与验收标准

让同一用户的可信设备免登录配对，离线编辑后自动补齐全部历史，首版按已确认的 53 条场景及其反例逐项验收。基线 v0.1.4（`6cb6db9`），设计及 23 项任务已确认。T01–T09 已交付当前实现，另有 14 项待实现。T07 的 S31 通过，S30 已通过回环发现、同名目标及私密邀请回退，双机真机和 Wi-Fi 隔离仍待验。S01、S32、S37 已补齐广播相关证据。T08 的 S47、S48 在合成与本机范围通过。T09 的 S45 已通过真实回环与三端双语验收。T11 的直接前置已满足，T10 所需的 T07 仍有 S30 真机分支待验。

用户选择在仓库内用 Markdown 跟踪，不对外发布。入口为[任务总表](.scratch/tailcat/README.md)、[首版规格](.scratch/tailcat/spec.md)和[场景验收记录](.scratch/tailcat/acceptance.md)。

## 2. 已完成改动清单

### T09 当前工作树

2026-12-29，在 `main` 的 `b27610b` 之后保留 T03–T08 的本地改动，接续完成 [T09 暂停与恢复](.scratch/tailcat/issues/09-pause.md#本次验证结果)。未提交、推送、发布或操作外部跟踪器。

- `internal/group/pause.go` 的 `SetPause`、`BeginTransfer` 和 `Status.SyncPaused` 串行保存独立的本机偏好，暂停时关闭相应传输准入、取消并等待进行中的请求退出。`internal/group/{record,group,sync}.go` 的 `record.valid`、`record.status`、`Network` 分开维护本机设置和共享名单。`internal/group/join.go` 的 `checkAttempt`、`FinishAck` 保留收件确认期间的偏好变更。
- `internal/netx/{tailcat,verify}.go` 的 `VerifyPeer`、`authorize`、`syncHandler` 在暂停期间继续核验名单，逐请求检查已建立的连接。`internal/sync/{engine,handler,proto}.go` 的 `syncPeer`、`OnLocalOp`、`SourceConflict`、`Status` 和 `decodeBody` 处理周期、即时、手动与在途传输。恢复时重新调度。
- `internal/api/{group,api}.go` 的本机 `POST /group/pause` 绑定组号、版本、目标、显式布尔值。全局暂停或逐台暂停全部对端时，手动同步返回 409。`internal/apiclient/{client,devices}.go`、`cmd/devices.go`、`internal/i18n/i18n.go`、`internal/tui/{app,devices}.go`、`internal/api/web/{app.js,index.html}` 提供三端双语入口与状态。CLI 使用 `devices pause|resume <成员短号|all>`，TUI 进入设备页后按上下键选择、`p` 切换逐台、`g` 切换全局。
- 新增 `cmd/pause_test.go`、`internal/{group,netx}/pause_test.go`，补充 `internal/netx/{nearby,tailcat}_test.go` 和 `internal/tui/devices_test.go`。已更新 `README.md`、`CHANGELOG.md`、`docs/{README.zh-CN,architecture,protocol,tailcat}.md`、`.scratch/tailcat/{README,spec,acceptance}.md`、`.scratch/tailcat/issues/{01-local-replica,08-origin-info,09-pause}.md` 与本交接。

### T08 当时的工作树

2026-12-29，保留 `b27610b` 之后 T03–T08 的全部本地改动，未提交、推送或发布。见 [T08 验收记录](.scratch/tailcat/issues/08-origin-info.md#本次验证结果)。

- `internal/netx/{net,tailcat}.go` 的 `nodeInfoWithServices`、`refreshInfoLocked` 区分两个常驻隧道，采集本机候选地址。`cmd/server.go` 的 `serveReplicaWithInfo` 将采样结果交给 `internal/core/core.go` 的 `SetNodeInfo`。本地写入使用当时的快照。
- `internal/model/types.go` 的 `NodeInfo`、`Op.Origin` 和 `internal/core/origins.go` 的 `Origins` 保留每条操作的原始来源。`internal/api/origins.go` 的 `handleOrigins` 只在本机读取。`internal/apiclient/{client,origins}.go`、`cmd/origins.go`、`internal/tui/app.go` 和 `internal/api/web/{app.js,index.html}` 提供三端入口。
- 本轮验证在 `cmd/group_test.go` 提取 `startReplicaWithInfo`，在 `cmd/nearby_test.go` 加入 `TestTailcatNearbyOriginRefresh`。真实后台待批时变更合成地址，检查两屏码、权限、原始来源、批准后同步和重开目录。没有改动生产逻辑。
- 中英文 README 加入稳定的附近配对锚点。`docs/tailcat.md` 和 `.scratch/tailcat/` 下的任务总表、规格、验收记录及 T07、T08 任务文件同步更新。

### T07 当时的工作树

2026-12-29 接手 `main` 上 `b27610b` 之后的未提交 T03–T06，全部保留。T07 也未提交、未推送、未对外发布。详见 [T07 实测](.scratch/tailcat/issues/07-nearby-pairing.md#本次验证结果)。

- `internal/discovery/mdns.go` 的 `MDNS.Publish`、`Browse`、`decode` 处理 IPv4 mDNS 和 DNS-SD、临时标识、扫描和零 TTL 撤回。`go.mod` 将已用的 x/net v0.62.0 改为直接依赖。`cmd/server.go`、`internal/config/config.go` 支持可选网卡限制 `TSDO_MDNS_INTERFACE`。
- `internal/netx/{tailcat,nearby}.go` 的 `OpenNearby`、`NearbyClient`、`NearbyIssuer` 和 `RunNearby` 管理每窗独立的临时 Tailcat 身份、目标选择、可信中继和随后台退出的任务。公开窗口仅接申请与核对，私有配对服务才接收批准后的兑换。
- `internal/group/{group,nearby,invite,join}.go` 的 `OpenWindow`、`RequestWindow`、`CheckWindow`、`ApproveWindow`、`PrepareNearby`、`RedeemWindow`、`addMember`、`FinishNearby` 将本机确认绑定到窗口、实际客户端和单次申请。沿用 T04 的一次落盘、取回及确认。保留来源冲突提示。
- `internal/api/{api,group,nearby,delivery}.go` 的 `nearbyLocal`、`serveWindow`、`awaitApproval` 和 `exchange` 隔离本机、公开窗口和私有兑换。三端入口见 `internal/apiclient/{client,nearby}.go`、`cmd/{devices,nearby}.go`、`internal/i18n/i18n.go`、`internal/tui/{app,devices,nearby}.go` 和 `internal/api/web/{app.js,index.html}`。
- 新增 `cmd/nearby_test.go`、`internal/discovery/mdns_test.go`、`internal/{group,netx,tui}/nearby_test.go`。调整 `cmd/group_test.go`、`internal/netx/tailcat_test.go`。更新 `README.md`、`CHANGELOG.md`、`docs/{README.zh-CN,architecture,protocol,tailcat}.md`、`.scratch/tailcat/{README,spec,acceptance}.md`、`.scratch/tailcat/issues/{03-ordinary-invitation,05-authorized-sync,07-nearby-pairing}.md` 及本交接。

### T06 当时的工作树

保留 `main` 上 `b27610b` 之后未提交的 T03–T05 工作树。T06 未提交、未推送，未操作外部跟踪器。详细复现步骤和范围见 [T06 实测](.scratch/tailcat/issues/06-offline-member.md#本次验证结果)。

- `internal/group/{group,invite,join}.go` 增加 `ErrSourceConflict` 和 `Roster.hasSource`，申请前和签发端分别拒绝重复来源。`internal/api/delivery.go` 识别明确拒绝。`internal/group/sync.go` 沿用 T05 的签名增员核验，`Accept` 落盘后通过 `OnAdvance` 通知 `internal/api/api.go` 刷新名单并调度同步。
- `internal/netx/{net,tailcat,verify}.go` 的 `Peer`、`RequestPeer` 把实际核验过的成员身份和来源号带到同步层。`internal/sync/{engine,handler,proto}.go` 按成员跟踪，`cycle` 独立调度，`syncPeerAddr` 双向分页，`push` 补自身缺口。`/sync/status` 新增对端 `member_id`、`node`，保留旧 `hostname` 兼容字段。发现历史冲突停止与受影响对端交换，所有对端都阻塞时手动触发也返回 409。
- `internal/opstore/{log,prefix}.go` 的 `Prefixes`、`At` 从现有日志构建索引。无需改写旧日志。`internal/core/core.go` 的 `conflictLocked`、`ReceiveOps` 核对同一位置的已有、待补及批内记录，发现分歧整批拒绝，相同历史可转交和去重。
- `cmd/{devices,misc}.go`、`internal/apiclient/{client,devices}.go`、`internal/i18n/i18n.go`、`internal/tui/{app,devices}.go`、`internal/api/web/{app.js,index.html}` 分开显示成员、直接同步和历史来源。设备页可按上下键滚动，冲突时提示保留原目录，另用空目录加入。
- 新增 `cmd/offline_member_test.go`、`internal/netx/offline_member_test.go`、`internal/opstore/prefix_test.go`，更新 `internal/{core/core_test,group/invite_test,tui/devices_test}.go` 与 `test/e2e_test.go`。已更新 `README.md`、`CHANGELOG.md`、`docs/{README.zh-CN,architecture,protocol,tailcat}.md`、`.scratch/tailcat/{README,spec,acceptance,issues/06-offline-member}.md` 及本交接。

### T05 当时的工作树

接手时 `main` 在 `b27610b`，含未提交的 T03、T04 和一部分 T05。已在原工作树续做，未提交、未推送、未触碰外部跟踪器。下面保留先前各阶段记录，涉及早期回环回调、仅测试同步等描述以本节和 [T05 证据](.scratch/tailcat/issues/05-authorized-sync.md#本次验证结果) 为准。

- `internal/netx/identity.go` 持久保存服务和分对端客户端身份、预共享密钥、初始端口及 DERP 区域。`internal/netx/tailcat.go` 的 `NewTailcat`、`Bind`、`Peers` 和 `RoundTrip` 管理隧道、复用连接及关停。`internal/netx/verify.go` 的 `verifyHandler`、`syncHandler`、`authorize` 核对实际连接和当前名单。`internal/netx/net.go` 只给引擎提供来源节点与内部目标。`go.mod`、`go.sum` 使用 Tailcat v0.8.0 和 tailscale.com v1.106.4。`.gitignore` 忽略身份文件和暂存文件。
- `internal/group/sync.go` 的 `Network`、`Present`、`Accept` 验证签名目录、双方身份和递增名单。`internal/group/{group,record,invite,join,result}.go` 分开公开状态、名单摘要、私有地址、一次性申请和原始结果。不能从保留的历史回执恢复同步权限。
- `cmd/server.go` 启动后台引擎，`internal/config/config.go` 支持可信初始地图。`internal/api/{api,group,delivery}.go` 分离本机、配对回调和同步路由。T04 的回环回调只用于无网络的协议测试。`internal/sync/{engine,handler}.go` 删除旧地址覆盖，核对发送方并保留即时和周期补齐。`internal/store/store.go` 为同一时间的待办按 ID 稳定排序。
- `cmd/{misc,root}.go`、`internal/apiclient/client.go`、`internal/i18n/i18n.go`、`internal/tui/{app,devices}.go`、`internal/api/web/app.js` 展示中英文在线情况、重试和禁止提示。设备页加入后自动同步。手动请求只代表已调度。
- 自动测试在 `cmd/{group,tailcat}_test.go`、`internal/netx/tailcat_test.go`（取代原手工试验）、`internal/testrelay/relay.go`、`internal/store/store_test.go` 和 `test/e2e_test.go`。同步更新 `README.md`、`CHANGELOG.md`、`docs/{README.zh-CN,architecture,protocol,tailcat}.md`、`.scratch/tailcat/{README,spec,acceptance}.md`、T03–T05 任务记录和本交接。

### T04 本次实现与 T03 工作树

接手时 `main` 最新本地提交为 `b27610b`，包含 T01、T02。T03 代码、测试与文档已在工作树中，旧交接文件尚未更新。此次保留 T03，接续完成 T04。两项均未提交，未推送，未操作外部跟踪器。后文 T01、T02 节保留当时记录。

- T03 的 `internal/group/invite.go`、`internal/group/group.go`、`internal/group/record.go`、`internal/api/group.go`、`internal/api/api.go` 和 `cmd/server.go` 已提供多人签名名单和普通邀请的签发、取消、导入及实例绑定兑换。`.gitignore` 已忽略邀请记录及暂存目录。详见 [T03 实测](.scratch/tailcat/issues/03-ordinary-invitation.md#本次验证结果)。
- T04 的 `internal/group/invite.go` 中 `IssueInvitation` 只在签发进程保留摘要。`RedeemInvitation` 在组锁内一次替换 `group.json`，同时发布递增名单和已签署的兑换结果，旧名单版本的邀请失效。旧开发版 `invitations.json` 不再使用。
- `internal/group/join.go` 的 `PrepareJoin`、`ResumeJoin`、`CommitJoin`、`FinishAck` 和 `CancelJoin` 处理首次发送前保存、跨重启取回、入组落盘和补确认。`internal/group/group.go` 公开 `pending_join` 和 `ack_pending`，禁止并发覆盖申请。`internal/group/record.go` 支持未入组格式 3、多人名单格式 2 及结果检查，保留原有单人格式 1。`internal/proc/remove.go` 的 `checkRemovable` 拒绝删除未决申请。
- `internal/group/result.go` 的 `Challenge`、`Deliver` 核对原签发者、原副本和申请密钥，取回与确认使用不同的一次性随机数。`RunExpiry` 在 `cmd/server.go` 随服务启停，按各自成功时间清理。`internal/api/delivery.go`、`internal/api/group.go` 提供 `/group/recover`、`/group/join/cancel`、`/group/result/challenge` 和 `/group/result`，仅在本机实例前缀下提供。
- `internal/apiclient/client.go`、`cmd/devices.go`、`internal/i18n/i18n.go`、`internal/tui/app.go`、`internal/tui/devices.go`、`internal/api/web/app.js`、`internal/api/web/index.html` 已接入双语流程。申请端使用 `devices recover`、TUI 设备页 `u` 或网页取回。已经入组则只补确认。确认放弃使用 `devices cancel-join`、TUI `x` 后 `y` 或网页。TUI 粘贴时不会把邀请字符当作建组快捷键。
- 自动测试在 `internal/group/invite_test.go`、`internal/group/result_test.go`、`internal/api/delivery_test.go`、`cmd/group_test.go`、`internal/tui/devices_test.go` 和 `test/e2e_test.go`。已更新 `README.md`、`docs/README.zh-CN.md`、`CHANGELOG.md`、`docs/architecture.md`、`docs/protocol.md`、`docs/tailcat.md`、`.scratch/tailcat/README.md`、`spec.md`、`acceptance.md`、`issues/03-ordinary-invitation.md`、[T04 条件与实测](.scratch/tailcat/issues/04-redemption-result.md#本次验证结果)和本交接。

### 设计与规格阶段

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

### T02 当时的实现

- [T02 条件与证据](.scratch/tailcat/issues/02-create-group.md#本次验证结果)四项已勾选。已更新 `.scratch/tailcat/README.md`、`spec.md`、`acceptance.md`、`issues/01-local-replica.md`，中英文 README、`docs/architecture.md`、`docs/protocol.md` 和 `docs/tailcat.md`。S01、S11 仍由 T03 结项，S29、S50、S51、S53 有单机证据，所有完整场景保持待验。
- `cmd/server.go` 的 runServer 和 `internal/config/config.go` 的 EnsureDirs 只初始化本机回环服务、日志和机器信息。移除 `internal/netx/net_tsnet.go`、`net_lite.go`、`peers.go`。简化 `internal/netx/net.go` 的 Net 和 CurrentNodeInfo，`variant_full.go`、`variant_lite.go` 暂时保留旧更新器的构建名称。两种标签都不接入旧网络。整理 `go.mod`、`go.sum`，保留 T01 的 x/sys 直接依赖。尚未添加 Tailcat。
- `internal/group/group.go` 的 Store.Status、Create、End 在目录锁内串行更新。首版组状态只接受单设备名单第 1 版。独立的 Ed25519 原副本证明和成员密钥与来源节点分开。结束要确认原组 ID 和版本，签署结束记录后去掉成员密钥，保留原副本证明和曾入组状态。新建组会换组号与成员身份。
- `internal/group/record.go` 的 read、valid、write 验证格式、来源、签名和两份材料。首次先安装 `group/replica.key`，再替换 `group.json`。后续只替换组记录。缺件、记录损坏或格式未知时仍可本地编辑，不得管理或卸载删除。`internal/proc/remove.go` 的 checkRemovable 同样核验。已更新 `.gitignore`。不要打印、复制或提交运行时文件。
- `internal/api/api.go` 拆分 LocalMux 和仅测试的 SyncMux，生产服务没有对端监听。未启用同步时手动触发返回 503。`internal/api/group.go` 提供绑定实例的 GET /group、POST /group/create、POST /group/end，拒绝重复字段，SSE 的 group 事件仅提示重读。公开状态不含私密材料。同步引擎与 Core 只有注释调整。
- `internal/apiclient/client.go`、`cmd/devices.go`、`cmd/root.go`、`cmd/misc.go`、`cmd/ops.go`、`internal/i18n/i18n.go` 提供 devices、create、join 未开放提示和 end 确认，更新诊断与状态，移除 login。`internal/tui/app.go`、`internal/tui/devices.go` 在 v 键进入。`internal/api/web/index.html`、`app.js` 实现双语设备弹窗，跨窗口变更不替换待确认的目标。
- `cmd/group_test.go`、`internal/tui/devices_test.go` 覆盖真实后台和用户操作。`test/e2e_test.go` 改从本机查看来源，另查测试对端拒绝提供本机界面、组和待办直读。

## 3. 已运行验证与真实结果

### T09 当前工作树

- macOS arm64、Go 1.27.5、Tailcat v0.8.0。离线只读依赖下 `make check`、默认和 lite 的非缓存全包测试及各自的竞态测试全部通过，每轮 95 个顶层测试和 70 个子测试，无用例跳过。17 个重点测试在 4 个包连续 5 轮竞态通过。`go mod tidy -diff`、`go mod verify`、`git diff --check` 通过。三平台、两种标签的 6 个程序通过校验，78 个测试程序编译和格式检查通过。仅 macOS 运行。详见 [T09 复现步骤](.scratch/tailcat/issues/09-pause.md#复现命令与结果)。
- S45 四后台回环覆盖两种解除顺序。B 暂停 C 后可经 A 收到 C 的修改。全局暂停跨重启后名单从第 3 版更新到第 4 版。恢复后 6 条待办、清单与向量一致。双方都暂停时只有一方主动核验也能更新名单。已有连接拉取、推送、区间均被拒，延迟拉取及半截推送不能在解除暂停后继续提交。
- 初测出现 `pause returned 405`、`paused devices exchanged operations` 和反向解除时 `pause returned 503`。补齐接口和传输检查，统一空逐台列表的签名与落盘编码后均通过。CLI、60×18 真实伪终端及 Chromium 双窗口中英文通过，网页 320、375、720、1200 像素无横向溢出。浏览器控制台两次 409 均为预期的手动同步拒绝。临时后台和浏览器已关闭，无遗留失败。

### T08 当时的工作树

- macOS arm64，Go 1.27.5。离线只读依赖下 `make check`、full 和 lite 的无缓存全包测试及各自的竞态测试均通过。每轮 87 个顶层测试，未跳过用例。`go mod tidy -diff`、`go mod verify`、`git diff --check` 通过。
- 7 个包的 26 个重点用例在竞态检测下连续 3 轮通过。另用临时覆盖层验证 B 经附近配对、在线和离线修改后，经 A 转交给 C，重开 C 后旧账号、地址和两次新修改的来源完整保留，竞态检测下 3 轮通过。
- [五分钟实测](.scratch/tailcat/issues/08-origin-info.md#五分钟到期和独立邀请)通过。反复刷新不延长窗口，过期申请不能获批。普通邀请也有独立的五分钟期限，晚签发且仍有效的邀请入组成功。初次建待办还会创建 Inbox，全量历史需按操作 ID 对齐。修正临时测试的时限和比较范围后重跑，两端四条快照一致，无遗留测试失败。
- 三平台、两种标签的发布程序、全包构建与测试编译通过。6 个程序校验通过，78 个测试程序格式和目标架构符合预期。只在 macOS 执行，保留旧 `dist/`。具体命令见 [T08 复现步骤](.scratch/tailcat/issues/08-origin-info.md#复现命令)。

### T07 当时的工作树

- macOS arm64，Go 1.27.5，Tailcat v0.8.0。设置 `GOPROXY=off GOFLAGS=-mod=readonly` 后 `make check`、`go test -tags lite -count=1 -timeout=180s ./...`、`go test -race -count=1 -timeout=180s ./...`、5 个包的重点竞态用例各 3 轮、`go mod tidy -diff`、`go mod verify`、`git diff --check` 全部通过。关闭 CGO 后三平台、两种标签的程序与 5 个测试包均编译通过。只在 macOS 实际运行。[复现命令和逐项结果](.scratch/tailcat/issues/07-nearby-pairing.md#本次验证结果)。
- 独立后台、真实回环组播与 DERP/STUN 通过。8 路并发只登记一次，实等 301.17 秒验证五分钟窗口失效。临时公钥与常驻服务分离，广播无组内地址。只发邀请不广播，关窗后原邀请可用。确认前不增员也不传待办。双语 CLI、60×18 真实伪终端、Chromium 多窗口及 320/375/720/1200 像素检查均通过。临时服务和中继已停止。复核 41 份 Markdown 的 962 处本地引用和锚点，无断链或越界。
- 首次丢回包重启测试报 `Cannot reach the issuer or relay`，测试未启动管理端引擎。按正式启动顺序恢复监听后单独连续 4 轮通过。浏览器要分别打开两个独立创建的 Inbox。CLI 演练不能用上次扫描的排序选择本次目标，已按当次临时编号复验。无遗留自动测试失败。

### T06 当时的工作树

- 2026-12-29，macOS arm64，Go 1.27.5。基线新增用例曾报 `duplicate writer needs a distinct conflict warning`，修复后通过，无遗留测试失败。原先的通用邀请错误已改为明确的保留目录提示。实测步骤和反例见 [T06 记录](.scratch/tailcat/issues/06-offline-member.md#本次验证结果)。
- `GOPROXY=off GOFLAGS=-mod=readonly` 下 `make check`、全包非缓存 lite 和竞态检测、7 个包的重点竞态用例各 6 轮、`go mod tidy -diff`、`go mod verify` 和 `git diff --check` 全部通过。关闭 CGO 后 darwin/arm64、linux/amd64、windows/amd64 的两种标签均能编译程序和 cmd、netx、tui 测试。仅 macOS 运行。复核 41 份 Markdown 的 931 处本地引用和锚点，修正两份 README 中过期的 T05 章节链接后零错误。
- 独立服务、真实 Tailcat 与本机 DERP/STUN 验证先核验后可读、离线双向编辑、无管理权限、跨重启和来源冲突。旧版 `6cb6db9` Core 生成的 1,003 条第三方操作在三端逐字节相同。中英文 CLI、真实伪终端、Chromium 验证同名设备与冲突提示。A 下线后 B、C 均为 3 名成员、1/2 对端在线、4 个历史来源。在线状态要等到下一次失败或最近联系超时再判断。临时服务已停。

### T05 当时的工作树

- 2026-12-29，macOS arm64，Go 1.27.5。实际配对、名单验证、入口拒绝矩阵、双向操作、乱序重推、周期拉取、断中继编辑、两端重启、历史结果再核验均通过。[命令和完整证据](.scratch/tailcat/issues/05-authorized-sync.md#本次验证结果)。
- 复现过 `sync did not converge: expected 6 tasks, got 6/6, 2/2 sources`。同时间待办缺少最终排序依据，新增 `TestTodoOrderOnEqualTimestamps` 先失败再通过，重点竞态测试连续 6 轮通过。首轮测试误把创建 Inbox 计为一条待办操作，已经分离建清单与注入断点。依赖下载超时已解决。
- `GOPROXY=off GOFLAGS=-mod=readonly make check`、全包 lite 和 `-race`、`go mod tidy -diff`、`go mod verify`、`git diff --check` 通过。关闭 CGO 为 darwin/arm64、linux/amd64、windows/amd64 编译两种标签的程序及 cmd 和 netx 测试成功。只有 macOS 实际运行。中英文 CLI、真实伪终端和 Chromium 回环演练通过。T07 补广播，T10 补真机网络切换，T11 补撤销。最后加入真实断中继用例后，cmd 和 netx 的全部 TestTailcat 用例再次在竞态检测下连续通过 6 轮。复查 41 份 Markdown 中的 908 个本地引用及锚点，无错误。测试中继已关闭。

### T04 当前工作树

- 2026-12-29，macOS arm64，Go 1.27.5。基线复现 `restarted issuer accepted an unused invitation`。TUI 测试模拟 Esc 误带文本时确认未取消，改用实际按键事件后通过。当前无遗留失败。详细命令、场景及限制见 [T04 实测](.scratch/tailcat/issues/04-redemption-result.md#本次验证结果)。
- `GOPROXY=off GOFLAGS=-mod=readonly make check`、全包 `go test -mod=readonly -tags lite -count=1 ./...` 及 `go test -mod=readonly -race -count=1 ./...` 通过。group、API、cmd、TUI 重点用例竞态测试各 10 轮通过。测试同步入口对兑换及恢复回调返回 404，`go test -race -count=3 ./test` 通过。`go mod tidy -diff`、`go mod verify`、`git diff --check` 通过。复核 41 份 Markdown 的 890 处本地引用和锚点，未发现错误。
- 临时目录内使用两个独立后台，各自重启后原实例前缀失效，申请仍能取回。覆盖签发后 4 分钟兑换、首次回包与再次取回响应丢失、错误端口归属、不同副本或另一次申请、8 路并发、确认丢失、只读目录、原副本证明暂时缺失、满 24 小时前 1 纳秒及到期时。签发端清理不删除登记，待办与来源向量保持独立。
- 中英文真实 CLI、伪终端和 Chromium 演练通过。浏览器覆盖 320、375、720、1200 像素和多窗口。故障签发端用临时构建覆盖层，未写入项目。关闭 CGO 后 darwin/arm64、linux/amd64、windows/amd64 两种构建标签的程序及相关测试包编译通过。仅 macOS 实际运行。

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

1. 执行 `git status --short --branch` 和 `git log -1 --oneline`，保留 T03–T09 的未提交和未跟踪文件。读取[任务总表](.scratch/tailcat/README.md)、[规格](.scratch/tailcat/spec.md)、[T09 实测](.scratch/tailcat/issues/09-pause.md#本次验证结果)和[场景记录](.scratch/tailcat/acceptance.md)。
2. 下一项建议 [T11 移除设备](.scratch/tailcat/issues/11-revoke.md)，唯一直接前置 T06 已完成。复验 T04 旧回执、T09 双层暂停与移除、S29 错目录移除。恢复同步不能重新授权，已接收历史仍可转交。继续保留 T07、T08 附近配对、地址刷新和转交回归。
3. S30 仍为部分通过。按 [T07 真机步骤](.scratch/tailcat/issues/07-nearby-pairing.md#三端与环境)补双机同名、局域网广播和 Wi-Fi 隔离回退。[T10](.scratch/tailcat/issues/10-reconnect.md) 的 T09 前置已完成，仍须核对 T07 及真机条件。T14 复验换身份后原副本的逐台暂停。

## 5. 关键约束与已排雷结论

- T09 只暂停与直接对端的待办收发。暂停偏好仅在本机组记录中，按已核实的原副本证明关联。不要把偏好加入共享名单、操作或邀请。不可按同名、IP、来源号继承。全局与逐台独立，不能因名单变化、重新核验或补收件确认而重置。暂停时继续交换名单。当前只支持增员名单，移除交给 T11，换身份组合交给 T14。
- T08 仅将本机常驻同步和名单核验 IP 分别写入新操作。不得用临时配对、客户端、对端或中继地址补缺。旧账号和未分类地址原样保留，地址刷新不得改写历史。
- T07 公开窗口使用每次新生成的临时 WireGuard 身份，不携带预共享秘密，只允许提交摘要和核对。绝不能挂载本机、组内、名单或私有兑换路由。临时编号不是凭据。只在管理设备本机比对两屏后批准。临时窗口及未办完的批准不跨进程恢复。私人邀请与附近窗口的开启和取消相互独立，旧名单版本的申请不能跨变更使用。
- 配对结果不明时走原取回路径。申请方本地取消会尝试通知管理端，断网时管理端需自行取消或等到期。只用隔离目录、合成数据和回环网卡，真机证据单列。严禁记录真实邀请、私钥、完整连接串和个人资料。

- 首版只发一种 Tailcat 版本，内外网统一使用，允许依赖 DERP。旧 lite 手动重装。局域网限时发现和两屏短码，远程普通邀请直接兑换。CLI、TUI、Web 均需中英双语。
- T02 已移除旧版 TailnetMux。SyncMux 只挂载 HandlePull、HandlePush 和 HandleRange，生产监听由独立名单核验授权。不得将本机路由挂到对端。T05 已复验并引入固定版本。原同步引擎从本地日志取缺口再次推送，不调用远端 range 完成回填。
- `internal/core/core.go` 的 `State` 只有节点号和创建时间。复制目录可能复用操作编号，不支持克隆或备份回滚。原副本证明不能单独授权。避免把邀请和完整连接串放进历史、广播、命令行、日志或 `doctor` 输出。
- 迁移核验窗口和邀请分别默认 5 分钟，结果自成功起最多保存 24 小时，收到确认即清理。仅迁移直接前一组。管理权转交后不因超时恢复。缺件可自动补齐，可信冲突须显式重建。
- T01 取代仅看 HTTP 200 的 Healthy 和出错继续删除的旧逻辑。旧版不持新锁，切换前先用原程序停止其他端口上的旧服务。实例标识仅防误连，不认证恶意本机进程。写请求需实例前缀，重启后重新打开 TUI 和网页。旧网络路径已移除。T05 已完成真实回环隧道和远端权限验证。
- 不手动移除运行中的 server.lock。真实卸载测试只用隔离临时目录。T22 继续做角色和接任检查，不能以当前保守拒绝代替最终规则。
- 状态目录内组记录与证明只要仍有一份，就不能按未建组清除。两份一起丢失无法与旧目录区分。不支持目录克隆或旧备份回滚。T02 的 previous_group 表示已结束单设备组，不能用它绕过 T03 的历史隔离。
- T05 取回与确认固定原配对服务身份，验证原签发者，不依赖本机端口。未用邀请不重绑，保留期从兑换成功起算。放弃未决申请须明确确认，仅清除本地申请。切勿把邀请正文、私钥或连接串加入交接或诊断。
- T05 前没有签署连接地址的开发版多人组不能直接同步。勿手动更换 `tailcat.json`。三种服务、不同目标的客户端不能共用同一节点密钥。只用临时目录和合成待办。旧 T04 的测试协议不会挂到生产回环端口。
- T06 的名单更新只接受已核实的增员关系，保存后触发空 `group` 通知。同步事件 `sync` 只提示重新读取。历史来源可能从未直连，没有操作的成员也可能有资格。来源冲突按直接对端在内存中阻塞，重启重新检查。历史前缀摘要不能证明成员身份或发现所有克隆。
