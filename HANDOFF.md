# tsdo 免登录同步交接 · T10 受控验收通过，S30 与 S39 待真机

## 1. 当前总目标与验收标准

[T10](.scratch/tailcat/issues/10-reconnect.md) 已通过受控断网、单向重连与十副本分批恢复。S49 通过。下一步补齐 [T07 的 S30](.scratch/tailcat/issues/07-nearby-pairing.md#s30-双机复验) Wi-Fi 接入点隔离及 [S39](.scratch/tailcat/issues/10-reconnect.md#真机复验待办) 真机断网、跨网直连、仅中继和路径切换。验收须有相应网络条件和实际同步证据。用户明确本轮暂无条件，保留真机待验项。首版尚未全部通过。

## 2. 已完成改动清单

2026-12-31，分支 `feat/t17-rebuild` 基于 `885fe41`。本批 T17–T22 和 T10 共修改 52 个已有文件、新增 34 个文件。按组协议、传输与接口、三端交互、安全卸载、断网重连、文档分层提交。以下各轮的工作树状态和验证结果均为当时记录。接手时先核对当前分支和 PR 状态，避免重复提交。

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

## 3. 已运行验证与真实结果

### T10 本轮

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

## 4. 未完成事项与下一步第一条指令

1. 先执行 `git status --short --branch && git log -3 --oneline`。完整阅读本文件、[任务总表](.scratch/tailcat/README.md)、[S30 双机复验](.scratch/tailcat/issues/07-nearby-pairing.md#s30-双机复验)、[T10](.scratch/tailcat/issues/10-reconnect.md) 和 [S39](docs/tailcat.md#s39)，核对 `cmd/s30_test.go`、`cmd/test_peer_test.go`、`cmd/reconnect_test.go`、`internal/netx/reconnect_test.go`、`internal/sync/engine.go`、`internal/netx/tailcat.go` 与 `internal/netx/verify.go`。已通过的十副本验收不必重复开发。
2. 本轮用户明确无真机环境。只有后续确认条件已就绪才进入真机验收。S30 用正常组播设置和 `isolated`，需要真实隔离组播、仍可访问 DERP 且有独立控制通道的接入点。S39 需要两台受信设备、可控断网与恢复、允许 UDP 直连和只允许中继的网络以及跨网切换。不要变更系统网络。仅保留脱敏证据，回环、host-only 与先前 T19 的异网成功都不替代真机结果。
3. [验收记录](.scratch/tailcat/acceptance.md) 中 46 条通过，S47、S48 两条在合成与本机范围通过。S11、S28、S30、S39 部分通过，S50 升级待验。T23 仍依赖 T10，暂不切单版本或发布。

## 5. 关键约束与已排雷结论

- 同时重启两端再恢复中继和单端重启后仅由原发送方重连是两个不同的测试。换 TCP 连接仍可能沿用已完成握手的旧客户端。只有健康检查 ready 或发现窗口不能证明隧道已连通。退避时间从请求结束起算，拨号、周期检查和等待名额另计。
- 只用隔离临时目录和合成数据。禁止对日常安装或已有目录执行卸载。禁止记录私密入口、邀请、密钥、完整连接串、认证链接或真实身份。不要删除服务锁、更改系统网络或重新清理之前的远端路径。本次授权限于提交、推送功能分支和创建 PR，未经另行确认不合并、不发版、不打标签、不创建外部工单。
- 沿用原申请、原签名和原成功时间。已知资格变化时停止，未获新组授权前不传待办。先持久断开并排空，再轮换地址。网络和等待操作在组锁外执行。切勿将旧组连接信息、完整旧记录或之前的兑换结果发给接任者。
- `GOPROXY=off GOFLAGS=-mod=readonly`，全仓 full、lite 普通和竞态四套串行执行。测试时观察退出码和有限错误类别，不输出原始网络错误。不要用修改系统时钟、固定等待、自动重新申请或放宽凭据有效期掩盖网络超时。遵守 78–80 轮交接规则。
