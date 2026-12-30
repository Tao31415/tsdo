# tsdo 免登录同步交接 · T14 保留，T07 双机同名与进程隔离通过

## 1. 当前总目标与验收标准

本轮按用户指定使用 Mac 和另一台电脑的 WSL 完成 [T07 的 S30 双机复验](.scratch/tailcat/issues/07-nearby-pairing.md#s30-双机复验)。同名目标两端核对、取消、批准、撤回和双向同步均通过。按用户选择只限制验收进程的组播范围，空列表和私密邀请回退通过。**Wi-Fi 接入点隔离保留待验**，S30 仍为部分通过。未开启 T15。

上轮已完成 [T14 指定替换](.scratch/tailcat/issues/14-replace-member.md)。[S24](docs/tailcat.md#s24)、[S25](docs/tailcat.md#s25)、[S46](docs/tailcat.md#s46) 要求远程与附近路径都能由管理端明确选择旧成员，核实原副本后在一版名单中撤旧增新。误用、目标变化、并发和丢响应均不能重复登记。保留历史来源与暂停，旧名单确认不转给新身份。

基线 `main` 的 `61d5f71` 已含 T11–T13。T14 本次在工作区完成，未提交、推送、开 PR、打标签或发布。T01–T09、T11–T14 已交付当前范围，余 10 项。T07 的 S30 仅余 Wi-Fi 接入点隔离实测。工作区包含两轮改动，均未提交。

## 2. 已完成改动清单

### 本轮 T07

- `cmd/s30_test.go` 新增按 `s30` 标签启用的 `TestS30`、`s30Admin`、`s30Peer`。默认双进程回环，显式指定可信 SSH 对端和两块网卡后可运行 `shared`、`host-only`、`isolated`。仅靠 SSH 协调和私传邀请，后台各自走本机 API、真实 mDNS 和 Tailcat。
- `internal/discovery/s30.go` 新增 `ObserveS30`、`LimitS30ToHost` 和 `SeparateS30Loopback`，仅测试构建启用。`internal/discovery/mdns.go` 的 `listen`、`read` 沿用标准组播 TTL 255、UDP 5353，便于验收进程单独限制发送范围和回环端口。
- `internal/netx/nearby.go` 的 `OpenNearby` 在请求取消时回收本次窗口和临时服务。`internal/netx/nearby_test.go` 添加 `TestTailcatNearbyCanceledOpen`，覆盖启动中取消、重新开窗、正常结束 HTTP 请求。保留本文件原有 T14 变更。
- `.scratch/tailcat/issues/07-nearby-pairing.md` 记录双机命令和证据。更新 `.scratch/tailcat/{README,spec,acceptance}.md`、`docs/{tailcat,protocol}.md` 和 `HANDOFF.md`。

### 上轮 T14

- `internal/group/invite.go` 的 `IssueReplacement`、`RedeemInvitation`、`addMember` 和 `internal/group/nearby.go` 的 `ApproveReplacement`、`CheckWindow`、`RedeemWindow` 把远程邀请或附近批准绑定到指定旧身份。两条路径共享登记和结果保留。
- `internal/group/rejoin.go` 的 `checkTarget`、`matchReplica`、`checkProposal`、`checkApplicant` 及 `returnMessage` 核验组、名单、原副本证明和完整目标。`internal/group/join.go` 的 `delivery.Replace`、`Request` 和 `CommitJoin` 持久化待取回目标并核实准确变化。
- `internal/group/revoke.go` 的 `Removal.Replaced`、`admissions`、`retire` 和 `publish` 同版撤旧增新，一次落盘。旧身份的私有目录项和确认在发布前清除，传输在锁内取消，网络回调在锁外执行。`internal/group/ack.go` 的 `ackHistory` 对替换版本同时核对移除签名和新登记，旧记录的编码保持不变。
- `internal/api/group.go`、`internal/api/nearby.go`、`internal/api/delivery.go` 及 `internal/apiclient/{client,nearby}.go` 增加本机 `POST /group/replace` 与 `POST /group/approve-replacement`，识别 `group_replace_target`，明确拒绝后恢复原先的断开状态。
- `cmd/{devices,nearby}.go`、`internal/tui/{devices,nearby}.go`、`internal/i18n/i18n.go`、`internal/api/web/{app.js,index.html}` 提供中英文操作、确认与取消。CLI 使用 `devices replace <成员短号>` 或 `devices approve-replacement <成员短号>`。TUI 管理端选中旧成员后按 `b`、`y`。网页从成员行发替换邀请，或在附近请求中选中旧成员并核对两屏。
- 新增 `cmd/replace_test.go` 和 `internal/group/replace_test.go`。更新 `cmd/{pause,revoke}_test.go`、`internal/group/rejoin_test.go`、`internal/api/delivery_test.go`、`internal/netx/{nearby,tailcat}_test.go` 和 `internal/tui/nearby_test.go`。
- 文档与本地记录更新 `README.md`、`CHANGELOG.md`、`docs/{README.zh-CN,architecture,protocol,tailcat}.md`、`.scratch/tailcat/{README,spec,acceptance}.md`、`.scratch/tailcat/issues/{09-pause,13-leave-rejoin,14-replace-member}.md` 和本文件。前序证据见 [T11](.scratch/tailcat/issues/11-revoke.md#本次验证结果)、[T12](.scratch/tailcat/issues/12-roster-ack.md#本次验证结果)、[T13](.scratch/tailcat/issues/13-leave-rejoin.md#本次验证结果)。

## 3. 已运行验证与真实结果

### 本轮 T07

2026-12-30，macOS arm64 + Ubuntu 24.04 WSL 镜像网络，Go 1.27.5，Tailcat v0.8.0。临时目录和合成数据，已清理两端测试程序及临时诊断。见 [T07 双机复现与结果](.scratch/tailcat/issues/07-nearby-pairing.md#s30-双机复验)。

- `TestS30` 双机 `shared` 41.65 秒，`host-only` 38.72 秒。两次均为同一组第 2 版两名成员、两个来源、两条待办，向量和内容相同。仅通过 API 自动比对两端核对码。未验证接入点隔离，未判定最终传输路径。
- `make check`、`go test -tags lite -count=1 -timeout=300s ./...`、`go test -race -count=1 -timeout=300s ./...` 及 lite 竞态均通过，每轮 13 个测试包。`s30` 竞态、`lite s30` 回环和两组标签的 `go vet` 通过。`go mod tidy -diff`、`go mod verify`、`git diff --check` 通过。
- 首轮偶发 `S30 peer did not complete opening the other administrator`。程序改为先等常驻隧道就绪，未延长用户窗口。另单独复现 `canceled opening left a live nearby window`，修复前 3 次失败，修复后 `go test -race -count=5 -run '^TestTailcatNearbyCanceledOpen$' ./internal/netx` 通过。远端测试正则引号问题也已修复。未遗留已知失败。

### 上轮 T14

2026-12-30，macOS arm64、Go 1.27.5、Tailcat v0.8.0。使用隔离目录、合成资料、回环 mDNS 和本机 DERP/STUN。详见 [T14 实测](.scratch/tailcat/issues/14-replace-member.md#本次验证结果)和[复现命令](.scratch/tailcat/issues/14-replace-member.md#复现命令与结果)。

- `make check`、`go mod tidy -diff`、`go mod verify`、`node --check internal/api/web/app.js` 和 `git diff --check` 通过。full、lite、full 竞态、lite 竞态均关闭缓存，每轮 13 个测试包、126 个顶层测试、118 个子测试通过。五轮重点竞态合计 90 个顶层测试、210 个子测试通过。均无跳过的测试用例，无遗留测试失败。
- 两条路径各并发 8 次，仅一次成功。另让两份独立申请竞争，重启后只有一个新身份。真实附近私有通道丢响应、HTTP 两次丢响应、跨版确认、四副本暂停和同名同 IP 新目录分支均通过。临时 overlay 用基线实现生成旧目录，新版取回待交付结果后完成第 7 版替换，第 5 版留组确认和暂停仍有效。
- 真实中英文 CLI、60×18 伪终端、Chromium 验证远程与附近路径。网页覆盖 320、375、720、1200 像素和双窗口过期确认。三平台 full、lite 共 6 个主程序与 78 个测试程序编译通过，校验主程序摘要和所有程序的架构、标签及 CGO 设置。仅 macOS 实际运行。
- `TestRedemptionWriteFault` 一度报 `group_invitation`。已修复暂存写入失败时过早清除未使用邀请的问题，回归通过。

## 4. 未完成事项与下一步第一条指令

1. 先执行 `git status --short --branch && git log -2 --oneline`。保留 T14 和本轮 T07 的全部改动，特别是未跟踪的 `cmd/{replace,s30}_test.go`、`internal/group/replace_test.go` 和 `internal/discovery/s30.go`。未经指示不提交、推送、建外部工单或发布。
2. 双机同名与进程级隔离已经通过，不重复做。用户已明确保留接入点待验。只有在用户提供实际隔离组播的 Wi-Fi 条件后，才按 [T07 双机复现](.scratch/tailcat/issues/07-nearby-pairing.md#双机复现) 使用 `-s30-mode isolated` 测试正常 TTL。两端应可访问 DERP，并保留 SSH 控制通道。不要擅改路由器、防火墙或系统网络。没有该环境且用户未另指定任务时，保留 S30 部分通过，报告现状。
3. 若用户指定 [T15 管理权转交](.scratch/tailcat/issues/15-transfer.md)，先读 [S03](docs/tailcat.md#s03)、[S04](docs/tailcat.md#s04)、[S05](docs/tailcat.md#s05)、[S35](docs/tailcat.md#s35) 和 T15 所列 ADR。冻结要覆盖普通及替换邀请、附近批准。取消转交不能复活旧请求，也不能改写已生效结果的原始期限。T15 尚未开始。

## 5. 关键约束与已排雷结论

- 双机模式必须明确指定两端网卡与可信 SSH 目标。用临时测试程序和合成资料，不在记录中留下主机名、私有地址、码、邀请、密钥或原始报文。`host-only` 的 IPv4 组播 TTL 为 0，`isolated` 保持 255。两者与 DNS-SD 撤回记录的 TTL 0 含义不同。

- 普通邀请和普通附近批准不能覆盖现有登记。用完整旧成员 ID 固定目标，不能按机器名、IP、来源节点或短号自动跟随新身份。暂停绑定原副本证明，名单确认绑定具体成员身份和移除版本。保留同版加入与移除历史，后继身份再次被换掉后也须可验证。
- 合并和传输撤权由组锁排序，网络断开在组锁外执行。沿用 T11 的关闭次序，底层路由延迟 250 毫秒退场。HTTP 状态、联网或待办收敛均不能替代签名证明。
- 未用邀请限 5 分钟，原结果回执限 24 小时。当前邀请上限 16 KiB，长期反复增删的容量未专门验收。新替换记录要求各端支持该格式。只能使用隔离目录和合成资料，不能记录邀请、密钥、完整连接串或个人信息。不要删除运行中服务的锁。遵守用户的 78–80 轮交接要求。
