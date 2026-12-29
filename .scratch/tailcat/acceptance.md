# 免登录同步 · 场景验收记录

[任务与依赖](README.md) · [测试边界](spec.md#testing-decisions) · [场景原文](../../docs/tailcat.md#待实现后的验收场景)

每行对应一个独立场景。点编号查看用户故事，点场景查看完整步骤和反例，点负责项查看验收条件。未验证的分支保持待验，不能因旧版回归或临时联测通过而标记完成。

结果填“待验”“受阻”“未通过”或“通过”。证据应含候选版本、环境、复现步骤、实际观察和未测分支。涉及用户操作的场景注明三端双语覆盖情况。真机发现与跨网证据单独标明设备和网络条件，使用匿名标识。

## 建组和转交

| 编号 | 场景 | 负责项 | 结果 | 证据或受阻原因 |
| --- | --- | --- | --- | --- |
| <a id="record-s01"></a>[S01](spec.md#story-s01) | [两台设备都未入组](../../docs/tailcat.md#s01) | [T03](issues/03-ordinary-invitation.md) | 待验 | [T02 实测](issues/02-create-group.md#本次验证结果) 启动与浏览不建组，显式创建后成为唯一管理设备。待双机配对。 |
| <a id="record-s02"></a>[S02](spec.md#story-s02) | [A 离线，B 和 C 都有最新名单和连接信息](../../docs/tailcat.md#s02) | [T06](issues/06-offline-member.md) | 待验 | — |
| <a id="record-s03"></a>[S03](spec.md#story-s03) | [A 与 B 双方确认转交，C 当时离线](../../docs/tailcat.md#s03) | [T15](issues/15-transfer.md) | 待验 | — |
| <a id="record-s04"></a>[S04](spec.md#story-s04) | [A 开始转交时仍有未兑换邀请、待批准请求与已入组成员](../../docs/tailcat.md#s04) | [T15](issues/15-transfer.md) | 待验 | — |
| <a id="record-s05"></a>[S05](spec.md#story-s05) | [A 交出管理权后断网，两端分别重启](../../docs/tailcat.md#s05) | [T15](issues/15-transfer.md) | 待验 | — |
| <a id="record-s06"></a>[S06](spec.md#story-s06) | [B 已接任，A 只联系得到 C（Q64）](../../docs/tailcat.md#s06) | [T16](issues/16-succession.md) | 待验 | — |
| <a id="record-s07"></a>[S07](spec.md#story-s07) | [交接不可取消后 B 永久损坏（Q44）](../../docs/tailcat.md#s07) | [T17](issues/17-rebuild.md) | 待验 | — |
| <a id="record-s08"></a>[S08](spec.md#story-s08) | [C 离线期间 A → B → D，两位前任均离线（Q48）](../../docs/tailcat.md#s08) | [T16](issues/16-succession.md) | 待验 | — |
| <a id="record-s09"></a>[S09](spec.md#story-s09) | [C 只收到 B → D，或第一段属于其他组（Q48、Q53）](../../docs/tailcat.md#s09) | [T16](issues/16-succession.md) | 待验 | — |
| <a id="record-s10"></a>[S10](spec.md#story-s10) | [同一次交接同时存在可信的 B → D 和 B → E（Q53）](../../docs/tailcat.md#s10) | [T16](issues/16-succession.md) | 待验 | — |
| <a id="record-s11"></a>[S11](spec.md#story-s11) | [A 尝试直接退组](../../docs/tailcat.md#s11) | [T03](issues/03-ordinary-invitation.md) | 待验 | [T02 实测](issues/02-create-group.md#本次验证结果) 单设备组已验证取消、结束和重启。待多人组退组反例。 |

## 重建与迁移

| 编号 | 场景 | 负责项 | 结果 | 证据或受阻原因 |
| --- | --- | --- | --- | --- |
| <a id="record-s12"></a>[S12](spec.md#story-s12) | [A 遗失，B 保留数据重建组](../../docs/tailcat.md#s12) | [T17](issues/17-rebuild.md) | 待验 | — |
| <a id="record-s13"></a>[S13](spec.md#story-s13) | [B 持有旧组第 3 版名单，C 带来第 5 版和离线修改（Q43）](../../docs/tailcat.md#s13) | [T18](issues/18-previous-group.md) | 待验 | — |
| <a id="record-s14"></a>[S14](spec.md#story-s14) | [C 提供第 5 版，但已知第 6 版移除 C，或同版名单冲突（Q43）](../../docs/tailcat.md#s14) | [T18](issues/18-previous-group.md) | 待验 | — |
| <a id="record-s15"></a>[S15](spec.md#story-s15) | [B 与 C 异地，B 重建后开启迁移核验窗口（Q50、Q55）](../../docs/tailcat.md#s15) | [T19](issues/19-remote-migration.md) | 待验 | — |
| <a id="record-s16"></a>[S16](spec.md#story-s16) | [已签发迁移邀请，兑换前获知旧身份被移除、证明冲突或目标改变（Q56）](../../docs/tailcat.md#s16) | [T19](issues/19-remote-migration.md) | 待验 | — |
| <a id="record-s17"></a>[S17](spec.md#story-s17) | [C 断开旧组后断网并重启（Q51）](../../docs/tailcat.md#s17) | [T20](issues/20-migration-recovery.md) | 待验 | — |
| <a id="record-s18"></a>[S18](spec.md#story-s18) | [已兑换但响应丢失，新组离线，C 取消迁移（Q57）](../../docs/tailcat.md#s18) | [T20](issues/20-migration-recovery.md) | 待验 | — |
| <a id="record-s19"></a>[S19](spec.md#story-s19) | [B 重建后把管理权交给 D，C 还没有兑换（Q58）](../../docs/tailcat.md#s19) | [T21](issues/21-migration-transfer.md) | 待验 | — |
| <a id="record-s20"></a>[S20](spec.md#story-s20) | [开窗第 4 分钟签发，第 8 分钟兑换（Q61）](../../docs/tailcat.md#s20) | [T19](issues/19-remote-migration.md) | 待验 | — |
| <a id="record-s21"></a>[S21](spec.md#story-s21) | [C 取消后旧结果到期，新组仍有该条登记（Q62）](../../docs/tailcat.md#s21) | [T20](issues/20-migration-recovery.md) | 待验 | — |
| <a id="record-s22"></a>[S22](spec.md#story-s22) | [G₀ → G₁ → G₂ 连续重建，C 一直属于 G₀（Q52）](../../docs/tailcat.md#s22) | [T18](issues/18-previous-group.md) | 待验 | — |

## 原副本和配对邀请

| 编号 | 场景 | 负责项 | 结果 | 证据或受阻原因 |
| --- | --- | --- | --- | --- |
| <a id="record-s23"></a>[S23](spec.md#story-s23) | [B 主动退组或被移除，离组期间产生修改，再用原目录回到原组](../../docs/tailcat.md#s23) | [T13](issues/13-leave-rejoin.md) | 待验 | — |
| <a id="record-s24"></a>[S24](spec.md#story-s24) | [A 仍列有 B₁，B 用原副本重配（Q42、Q49）](../../docs/tailcat.md#s24) | [T14](issues/14-replace-member.md) | 待验 | — |
| <a id="record-s25"></a>[S25](spec.md#story-s25) | [C 误用 B₁ 的替换邀请，或兑换前 B₁ 被移除、已换成 B₂（Q42）](../../docs/tailcat.md#s25) | [T14](issues/14-replace-member.md) | 待验 | — |
| <a id="record-s26"></a>[S26](spec.md#story-s26) | [原副本证明仍在、缺失、已发现副本冲突（Q49）](../../docs/tailcat.md#s26) | [T13](issues/13-leave-rejoin.md) | 待验 | — |
| <a id="record-s27"></a>[S27](spec.md#story-s27) | [新增电脑、原地升级、发现冲突各走一次](../../docs/tailcat.md#s27) | [T06](issues/06-offline-member.md) | 待验 | — |
| <a id="record-s28"></a>[S28](spec.md#story-s28) | [两端各有历史，或一端已在另一个组](../../docs/tailcat.md#s28) | [T03](issues/03-ordinary-invitation.md) | 待验 | — |
| <a id="record-s29"></a>[S29](spec.md#story-s29) | [同机两个状态目录指向同一个本地端口](../../docs/tailcat.md#s29) | [T01](issues/01-local-replica.md) | 待验 | [T01 实测](issues/01-local-replica.md#本次验证结果) · [T02 实测](issues/02-create-group.md#本次验证结果) 补测错目录创建、结束和旧页，均未改变另一副本。待邀请、暂停、移除。 |
| <a id="record-s30"></a>[S30](spec.md#story-s30) | [两台机器名相同的设备同时开放局域网窗口，或 Wi-Fi 隔离组播](../../docs/tailcat.md#s30) | [T07](issues/07-nearby-pairing.md) | 待验 | — |
| <a id="record-s31"></a>[S31](spec.md#story-s31) | [仅打开局域网窗口，核对码不一致、取消或默认 5 分钟到期](../../docs/tailcat.md#s31) | [T07](issues/07-nearby-pairing.md) | 待验 | — |
| <a id="record-s32"></a>[S32](spec.md#story-s32) | [只打开远程邀请，两台设备尝试兑换同一邀请](../../docs/tailcat.md#s32) | [T03](issues/03-ordinary-invitation.md) | 待验 | — |
| <a id="record-s33"></a>[S33](spec.md#story-s33) | [邀请成功兑换后丢失响应，或兑换前签发端重启](../../docs/tailcat.md#s33) | [T04](issues/04-redemption-result.md) | 待验 | — |
| <a id="record-s34"></a>[S34](spec.md#story-s34) | [兑换成功后签发服务重启，原邀请已过 5 分钟](../../docs/tailcat.md#s34) | [T04](issues/04-redemption-result.md) | 待验 | — |
| <a id="record-s35"></a>[S35](spec.md#story-s35) | [C 的兑换响应丢失，A 已把管理权交给 B（Q45）](../../docs/tailcat.md#s35) | [T15](issues/15-transfer.md) | 待验 | — |

## 同步、名单确认和机器信息

| 编号 | 场景 | 负责项 | 结果 | 证据或受阻原因 |
| --- | --- | --- | --- | --- |
| <a id="record-s36"></a>[S36](spec.md#story-s36) | [B 离线时 A 批准 C，随后 A 下线，C 首次联系 B](../../docs/tailcat.md#s36) | [T06](issues/06-offline-member.md) | 待验 | — |
| <a id="record-s37"></a>[S37](spec.md#story-s37) | [C 仅连上 B 的名单验证实例](../../docs/tailcat.md#s37) | [T05](issues/05-authorized-sync.md) | 待验 | — |
| <a id="record-s38"></a>[S38](spec.md#story-s38) | [已获授权的成员使用正常同步实例](../../docs/tailcat.md#s38) | [T05](issues/05-authorized-sync.md) | 待验 | — |
| <a id="record-s39"></a>[S39](spec.md#story-s39) | [两台电脑重启且 DERP 不可达，随后恢复网络](../../docs/tailcat.md#s39) | [T10](issues/10-reconnect.md) | 待验 | — |
| <a id="record-s40"></a>[S40](spec.md#story-s40) | [B 未收到移除 C 的名单，先收到 C 的修改](../../docs/tailcat.md#s40) | [T11](issues/11-revoke.md) | 待验 | — |
| <a id="record-s41"></a>[S41](spec.md#story-s41) | [C 离线归来，其他成员已拒绝 C](../../docs/tailcat.md#s41) | [T11](issues/11-revoke.md) | 待验 | — |
| <a id="record-s42"></a>[S42](spec.md#story-s42) | [A 移除 C 后，B 只能联系 D](../../docs/tailcat.md#s42) | [T12](issues/12-roster-ack.md) | 待验 | — |
| <a id="record-s43"></a>[S43](spec.md#story-s43) | [第 6 版移除 C₁，B 直接确认第 8 版（Q54）](../../docs/tailcat.md#s43) | [T12](issues/12-roster-ack.md) | 待验 | — |
| <a id="record-s44"></a>[S44](spec.md#story-s44) | [名单多次变更并重启，旧邀请和兑换结果已过期（Q59）](../../docs/tailcat.md#s44) | [T12](issues/12-roster-ack.md) | 待验 | — |
| <a id="record-s45"></a>[S45](spec.md#story-s45) | [B 暂停 C，随后暂停全部并重启](../../docs/tailcat.md#s45) | [T09](issues/09-pause.md) | 待验 | — |
| <a id="record-s46"></a>[S46](spec.md#story-s46) | [B 暂停 C 后 C 换身份重新入组（Q47）](../../docs/tailcat.md#s46) | [T14](issues/14-replace-member.md) | 待验 | — |
| <a id="record-s47"></a>[S47](spec.md#story-s47) | [带旧账号和 IP 的副本升级，随后在线、离线各写一条操作](../../docs/tailcat.md#s47) | [T08](issues/08-origin-info.md) | 待验 | — |
| <a id="record-s48"></a>[S48](spec.md#story-s48) | [两个常驻实例均有地址、仅一个可用或均不可用（Q46）](../../docs/tailcat.md#s48) | [T08](issues/08-origin-info.md) | 待验 | — |
| <a id="record-s49"></a>[S49](spec.md#story-s49) | [10 台设备各自产生修改，部分离线后陆续重连](../../docs/tailcat.md#s49) | [T10](issues/10-reconnect.md) | 待验 | — |

## 升级和卸载

| 编号 | 场景 | 负责项 | 结果 | 证据或受阻原因 |
| --- | --- | --- | --- | --- |
| <a id="record-s50"></a>[S50](spec.md#story-s50) | [full 原地升级、lite 手动重装，各自沿用原目录](../../docs/tailcat.md#s50) | [T23](issues/23-release-candidate.md) | 待验 | [T02 实测](issues/02-create-group.md#本次验证结果) 旧 Core 合成样本和两种标签已验证离线编辑与历史连续。待正式产物和端到端升级。 |
| <a id="record-s51"></a>[S51](spec.md#story-s51) | [多人组管理设备、唯一成员和交接中设备分别尝试删除目录（Q60）](../../docs/tailcat.md#s51) | [T22](issues/22-safe-uninstall.md) | 待验 | [T02 实测](issues/02-create-group.md#本次验证结果) 唯一成员未确认结束时拒绝删除。待多人及交接中分支。 |
| <a id="record-s52"></a>[S52](spec.md#story-s52) | [普通成员删除目录，管理设备保留数据卸载后重装（Q60）](../../docs/tailcat.md#s52) | [T22](issues/22-safe-uninstall.md) | 待验 | — |
| <a id="record-s53"></a>[S53](spec.md#story-s53) | [本地端口属于另一目录、停服无法确认、组状态不可读（Q63）](../../docs/tailcat.md#s53) | [T01](issues/01-local-replica.md) | 待验 | [T01 实测](issues/01-local-replica.md#本次验证结果) · [T02 实测](issues/02-create-group.md#本次验证结果) 补测真实组记录及证明丢失、损坏时保留目录。待 T22 角色与接任复验。 |
