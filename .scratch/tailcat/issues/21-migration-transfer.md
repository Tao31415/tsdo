# T21 · 重建后转交管理权并继续办理迁移

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　已完成。S19 通过本机真实 Tailcat 回环验证。

**直接前置**　[T19 异地核验并签发指定副本的迁移邀请](19-remote-migration.md)

**设计依据**　[ADR 0002](../../../docs/adr/0002-separate-device-discovery-from-pairing.md)、[ADR 0005](../../../docs/adr/0005-transfer-or-rebuild-device-group.md)

## 要交付的行为

B 把重建后的新组交给 D 后，D 可以重新核验 C 并签发迁移邀请，无需恢复旧组连接或联系旧管理设备。

## 验收条件

- [x] 开始交接即关闭迁移核验窗口，未用迁移邀请和待批请求失效。交出前取消也不恢复这些材料。C 不能继续兑换旧邀请。
- [x] D 取得直接前一组必要的可信名单依据、交接凭证和已知移除记录。旧组连接凭据不随交接给 D，D 重启后不主动联系旧组。
- [x] B 离线后 D 可重新核验符合条件的 C 并签发新迁移邀请。缺少必要证明、存在已知移除或来自更早一代组的请求仍被拒绝。
- [x] 若交接前已成功兑换，仅由原签发端按剩余保留期只读交付给原申请。接任不重复登记、不为旧结果续期，重取后仍验证新组当前资格。

## 验证方式

分别在核验中、已签发未兑换和已成功未收到响应三处转交。检查双方管理权限、D 未联系旧组的观察结果和 C 的最终成员数。证据只记录检查结果，不导出实际凭据。

## 场景与用户故事

- [S19 B 重建后把管理权交给 D，C 还没有兑换（Q58）](../../../docs/tailcat.md#s19) · [用户故事 19](../spec.md#story-s19) · [验收记录](../acceptance.md#record-s19)

## 本次验证结果

2026-12-31，macOS arm64、Go 1.27.5、Tailcat v0.8.0。基于 `885fe41` 和本地 T17–T19 改动。使用隔离目录、合成身份与待办。S19 在本机通过真实 Tailcat、DERP/STUN 和本机 API 验证，未计作跨网换机。异网迁移单列于 [T19](19-remote-migration.md#异网复验通过)。

### S19 接任后重新核验

- 首轮 [TestTailcatMigrationHandoff](../../../internal/netx/migration_handoff_test.go) 的待批准和已签发两个分支都报 `successor did not inherit verification authority`。原先只有重建者在本地保存了前组记录。原签发端取回、成员已移除及到期三种交付行为已通过。
- [开始转交](../../../internal/group/handoff.go)时，交接提议中只含前组记录的摘要。现任管理设备持久交出后才在[给选定接任者的名单核验消息](../../../internal/group/sync.go)中发送记录。[接任者](../../../internal/group/migration_handoff.go)核对签名、摘要和创组副本的证明，在保存接任记录的同一次写入中用自己的副本凭据重新签名。名单中的连接字段只有承诺值。旧组服务地址、邀请、成员私钥和取回结果的凭据均不随之转移。
- 修复后，B 开始交接时原申请失效。D 尚未保存交接凭证时不能开窗。接任后关闭 A 与 B，重启 D。实际对端列表只有新组成员 B，记录中未出现旧组的同步和名单核验地址。C 的旧确认不能断开旧组，随后 D 重新开窗，双方核对新申请并确认。新组第 4 版、三名成员，D 取得 C 的离线待办，两端操作向量一致。[原窗口取消测试](../../../internal/netx/remote_migration_test.go)另验交出前取消不恢复旧申请。
- [TestMigrationHandoffProof](../../../internal/group/migration_handoff_test.go) 在交出后重启双方。分别去掉记录、名单签名、创组证明或本机签名，再用测试身份重新签署外层消息。D 拒绝接任，合法消息仍可继续。无关成员仅能看到交接摘要。再交接一次并移除创组成员后，C 拒绝由新管理端自行替代的创组证明，接受完整证明。又一次重建和交接后，来自更早一代的 C 不能申请。
- TestMigrationHandoffRemoval 验证申请人撤回后已知移除仍随交接保留。首次测试报 `old issuer copied`。夹具误给新旧两组同一合成签发地址，拆成两套后检查通过。旧签发地址、同步和名单核验地址都不在 D 的记录中。
- TestTailcatMigrationHandoffDelivery 丢弃兑换成功的响应，2 小时后转交。D 不能取代 B 交付结果。第 24 小时前一纳秒原签发端仍可交付，C 取回后继续核验现任名单。D 已移除 C 时只得到已移除状态。满 24 小时无法取得结果，C 没有同步对端。各分支仅一次兑换，名单版本和成员数未因取回而增加。
- [CLI](../../../cmd/migration_test.go) 中英文分别转交、接任、关停 B、查看 D 的入口、开窗与取消。[TUI](../../../internal/tui/handoff_test.go) 与[迁移面板](../../../internal/tui/migration_test.go)在 60×18 检查双语决定、权限和目标。用 Node 驱动 [Web 的 renderMigration](../../../internal/api/web/app.js) 与实际语言表，核验等待交接、接任开窗、审批与撤销旧权限。首次简化 DOM 未模拟 hidden 的布尔转换，修正测试环境后两种语言通过。未另作浏览器双机演示。

### 复现命令

```sh
export GOPROXY=off GOFLAGS=-mod=readonly
go test -race -count=1 -timeout=280s -run '^Test(TailcatMigrationHandoff|MigrationHandoff)' ./internal/group ./internal/netx
go test -race -count=1 -timeout=150s -run '^Test(MigrationHandoff|HandoffPanel|MigrationPanel)' ./internal/group ./cmd ./internal/tui
```

同时复跑 [T19 的定向和全仓命令](19-remote-migration.md#可复现验证)。首次 lite 竞态构建时尚未加入接任实现，两个新用例失败。最终工作树中，定向竞态三轮、S15/S30 两套标签、四套全仓测试和静态检查全部通过。临时目录交叉构建三平台共六个产物，摘要校验通过。
