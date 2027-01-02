# T23 候选复验矩阵

<a id="scenario-tests"></a>
## 53 条场景与本批通过用例

点编号查看[既有验收记录](../acceptance.md)，点场景查看原始步骤，点测试名查看源码断言。第三、四列是要核对的行为和反例。第五列列出与该行相关的本机通过用例，同一用例可涉及多行。最后一列逐字沿用原记录，合计通过 48 条、已通过（合成与本机范围）2 条、部分通过 2 条、待验 1 条。

**最新实机批次**　[rc.3 实机验收](23-release-candidate-evidence.md#s50-rc3)绑定 `70212b2`。仅在 Windows 11、Ubuntu 24.04 分别对旧 full 和 lite 两条路径取证，下表其他用例仍归各自原批次。

**合并后复核**　[同批 rc.1 实机结果](23-release-candidate-evidence.md#s50-native-batch)已核对下表 53 行、157 处测试链接及 133 个测试名称。四套各通过 377 项顶层，包含指定候选，无跳过。扩展组及 s50 专项另计。以下 376 项及单独补跑的数字仅描述合并前批次。

**合并前取证范围**　按[分包通过清单](../../../HANDOFF.md#t23-passed-tests)与[本批命令和结果](23-release-candidate-evidence.md#s50-managed)区分以下入口。表中只选与观察点直接相关的用例。一个顶层用例通过，不能据此认定该场景的所有分支、三端中英文或实际设备都完成了本批复验。

- 无前缀的用例均在默认、lite、竞态、lite 竞态四套的 376 项共同通过清单内。
- **扩展**表示 `s15 s30 s39 s49` 竞态与加 `lite` 的普通测试共同通过。**切换**单独使用 `s39switch`。S15、S30、S39 本批只跑本机，S49 使用十份隔离副本。
- **指定候选**表示四套中唯一跳过的 `TestReleaseCandidate`，在另设 rc.1 目录后通过。**s50** 表示单独的 macOS 候选脚本，受管理安装另有定向结果。两者均不计入四套通过清单。

表内用例按交接时的实测批次归类。之后内嵌网页去掉一个文件末尾空行，程序摘要已改变。[修正后定向复验](23-release-candidate-evidence.md#s50-managed-recheck)另列结果，不沿用旧批次的全仓结论。

涉及用户操作时，正式验收仍须逐项记录程序、环境、命令、CLI／TUI／Web 中英文交互、观察与未测分支。所有场景均未取得本批候选的完整验收结论，不得将此表填入审批文件。

| 原记录 | 原场景 | 要核对的结果 | 反例或未测分支 | 本批通过的关联用例 | 原记录的范围 |
| --- | --- | --- | --- | --- | --- |
| [S01](../acceptance.md#record-s01) | [两台设备都未入组](../../../docs/tailcat.md#s01) | 主动创建后成为唯一管理端，再邀请另一端加入 | 离线启动、附近浏览不建组。安装与升级另见 S50 | [TestOfflineStartup](../../../cmd/group_test.go#L112)<br>[TestCreateGroupOnce](../../../cmd/group_test.go#L217)<br>[TestOrdinaryInvitation](../../../cmd/group_test.go#L635)<br>[TestTailcatNearby](../../../cmd/nearby_test.go#L57) | 通过 |
| [S02](../acceptance.md#record-s02) | [A 离线，B 和 C 都有最新名单和连接信息](../../../docs/tailcat.md#s02) | A 停服后，B、C 重开并补齐各自离线修改 | 普通成员不能增员或移除成员 | [TestTailcatOfflineAdmin](../../../cmd/offline_member_test.go#L53)<br>[TestRemoveOnlyCurrentMember](../../../cmd/revoke_test.go#L22) | 通过 |
| [S03](../acceptance.md#record-s03) | [A 与 B 双方确认转交，C 当时离线](../../../docs/tailcat.md#s03) | B 确认接任，A 仍能同步，C 以原身份跟进新版名单 | A 不能继续签发邀请、批准或移除 | [TestTailcatHandoff](../../../cmd/handoff_test.go#L32)<br>[TestTailcatHandoffNearby](../../../cmd/handoff_test.go#L200)<br>[TestHandoffCLI](../../../cmd/handoff_test.go#L168) | 通过 |
| [S04](../acceptance.md#record-s04) | [A 开始转交时仍有未兑换邀请、待批准请求与已入组成员](../../../docs/tailcat.md#s04) | 交接准备立即关窗，取消后可重新发起配对 | 未完成的普通、替换和迁移申请或邀请不能复用 | [TestTailcatHandoffNearby](../../../cmd/handoff_test.go#L200)<br>[TestHandoffCancel](../../../internal/group/handoff_test.go#L120)<br>[TestHandoffDelayedPresentations](../../../internal/group/handoff_test.go#L283)<br>[TestTailcatMigrationReviewEnds](../../../internal/netx/remote_migration_test.go#L420)<br>[TestTailcatMigrationHandoff](../../../internal/netx/migration_handoff_test.go#L20) | 通过 |
| [S05](../acceptance.md#record-s05) | [A 交出管理权后断网，两端分别重启](../../../docs/tailcat.md#s05) | 重启沿原提议续办，间隙内原成员仍能同步 | 接任前双方都不能改名单，丢回执不恢复旧权限 | [TestTailcatHandoffGap](../../../internal/netx/handoff_test.go#L154)<br>[TestHandoffResume](../../../internal/group/handoff_test.go#L35) | 通过 |
| [S06](../acceptance.md#record-s06) | [B 已接任，A 只联系得到 C（Q64）](../../../docs/tailcat.md#s06) | C 代转匹配的接任记录后 A 可退组或卸载 | 缺回执、异组或另一提议均不能解除限制 | [TestTailcatSuccessionRelay](../../../internal/netx/succession_test.go#L92)<br>[TestSuccessionThirdPartyRelay](../../../internal/group/succession_test.go#L100)<br>[TestTailcatUninstallHandoff](../../../internal/netx/uninstall_test.go#L96) | 通过 |
| [S07](../acceptance.md#record-s07) | [交接不可取消后 B 永久损坏（Q44）](../../../docs/tailcat.md#s07) | 不可撤销后可显式重建，迟到交接只影响旧组 | 临时断网不能恢复原管理权 | [TestTailcatRebuildReleased](../../../internal/netx/rebuild_test.go#L169)<br>[TestTailcatRebuildLateTransfer](../../../internal/netx/rebuild_test.go#L205)<br>[TestRebuildCLI](../../../cmd/rebuild_test.go#L18) | 通过 |
| [S08](../acceptance.md#record-s08) | [C 离线期间 A → B → D，两位前任均离线（Q48）](../../../docs/tailcat.md#s08) | 第三方代转两段连续交接，C 核验后采用 D 的名单 | 拒绝前任以旧身份签署的更高版本 | [TestTailcatSuccessionRelay](../../../internal/netx/succession_test.go#L92)<br>[TestSuccessionRejectsFormerAdministrator](../../../internal/group/succession_test.go#L250) | 通过 |
| [S09](../acceptance.md#record-s09) | [C 只收到 B → D，或第一段属于其他组（Q48、Q53）](../../../docs/tailcat.md#s09) | 补齐完整同组证明后解除阻塞，保留原暂停 | 缺首段或首段异组时只阻断受影响对端 | [TestSuccessionGapOnlyHoldsSender](../../../internal/group/succession_test.go#L175)<br>[TestTailcatSuccessionRelay](../../../internal/netx/succession_test.go#L92) | 通过 |
| [S10](../acceptance.md#record-s10) | [同一次交接同时存在可信的 B → D 和 B → E（Q53）](../../../docs/tailcat.md#s10) | 可信分叉跨重启仍阻塞，须明确重建 | 高版本、多方代转不能选边，无效记录不构成可信冲突 | [TestTailcatSuccessionFork](../../../internal/netx/succession_test.go#L189)<br>[TestSuccessionConflictPersistsAndBlocksSync](../../../internal/group/succession_test.go#L27) | 通过 |
| [S11](../acceptance.md#record-s11) | [A 尝试直接退组](../../../docs/tailcat.md#s11) | 多人组先转交，单人确认结束后保留历史 | 其他成员全离线也不能直接退组 | [TestAdminExitOfflineRoster](../../../cmd/group_boundaries_test.go#L18)<br>[TestEndGroup](../../../cmd/group_test.go#L296)<br>[TestAdministratorExitPanel](../../../internal/tui/devices_test.go#L413) | 通过 |
| [S12](../acceptance.md#record-s12) | [A 遗失，B 保留数据重建组](../../../docs/tailcat.md#s12) | B 明确重建后保留离线历史，新旧组各自同步 | 不能自动接管 A 或恢复旧组连接 | [TestTailcatRebuildLostAdmin](../../../internal/netx/rebuild_test.go#L43)<br>[TestRebuildDrainAndRestart](../../../internal/group/rebuild_test.go#L82) | 通过 |
| [S13](../acceptance.md#record-s13) | [B 持有旧组第 3 版名单，C 带来第 5 版和离线修改（Q43）](../../../docs/tailcat.md#s13) | 从第 3 版核验至第 5 版，双方确认后断旧组再合并 | 确认前不能登记或传待办 | [TestTailcatMigrationHistory](../../../internal/netx/migration_test.go#L52)<br>[TestMigrationEvidence](../../../internal/group/migration_test.go#L58) | 通过 |
| [S14](../acceptance.md#record-s14) | [C 提供第 5 版，但已知第 6 版移除 C，或同版名单冲突（Q43）](../../../docs/tailcat.md#s14) | 任一方已知第 6 版移除或同版冲突时拒绝迁移 | 异组、缺交接证明、仅有名单或取消均不合并 | [TestTailcatMigrationRemoval](../../../internal/netx/migration_test.go#L220)<br>[TestMigrationDifferentSignedRosters](../../../internal/group/migration_test.go#L304)<br>[TestTailcatMigrationEvidence](../../../internal/netx/migration_test.go#L364)<br>[TestTailcatMigrationCancel](../../../internal/netx/migration_test.go#L162) | 通过 |
| [S15](../acceptance.md#record-s15) | [B 与 C 异地，B 重建后开启迁移核验窗口（Q50、Q55）](../../../docs/tailcat.md#s15) | 一次私传入口，双方核对同一期限，确认后才合并 | 仅持入口或普通邀请不足。异网双机见原记录 | [TestTailcatMigrationSlowRelay](../../../internal/netx/remote_migration_test.go#L25)<br>[TestTailcatMigrationReviewEnds](../../../internal/netx/remote_migration_test.go#L420)<br>**扩展** [TestS15](../../../cmd/s15_test.go#L29) | 通过 |
| [S16](../acceptance.md#record-s16) | [已签发迁移邀请，兑换前获知旧身份被移除、证明冲突或目标改变（Q56）](../../../docs/tailcat.md#s16) | B 或 C 先获知移除、冲突、目标变化时均拒绝兑换 | 不增员、不传历史，已断开旧组时保持独立 | [TestTailcatMigrationRecheck](../../../internal/netx/remote_migration_test.go#L138)<br>[TestMigrationLateProofDuringDrain](../../../internal/group/remote_migration_test.go#L84) | 通过 |
| [S17](../acceptance.md#record-s17) | [C 断开旧组后断网并重启（Q51）](../../../docs/tailcat.md#s17) | 轮换前、未送达或丢回复时重启，原申请只登记一次 | 不得重连旧组，未核实无结果时不能重发 | [TestTailcatMigrationResumeBeforeSend](../../../internal/netx/migration_recovery_test.go#L17)<br>[TestTailcatMigrationRecovery](../../../internal/netx/migration_recovery_test.go#L61) | 通过 |
| [S18](../acceptance.md#record-s18) | [已兑换但响应丢失，新组离线，C 取消迁移（Q57）](../../../docs/tailcat.md#s18) | 原登记成功但回包丢失，离线取消后保持独立 | 本机取消不能撤销远端登记，迟到响应不能恢复同步 | [TestTailcatMigrationRecovery](../../../internal/netx/migration_recovery_test.go#L61)<br>[TestTailcatMigrationCancelDuringRecovery](../../../internal/netx/migration_recovery_test.go#L227)<br>[TestMigrationRecoveryPanel](../../../internal/tui/migration_test.go#L109) | 通过 |
| [S19](../acceptance.md#record-s19) | [B 重建后把管理权交给 D，C 还没有兑换（Q58）](../../../docs/tailcat.md#s19) | D 重启后可独立重新核验 C，旧邀请失效 | 不转交旧连接或已登记的兑换结果 | [TestTailcatMigrationHandoff](../../../internal/netx/migration_handoff_test.go#L20)<br>[TestTailcatMigrationHandoffDelivery](../../../internal/netx/migration_handoff_test.go#L94)<br>[TestMigrationHandoffProof](../../../internal/group/migration_handoff_test.go#L12) | 通过 |
| [S20](../acceptance.md#record-s20) | [开窗第 4 分钟签发，第 8 分钟兑换（Q61）](../../../docs/tailcat.md#s20) | 第 4 分钟签发、第 8 分钟兑换，按成功时间保留结果 | 第 9 分钟整拒绝。取消、重启或交接需重新核验 | [TestTailcatMigrationDeadlines](../../../internal/netx/remote_migration_test.go#L294)<br>[TestTailcatMigrationReviewEnds](../../../internal/netx/remote_migration_test.go#L420)<br>[TestMigrationDeadlineAtRedemption](../../../internal/group/remote_migration_test.go#L44) | 通过 |
| [S21](../acceptance.md#record-s21) | [C 取消后旧结果到期，新组仍有该条登记（Q62）](../../../docs/tailcat.md#s21) | 原结果到期后，重验同一副本并明确替换，不增员 | 尚可取回、目标已移除或被替换时拒绝 | [TestMigrationRecoveryRetention](../../../internal/group/migration_recovery_test.go#L97)<br>[TestMigrationRecoveryChangedTarget](../../../internal/group/migration_recovery_test.go#L159)<br>[TestTailcatMigrationRecovery](../../../internal/netx/migration_recovery_test.go#L61) | 通过 |
| [S22](../acceptance.md#record-s22) | [G₀ → G₁ → G₂ 连续重建，C 一直属于 G₀（Q52）](../../../docs/tailcat.md#s22) | 仅直接前组可迁移，空目录可另行加入 | 不允许跨两次重建带入原目录 | [TestTailcatMigrationOneGeneration](../../../internal/netx/migration_test.go#L279)<br>[TestMigrationHandoffProof](../../../internal/group/migration_handoff_test.go#L12) | 通过 |
| [S23](../acceptance.md#record-s23) | [B 主动退组或被移除，离组期间产生修改，再用原目录回到原组](../../../docs/tailcat.md#s23) | 退组或被移除后重配，沿原序号合并离组修改 | 离组期间不传待办，本机退组不改对方名单 | [TestTailcatRejoin](../../../cmd/rejoin_test.go#L21)<br>[TestTailcatNearbyRejoin](../../../cmd/rejoin_test.go#L225)<br>[TestRejoinReceiptAfterRestart](../../../internal/api/delivery_test.go#L411) | 通过 |
| [S24](../acceptance.md#record-s24) | [A 仍列有 B₁，B 用原副本重配（Q42、Q49）](../../../docs/tailcat.md#s24) | 远程或附近明确替换，成员数不变，原操作序号连续 | 普通邀请不能覆盖旧身份，并发申请不能重复登记 | [TestTailcatReplacement](../../../cmd/replace_test.go#L13)<br>[TestReplacementAdmission](../../../internal/group/replace_test.go#L34)<br>[TestReplacementCompetingApplications](../../../internal/group/replace_test.go#L295) | 通过 |
| [S25](../acceptance.md#record-s25) | [C 误用 B₁ 的替换邀请，或兑换前 B₁ 被移除、已换成 B₂（Q42）](../../../docs/tailcat.md#s25) | 错人、先移除或先替换时拒绝，保留当时名单 | 不得改为新增成员或跟随替换后的身份 | [TestTailcatReplacement](../../../cmd/replace_test.go#L13)<br>[TestReplacementRecovery](../../../internal/api/delivery_test.go#L493)<br>[TestReplacementAdmission](../../../internal/group/replace_test.go#L34) | 通过 |
| [S26](../acceptance.md#record-s26) | [原副本证明仍在、缺失、已发现副本冲突（Q49）](../../../docs/tailcat.md#s26) | 原证明只供重新核验，新目录可独立加入 | 单凭证明不能同步，缺件或已知冲突不能认领旧身份 | [TestTailcatRejoinBoundaries](../../../cmd/rejoin_test.go#L137)<br>[TestRejoinAfterDetectedConflict](../../../cmd/rejoin_test.go#L279)<br>[TestRejoinProof](../../../internal/group/rejoin_test.go#L12) | 通过 |
| [S27](../acceptance.md#record-s27) | [新增电脑、原地升级、发现冲突各走一次](../../../docs/tailcat.md#s27) | 新目录分页补齐，升级保留节点，正常代转去重 | 重复来源或相同向量下的不同历史均阻止合并 | [TestTailcatUpgradeAndRelay](../../../cmd/offline_member_test.go#L204)<br>[TestTailcatRelayMultiPage](../../../internal/netx/offline_member_test.go#L131)<br>[TestTailcatDuplicateOrigin](../../../cmd/offline_member_test.go#L149)<br>[TestTailcatDivergentPrefix](../../../internal/netx/offline_member_test.go#L195) | 通过 |
| [S28](../acceptance.md#record-s28) | [两端各有历史，或一端已在另一个组](../../../docs/tailcat.md#s28) | 邀请与加入前提示双向分享，配对后核对两份历史 | 跨组拒绝不改变任一组，也不消耗邀请 | [TestOrdinaryJoinHistoryBoundary](../../../cmd/group_boundaries_test.go#L104)<br>[TestOrdinaryInvitationWarnings](../../../internal/tui/devices_test.go#L444) | 通过 |
| [S29](../acceptance.md#record-s29) | [同机两个状态目录指向同一个本地端口](../../../docs/tailcat.md#s29) | 复核目录、锁和实例，端口易主后旧请求失效 | 错目录不能加入、邀请、暂停、移除或停服 | [TestReplicaPortReuse](../../../cmd/replica_test.go#L106)<br>[TestUnverifiedPort](../../../cmd/replica_test.go#L40)<br>[TestPauseCLI](../../../cmd/pause_test.go#L176) | 通过 |
| [S30](../acceptance.md#record-s30) | [两台机器名相同的设备同时开放局域网窗口，或 Wi-Fi 隔离组播](../../../docs/tailcat.md#s30) | 同名窗口核对、撤回、空扫描和私密邀请回退 | 回环隔离不证明 Wi-Fi 接入点隔离 | [TestDiscoveryWire](../../../internal/discovery/mdns_test.go#L21)<br>[TestTailcatNearby](../../../cmd/nearby_test.go#L57)<br>[TestTailcatNearbyRejection](../../../cmd/nearby_test.go#L295)<br>**扩展** [TestS30](../../../cmd/s30_test.go#L181)<br>**扩展** [TestS30UnseenRefusal](../../../cmd/s30_test.go#L378) | 部分通过 |
| [S31](../acceptance.md#record-s31) | [仅打开局域网窗口，核对码不一致、取消或默认 5 分钟到期](../../../docs/tailcat.md#s31) | 核对并批准后关窗，只能成功一次 | 错码、未批准、取消及到期均拒绝。实等五分钟见原记录 | [TestNearbyBindingAndDeadline](../../../internal/group/nearby_test.go#L43)<br>[TestTailcatNearbyRejection](../../../cmd/nearby_test.go#L295)<br>[TestTailcatNearby](../../../cmd/nearby_test.go#L57) | 通过 |
| [S32](../acceptance.md#record-s32) | [只打开远程邀请，两台设备尝试兑换同一邀请](../../../docs/tailcat.md#s32) | 普通邀请不广播，两台并发兑换至多一次成功 | 取消、到期及重复兑换拒绝，邀请不得写入公开输出 | [TestOrdinaryInvitation](../../../cmd/group_test.go#L635)<br>[TestInvitationExpiryAndIssuerValidation](../../../internal/group/invite_test.go#L10)<br>[TestGroupPrivacy](../../../cmd/group_test.go#L543)<br>[TestTailcatNearby](../../../cmd/nearby_test.go#L57) | 通过 |
| [S33](../acceptance.md#record-s33) | [邀请成功兑换后丢失响应，或兑换前签发端重启](../../../docs/tailcat.md#s33) | 丢回复后仅原副本的同一申请可取回 | 其他申请不能取回，兑换前签发端重启使旧邀请失效 | [TestRecoveryAfterLostResponse](../../../internal/api/delivery_test.go#L203)<br>[TestIssuerRestartBeforeRedemption](../../../internal/api/delivery_test.go#L333)<br>[TestResultBoundToReplicaAndApplication](../../../internal/group/result_test.go#L50) | 通过 |
| [S34](../acceptance.md#record-s34) | [兑换成功后签发服务重启，原邀请已过 5 分钟](../../../docs/tailcat.md#s34) | 邀请到期后仍按原成功期限取回，清理不删登记 | 确认或满 24 小时后不能再取，旧回执不恢复已移除资格 | [TestRecoveryAtDeadline](../../../internal/api/delivery_test.go#L271)<br>[TestResultsSurviveLaterRosterAndConcurrentReads](../../../internal/group/result_test.go#L132)<br>[TestRemovedRecoveryAfterRestart](../../../internal/api/delivery_test.go#L375) | 通过 |
| [S35](../acceptance.md#record-s35) | [C 的兑换响应丢失，A 已把管理权交给 B（Q45）](../../../docs/tailcat.md#s35) | 交接后由原签发者交付，无法联系时由接任者核对重配 | 取回不改名单、不续期，移除仍生效 | [TestTailcatHandoffRecovery](../../../internal/netx/handoff_test.go#L15)<br>[TestHandoffResult](../../../internal/group/handoff_test.go#L193)<br>[TestHandoffAbandonedRegistration](../../../internal/group/handoff_test.go#L507) | 通过 |
| [S36](../acceptance.md#record-s36) | [B 离线时 A 批准 C，随后 A 下线，C 首次联系 B](../../../docs/tailcat.md#s36) | B 核验并保存新版名单后，C 无须重新配对即可同步 | 异组、错误签名、身份不符或旧材料不授权 | [TestTailcatFirstContact](../../../internal/netx/offline_member_test.go#L38)<br>[TestTailcatOfflineAdmin](../../../cmd/offline_member_test.go#L53) | 通过 |
| [S37](../acceptance.md#record-s37) | [C 仅连上 B 的名单验证实例](../../../docs/tailcat.md#s37) | 核验实例只处理核验，广播只带临时入口 | 不得通过核验端传待办或让未知成员进入同步端 | [TestTailcatEntranceIsolation](../../../internal/netx/tailcat_test.go#L170)<br>[TestDiscoveryWire](../../../internal/discovery/mdns_test.go#L21) | 通过 |
| [S38](../acceptance.md#record-s38) | [已获授权的成员使用正常同步实例](../../../docs/tailcat.md#s38) | 授权同步端允许拉取、推送和区间读取 | 拒绝本机管理、读写、来源、事件、网页和关停请求 | [TestTailcatEntranceIsolation](../../../internal/netx/tailcat_test.go#L170)<br>[TestOriginHistoryLocalOnly](../../../internal/api/origins_test.go#L14) | 通过 |
| [S39](../acceptance.md#record-s39) | [两台电脑重启且 DERP 不可达，随后恢复网络](../../../docs/tailcat.md#s39) | 受控中继不可达时仍可编辑，恢复后自动合并 | 真机仍缺组播可达、DERP 不可达时双端重启与恢复前零接触 | [TestTailcatRestoreRelay](../../../cmd/reconnect_test.go#L52)<br>[TestTailcatReconnectOneWay](../../../internal/netx/reconnect_test.go#L16)<br>**扩展** [TestS39](../../../cmd/s39_test.go#L420)<br>**扩展** [TestS39OutageContact](../../../cmd/s39_test.go#L548)<br>**切换** [TestS39Switch](../../../test/s39_switch_test.go#L18) | 部分通过 |
| [S40](../acceptance.md#record-s40) | [B 未收到移除 C 的名单，先收到 C 的修改](../../../docs/tailcat.md#s40) | B 知悉移除后断开 C，已收到的修改仍可按原来源转交 | 旧名单不能恢复授权，在途传输须停止 | [TestTailcatRemoveKeepsRelayedHistory](../../../cmd/revoke_test.go#L77)<br>[TestTailcatRemoveDuringPull](../../../internal/netx/revoke_test.go#L180)<br>[TestTailcatRemoveIdleAndRedial](../../../internal/netx/revoke_test.go#L24) | 通过 |
| [S41](../acceptance.md#record-s41) | [C 离线归来，其他成员已拒绝 C](../../../docs/tailcat.md#s41) | 区分未能连接和已核实移除，两种状态均可编辑及退组 | 重启或取回原回执不恢复资格 | [TestTailcatLeaveLocally](../../../cmd/revoke_test.go#L152)<br>[TestTailcatRemovedReceipt](../../../internal/netx/revoke_test.go#L142) | 通过 |
| [S42](../acceptance.md#record-s42) | [A 移除 C 后，B 只能联系 D](../../../docs/tailcat.md#s42) | D 代转 B 执行移除后的确认，重复代转不重复计数 | 只取得名单或传输成功不能证明移除已执行 | [TestTailcatRosterAckRelay](../../../internal/netx/roster_ack_test.go#L31)<br>[TestTailcatContactIsNotConfirmation](../../../internal/netx/roster_ack_test.go#L79) | 通过 |
| [S43](../acceptance.md#record-s43) | [第 6 版移除 C₁，B 直接确认第 8 版（Q54）](../../../docs/tailcat.md#s43) | 第 8 版确认可证明第 6 版的指定移除 | 成员身份、名单延续或执行依据缺一项均不计 | [TestRosterAckEvidence](../../../internal/group/ack_test.go#L44)<br>[TestTailcatRosterAckRestart](../../../cmd/roster_ack_test.go#L44) | 通过 |
| [S44](../acceptance.md#record-s44) | [名单多次变更并重启，旧邀请和兑换结果已过期（Q59）](../../../docs/tailcat.md#s44) | 过期清理和重启仍可逐次追溯原移除身份及确认版本 | 旧凭据不复活，后续变更不继承旧确认 | [TestTailcatRosterAckRestart](../../../cmd/roster_ack_test.go#L44)<br>[TestRosterAckEvidence](../../../internal/group/ack_test.go#L44)<br>[TestScheduledResultExpiry](../../../internal/group/result_test.go#L191) | 通过 |
| [S45](../acceptance.md#record-s45) | [B 暂停 C，随后暂停全部并重启](../../../docs/tailcat.md#s45) | 逐台暂停可经第三方转交，全局暂停仍更新名单 | 重启保留两层设置，单独解除一层不越过另一层 | [TestTailcatPause](../../../cmd/pause_test.go#L40)<br>[TestTailcatPauseRosterOnly](../../../internal/netx/pause_test.go#L92)<br>[TestTailcatPauseInFlight](../../../internal/netx/pause_test.go#L129)<br>[TestTailcatPauseInterruptedPush](../../../internal/netx/pause_test.go#L190) | 通过 |
| [S46](../acceptance.md#record-s46) | [B 暂停 C 后 C 换身份重新入组（Q47）](../../../docs/tailcat.md#s46) | 原副本换身份后仍暂停，手动恢复才传输 | 同名同地址的新目录不继承暂停，两者均不继承原确认 | [TestTailcatReplacementPause](../../../cmd/replace_test.go#L141) | 通过 |
| [S47](../acceptance.md#record-s47) | [带旧账号和 IP 的副本升级，随后在线、离线各写一条操作](../../../docs/tailcat.md#s47) | 旧账号和地址原样转交，离线与地址刷新后的操作逐条保留来源 | 合成地址与本机回环，不能证明真实跨网地址变化 | [TestOriginMetadataKeepsLegacyFieldsAndSeparatesTunnelAddresses](../../../internal/core/core_test.go#L54)<br>[TestTailcatUpgradeAndRelay](../../../cmd/offline_member_test.go#L204)<br>[TestTailcatNearbyOriginRefresh](../../../cmd/nearby_test.go#L202)<br>[TestPublicCandidatesOnlyUseLocalGlobalIPs](../../../internal/netx/origin_test.go#L34) | 已通过（合成与本机范围） |
| [S48](../acceptance.md#record-s48) | [两个常驻实例均有地址、仅一个可用或均不可用（Q46）](../../../docs/tailcat.md#s48) | 分别记录同步和核验地址，四种可用组合缺哪项留空哪项 | 临时地址不可写入常驻字段，四种组合限合成数据 | [TestNodeInfoWithAddressesKeepsFourAvailabilityStates](../../../internal/netx/origin_test.go#L52)<br>[TestOriginInfoRefreshesAfterPersistentTailcatStarts](../../../internal/netx/origin_integration_test.go#L12) | 已通过（合成与本机范围） |
| [S49](../acceptance.md#record-s49) | [10 台设备各自产生修改，部分离线后陆续重连](../../../docs/tailcat.md#s49) | 十副本分批重连，逐台核对名单、向量、待办和历史 | 本机检查连接复用、并发上限和离线退避，未用十台实机 | [TestBoundedFanout](../../../test/schedule_test.go#L104)<br>[TestOfflineBackoff](../../../test/schedule_test.go#L45)<br>**扩展** [TestS49](../../../cmd/scale_test.go#L124)<br>**扩展** [TestS49RetryTraffic](../../../internal/netx/scale_test.go#L70) | 通过 |
| [S50](../acceptance.md#record-s50) | [full 原地升级、lite 手动重装，各自沿用原目录](../../../docs/tailcat.md#s50) | 旧 full 原地升级，旧 lite 手动重装，沿用原目录和历史 | rc.1 在 [Mac](23-release-candidate-evidence.md#s50-public-rc1) 和 [Windows、Ubuntu](23-release-candidate-evidence.md#s50-public-native) 完成双路径，后两台各有反例。[rc.3 实机验收](23-release-candidate-evidence.md#s50-rc3)已通过两台双路径、首次诊断与快速停服。断电和完整审计未验 | [TestInstallerRejectsLegacyLite](../../../test/release_test.go#L40)<br>[TestUpdateManaged](../../../internal/update/installation_test.go#L51)<br>**指定候选** [TestReleaseCandidate](../../../test/release_candidate_test.go#L27)<br>**s50** [TestS50Legacy](../../../test/s50_darwin_test.go#L407)<br>**s50** [TestS50ManagedReplacement](../../../test/s50_update_darwin_test.go#L144)<br>**s50** [TestS50ManagedOriginal](../../../test/s50_update_darwin_test.go#L266) | 待验 |
| [S51](../acceptance.md#record-s51) | [多人组管理设备、唯一成员和交接中设备分别尝试删除目录（Q60）](../../../docs/tailcat.md#s51) | 多人组先转交，单人先确认结束，交接中保留数据 | `--yes`、错误接任回执均不能绕过限制 | [TestUninstallAdmin](../../../cmd/uninstall_test.go#L96)<br>[TestUninstallKeepData](../../../cmd/uninstall_test.go#L139)<br>[TestUninstallKeepTransfer](../../../cmd/uninstall_test.go#L348)<br>[TestTailcatUninstallHandoff](../../../internal/netx/uninstall_test.go#L96) | 通过 |
| [S52](../acceptance.md#record-s52) | [普通成员删除目录，管理设备保留数据卸载后重装（Q60）](../../../docs/tailcat.md#s52) | 普通成员删除不改远端名单，保留目录重开后复核原资格 | 不恢复已移除权限，不删除外部提醒或其他副本 | [TestUninstallMember](../../../cmd/uninstall_test.go#L40)<br>[TestUninstallKeepData](../../../cmd/uninstall_test.go#L139)<br>**s50** [TestS50Uninstall](../../../test/s50_clients_darwin_test.go#L507) | 通过 |
| [S53](../acceptance.md#record-s53) | [本地端口属于另一目录、停服无法确认、组状态不可读（Q63）](../../../docs/tailcat.md#s53) | 错端口、无法确认停服、组记录不可读均保留目录 | `--yes` 不能绕过限制，过期确认不能停止替换后的服务 | [TestUninstallSafety](../../../cmd/uninstall_test.go#L208)<br>[TestUninstallReplacedDirectory](../../../cmd/uninstall_test.go#L293)<br>[TestUninstallReplacedService](../../../cmd/uninstall_test.go#L323)<br>[TestStopRequiresConfirmedExit](../../../cmd/replica_test.go#L193) | 通过 |

### 扩展测试的辅助检查

扩展组另有 8 项顶层通过，验证的是测试环境、进程退出和路径观测，不能独立证明场景成功。

- S15、S30、S39 的对端进程管理用例包括 [TestS15WorkerLifecycle](../../../cmd/s15_test.go#L174)、[TestS30WorkerLifecycle](../../../cmd/s30_test.go#L376)、[TestS39WorkerLifecycle](../../../cmd/s39_test.go#L546)。
- S39 的配置与传输条件由 [TestS39Configuration](../../../cmd/s39_test.go#L581)、[TestS39TransportOverrides](../../../cmd/s39_test.go#L606) 核对。[TestS39WatchPath](../../../cmd/s39_test.go#L560)、[TestS39PathEvidence](../../../internal/netx/s39_test.go#L12)、[TestS39ControlPathExcluded](../../../internal/netx/s39_test.go#L61) 分别检查路径中断、身份及流量连续性、排除控制连接。

## S50 设计与复验入口

[rc.3 两台实机结果](23-release-candidate-evidence.md#s50-rc3)覆盖旧 full 和 lite 的选择、安装、离网只读、明确转换与配对。首次缺锁诊断 8/8、立即停服 24/24，重启后两端均为 8/8。[驱动与命令](23-release-candidate-evidence.md#s50-rc3-replay)对应 `TestS50PublicRC3`。[开发版回归](23-release-candidate-evidence.md#s50-development)与 rc.3 的实跑结果分开记录。

下表按已确认题号归类，方便定位每一组正反例。具体选择与边界保留在 [交接记录](../../../HANDOFF.md) 中，正式验收仍需逐项保留受验程序、命令、环境、观察与反例。表中的测试名是源码回归入口。已取得[合并后原件](23-release-candidate-evidence.md#t23-materials)与[实机专项结果](23-release-candidate-evidence.md#s50-native-results)。`TestS50Native` 为独立验收包的测试，不计入四套全仓名单。

| 已确认题号 | 重点复验 | 本机入口与仍缺的证据 |
| --- | --- | --- |
| Q1–24 | 单版本、两种旧版升级、严格启动与离网保护 | TestOfflineProtection、TestS50Legacy。旧正式程序均已核验。三平台已实测公开 rc.1 升级、转换、配对和重启。[Ubuntu 立即停服超时](23-release-candidate-evidence.md#s50-ubuntu-stop)在 rc.3 六轮均未复现 |
| Q25–49 | 旧字段、连续前缀、登录材料隔离、附件与升级副作用 | TestConversionHistory、TestReleaseCandidate、TestS50Legacy。沙箱禁止读取合成登录文件。新增信号检查覆盖合成目录、非回环 IP 和指定套接字，Windows 用独占句柄保护合成标记，Ubuntu 用目录事件观察。仍缺完整访问审计 |
| Q50–79 | 绑定实例、程序锁、维护、诊断返回码、异常停写 | TestMaintenanceDoctor、TestOfflineProtectionRuntime。TestS50StartReplacement 已测启动等待期间相同字节替换，三平台实机已核对 rc.1 共用程序锁。rc.1 的 [Windows 首次离线检查](23-release-candidate-evidence.md#s50-first-doctor)误报，rc.3 缺锁时 4/4 成功且不建锁。缺真实断电 |
| Q80–109 | 受管理安装、维护身份、部分成功和未收到响应 | TestUpdateManaged、TestMaintenanceLifecycle、TestSubmissionLostResponseAndConflict。[转换进程中断](23-release-candidate-evidence.md#s50-conversion)已测准备目录发布失败、封存前替换失败及身份替换前 SIGKILL。缺实际断电 |
| Q110–139 | 三端发送前留证、回执隔离、结束和显式重试 | TestSubmissionCLI、TestSubmissionPanel、Web submission.test.js。缺正式三端互操作 |
| Q140–169 | 首次授权、阶段、原历史、维护换代和节点身份 | TestConversionMatrix、TestResetRejects、TestResetChain。[原件异常与复位](23-release-candidate-evidence.md#s50-conversion)已测九类本机夹具。缺真实用户原件的独立人工恢复记录 |
| Q170–192 | 意图、未知结果、旧代次只读、结束与未执行的区别 | TestRecoveryControl、TestMaintenanceBusinessRecovery、TestResetInterruptions。已测日志追加受阻后终止真实后台及维护中控制行已追加、核验头替换失败。缺刷盘中断与真实断电 |
| Q193–214 | 选择副本、续办、版本连续、跨实例资格失效 | TestUpgradeFormatCommand、TestSubmissionTwoWindows。[TestS50LegacySharedProgram](23-release-candidate-evidence.md#s50-shutdown) 在 macOS 同一受管理程序下验证错端口、旧确认失效、单副本转换与另一实例继续写入。[另两台实机](23-release-candidate-evidence.md#s50-native-results)已测错误副本拒绝续办及离线替换 |
| Q215–245 | 来源扩展与替换、封存、计划、重排和输入 | TestConversionHistory、TestConversionSealed、Web input.test.js。已测[接纳与封存后变化](23-release-candidate-evidence.md#s50-conversion)。缺正式受验包三端复测 |
| Q246–261 | 六种阶段组合、删除依据、旧计划缺失、未归属 | TestConversionMatrix、TestResetChain。[真实候选进程](23-release-candidate-evidence.md#s50-conversion)已测六种合法组合，另以原文件构造十种冲突。缺断电和正式受验包跨端复核 |
| Q262–284 | 受理前拒绝、持久绑定、跨来源恢复和旧拒绝 | TestRecoveryControl、TestResetSubmissionsCommand。TestS50Interrupted 复验业务成功回执的中断。TestS50TerminalRecovery 复验版本 0 拒绝与先到结束的两处中断，缺真实断电 |
| Q285–304 | 分页重排、进度与初始条件、客户端记录、时钟 | TestSubmissionPanelNavigation、TestClockGuardGapRecheck。已测本机共享与独立存储交错，仍缺外部用户与实机 |
| Q305–318 | 选版、输入原文、历史游标、目录及损失确认 | TestUpdateMetadata、TestUninstallClientLoss、TestUninstallServerLoss。已用旧标签与候选复验选包。三平台原版已实测公开 rc.1 选包，Windows、Ubuntu 另测 rc.3 |
| Q319–328 | 回拨、跨来源推进、版本能力、换源、候选原件 | TestClockGuardDurableRefusal、TestProgressDuplex、TestUpdateManaged。原来源重取和冲突见[受管理安装](23-release-candidate-evidence.md#s50-managed)，已核验[受验原件](23-release-candidate-evidence.md#t23-materials)和三平台共用锁。三平台均已验 rc.1 公开源 |
| Q329–335 | 未决结束、发送和清理、逐字输入、字节边界、目录嵌套及未知旧结果 | Web history.test.js、TestUninstallScope、TestResetSubmissionsCommand。已测 Chromium 重启、同源双页及独立配置，缺外部用户与 Windows 目录实测 |
| Q336–340 | 时钟拒绝、缓存、双向同步、完整消息字节数 | TestClockGuardGapRecheck、TestProgressExactEncoding、TestProgressDuplex。[旧标签实际大响应与候选双向实测](23-release-candidate-evidence.md#s50-wire)已做。[停服修复后](23-release-candidate-evidence.md#s50-shutdown) TestS50LegacySync 连续 24 轮通过。未测跨版网络互联，旧版无新版组授权协议 |
| Q341 | 只检查元数据，安装时重新验包 | TestUpdateMetadata、TestUpdateCommand、TestS50ManagedReplacement。仅检查不下载、不停服。安装时拒绝错误内嵌版本 |
| Q342 | 已确认来源、单次查询授权与安装换源 | TestUpdateManaged、TestS50ManagedReplacement。拒绝时零请求，`--force` 不代答。中断后只认原任务 |
| Q343 | 共用程序运行锁与兼容能力 | TestCapabilityFloor、TestUpdateManaged 用合成能力验证缩减拒绝。TestS50ManagedReplacement 和 [TestS50Native](23-release-candidate-evidence.md#s50-native-results) 已测 B 运行时不能替换，实际两版能力相同 |
| Q344 | 离线核对、原件、重取与清理 | TestS50ManagedOriginal、TestS50ManagedReplacement、TestUpdateManagedSavedOwnership。[四类原件与四处中断](23-release-candidate-evidence.md#s50-managed)含同内容异文件拒绝及只清标记不重装。Windows 和 Ubuntu 已实测异文件保留与原文件复位后离线续办 |
| Q345–346 | 文件绑定、正反例与验收边界 | TestReleaseCandidate 指定 rc.1 后单独通过。[干净受验提交与四附件](23-release-candidate-evidence.md#t23-materials)已绑定，三平台锁与离线替换实测通过。三平台均已验 rc.1 公开源。[rc.3 原件及两台实测](23-release-candidate-evidence.md#s50-rc3)单列，仍缺完整验收与独立审阅 |

## 本机复验入口

复核本地候选时先匹配[程序与构建记录](23-release-candidate-evidence.md#s50-managed-recheck)。[旧标签演练](23-release-candidate-evidence.md#s50-local)区分原标签程序、旧 CLI 适配程序和合成的共有历史。各节只证明当时的本地行为，表中原场景状态保持不变。

### 受管理安装

[Q341–344 本批命令与中英文观察](23-release-candidate-evidence.md#s50-managed)区分封闭响应下的更新器、真实回环停服和候选 CLI 离线续办。专用副本归属冲突不能以另给原件或重取绕过。已完成安装而仅余清理标记时，续办只清理，不重新安装。该批仅做本机替换。合并后补测了[三平台离线替换](23-release-candidate-evidence.md#s50-native-results)，后续公开源实测见上表。

### 首次转换和恢复

[中英文复验步骤、程序绑定与观察结果](23-release-candidate-evidence.md#s50-conversion)使用同一批本地程序。该批未测原发布附件、完整访问审计、真实断电和其他平台运行。合并后两台实机均已完成合成历史的显式转换。

| 题号 | 候选进程实测 | 拒绝条件与未测分支 |
| --- | --- | --- |
| Q210–214 | TestS50LegacyConversion 核对正式发布前失败、六处中断、原授权续办和已完成后重入 | 未准备不能续办，正式准备后不能另起授权。TestS50LegacyCompatibleResume 已测同源码不同内嵌版本，缺异版本发布原件 |
| Q215–219、Q230–235 | TestS50LegacyConversionAdjustment 在同次维护内先接纳远端与新来源，再接纳重复和本机追加 | 提示后范围变化、取消、阶段替换失败均不生效。分界按 3、3、4 推进 |
| Q220–223、Q238 | TestS50LegacyConversionLoss 保留损坏材料并移回测试前留存的原文件 | 同内容替换身份、异副本授权、截断及缺件均不放行。不能识别所有原件一起回退 |
| Q236–238、Q246–248 | TestS50LegacyConversionSealed、TestS50LegacyConversionSwitched、TestS50LegacyConversionContradictions 核对见证前后、身份切换后与完成前后 | 六种变化各测两个已封存位置。新身份三个未启用位置拒绝完全重复行。十种矛盾组合由同一转换任务产生的文件构造 |

### 三端交错补验

[发送、容量、分页与恢复边界](23-release-candidate-evidence.md#s50-boundaries)为后续补验，记录同一批本地候选与单独编译的暂停测试进程各自覆盖的范围。该批测试未使用正式受验原件或外平台实机。

[本机复现及候选绑定](23-release-candidate-evidence.md#s50-clients)使用同批 macOS 程序，两种语言分别执行。以下列出本批实际核对的分支。未列出的范围继续按上表补验。

| 题号 | 正例和反例 | 仍缺或另有测试的部分 |
| --- | --- | --- |
| Q295、Q297 | TestS50Shared、TestS50Interrupted 验证整笔成功清理，查无记录、恢复后未发现保留，旧确认不能重建已清理项 | 部分完成与永久拒绝另有 API 和存储回归 |
| Q296、Q298 | TestS50Shared 验证两个进程共用静音、查看、清理。TestS50Uninstall 验证删除副本后外部静音记录仍在 | 实际不同系统用户、保留数据重装 |
| Q299 | TestS50Browser 验证事务中止不发送、双页共享、换端口和独立配置隔离、旧端口换副本、原配置重启 | 浏览器异常崩溃与平台持久性 |
| Q300、Q301 | TestS50Browser、TestS50Shared 验证换客户端可读历史、无服务端依据时只能从原存储查，读取未自动发送 | TestS50Retired 复验 14 页换代、跨代同名和旧结果未知，三端只读 |
| Q302、Q311 | TestS50Browser 验证原版本不能解除新提醒，另一配置只有核对原输入并确认才完成，原端再查结清 | 多设备并发执行授权 |
| Q312–314、Q332 | TestS50Shared、TestS50Browser 覆盖 UTF-8 文件、BOM、换行差异、优先级 0、空白及等价时区 | 非零小数、显式缺字段、非法编码另有输入单测 |
| Q315、Q331 | TestS50Limits 验证 20 条翻页、变化失效及刷新。TestSubmissionHistoryProjection 单独核对稳定排序 | TestS50Progress 已测提交总数和顺序不变、最近一笔进度和时间变化。相同或未知时间、回拨仍限投影测试 |
| Q316 | TestS50Shared、TestS50Uninstall 验证服务停用和副本已删除时本地操作。Web 同源页面可单独清理 | TestS50Browser 的 unreachable 在已打开页面模拟连接拒绝，验证静音、恢复和清理。未测离线冷启动 |
| Q329 | TestS50Browser 验证未决结束保留重试动作、阻止同源再发，独立存储可按服务端当前状态执行 | 较高版本明确未执行另有 TestTwoWindows |
| Q330 | TestS50Browser 验证先清理、后标记，先标记、旧清理，重新确认和旧结束。TestS50Shared 核对 CLI 发送前标记 | TestS50Send 用临时编译的发送进程和原候选清理进程查证两种顺序及两处退出，未对原候选本身插入暂停 |
| Q333 | TestS50Limits 核对 CLI、网页恰好 1 MiB 及多一字节 | TestS50Limits 增加 TUI 同边界及原草稿修正。TestS50RequestLimits 覆盖绑定 API 的四条路径恰好 2 MiB 和多一字节 |
| Q334、Q335 | TestS50Uninstall 核对静音损失确认、子副本拒绝、保留数据停服、并列副本不受影响 | 未知旧结果和确认期间变化另有卸载回归，缺 Windows 实机 |

## 后续取证顺序

[Mac](23-release-candidate-evidence.md#s50-public-rc1) 和 [Windows、Ubuntu](23-release-candidate-evidence.md#s50-public-native) 已完成 rc.1 两条升级路径。Windows、Ubuntu 另已完成[rc.3 实机验收](23-release-candidate-evidence.md#s50-rc3)。保留下面的步骤供后续批次复验。每次须独立核对原件、登录访问和停服时点。

1. 在两个全新的隔离目录中分别准备旧 full 与旧 lite。分别保留共有历史和未同步的修改，记录历史节点、创建时间、来源、删除与序号。只使用合成资料，不接触日常安装和真实登录数据。
2. full 路径保留旧程序原地更新行为，lite 路径先验证无法选择同名新版，再手动重装。停旧进程并禁用外部重启后沿用原目录。核对旧登录目录无读取、无自动旧网连接、离线可查与明确授权后可写。重新配对后在双方分别重启复验连续历史。
3. 在同一批可核验的程序上记录双语三端、独立客户端留证、多个窗口和存储、进程中断、升级与替换的副作用。只有真实断电才算断电复验。未测分支单列，不复制上表的旧结果。
