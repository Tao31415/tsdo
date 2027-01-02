# Tailcat 免登录同步 · 任务划分

[首版规格](spec.md) · [53 条验收记录](acceptance.md) · [已确认设计与验收原文](../../docs/tailcat.md) · [术语表](../../GLOSSARY.md)

基线为 tsdo v0.1.4（6cb6db9）。仅在本地跟踪。T01–T22 已交付当前实现。T10 的受控断网和十副本分批恢复通过，S39 已通过 Mac 与 Fedora 跨网直连、仅中继和切换，组播互通时双端断网重启待验。T23 已完成 [rc.3 在 Windows 和 Ubuntu 的升级实测](issues/23-release-candidate-evidence.md#s50-rc3)，S50 整体待验。T07 的 S30 已通过双机同名、进程级隔离与异网回退，仍须 Wi-Fi 接入点隔离实测。T08 已通过本机及合成地址验证。T09 的 S45 已通过真实回环验收。T11 已通过 S40、S41 真实回环验收。T12 的 S42–S44、T13 的 S23、S26 和 T14 的 S24、S25、S46 已通过本机验收。T15 的 S03–S05、S35 已通过本机回环验收。T16 的 S06、S08–S10 已通过本机回环验收。T17 的 S07、S12 已验证显式重建、新旧组隔离和离线恢复。T18 的 S13、S14、S22 已通过前组迁移和跨代拒绝验收。T19 的 S15、S16、S20 已通过，含三轮异网双机迁移和双向合并。T20 的 S17、S18、S21 已验证断开后续办、离线取消与到期后指定替换。T21 的 S19 已通过接任后重新核验与原结果交付。T22 的 S51、S52 及 T01 的 S53 已通过隔离卸载复验。T10、T14、T15 的直接前置均含 T07，仍需补齐 S30 真机证据。选择一项时只看其直接前置，不必等所有较小编号完成。每项都交付可演示的行为、相应的三端双语交互和测试。

## 任务与直接依赖

| 编号 | 交付行为 | 直接前置 | 负责验收 |
| --- | --- | --- | --- |
| [T01](issues/01-local-replica.md) | **已完成**。核实本地副本。端口指向其他目录时拒绝操作，停服或组状态不明时保留数据。 | 无 | [S29](../../docs/tailcat.md#s29)、[S53](../../docs/tailcat.md#s53) |
| [T02](issues/02-create-group.md) | **已完成**。离线启动并显式建组。升级、浏览均不建组，能创建或结束单设备组，重启保留数据和角色。 | [T01](issues/01-local-replica.md) | 单机步骤，整体验收归 [T03](issues/03-ordinary-invitation.md) |
| [T03](issues/03-ordinary-invitation.md) | **已完成（真实隧道回环）**。普通邀请一次兑换只增一人。[S11、S28 复验](issues/03-ordinary-invitation.md#s11-与-s28-复验)覆盖双向合并提示、跨组拒绝、离线成员仍计入名单和单人组结束。真机跨网切换由 T10 验收。 | [T02](issues/02-create-group.md) | [S01](../../docs/tailcat.md#s01)、[S11](../../docs/tailcat.md#s11)、[S28](../../docs/tailcat.md#s28)、[S32](../../docs/tailcat.md#s32) |
| [T04](issues/04-redemption-result.md) | **已完成（本机 API 范围）**。仅原申请能取回中断的结果。重启和重试不重复授权，确认或满 24 小时清理。移除后资格已由 T11 复验，转交后原期限交付已由 T15 复验。 | [T03](issues/03-ordinary-invitation.md) | [S33](../../docs/tailcat.md#s33)、[S34](../../docs/tailcat.md#s34) |
| [T05](issues/05-authorized-sync.md) | **已完成（真实隧道回环）**。两台已配对设备通过独立核验与同步入口互传待办。重启后自动补齐。T07 已复验广播字段。 | [T03](issues/03-ordinary-invitation.md) | [S37](../../docs/tailcat.md#s37)、[S38](../../docs/tailcat.md#s38) |
| [T06](issues/06-offline-member.md) | **已完成（真实隧道回环）**。管理设备离线后新旧成员能首次互联、分批转交历史。发现来源冲突即停止与相应对端合并。 | [T05](issues/05-authorized-sync.md) | [S02](../../docs/tailcat.md#s02)、[S27](../../docs/tailcat.md#s27)、[S36](../../docs/tailcat.md#s36) |
| [T07](issues/07-nearby-pairing.md) | **已完成开发（S30 真机证据仍部分通过）**。限时发现、同名目标核对、批准、取消与超时已实现并完成现有双机、进程隔离和异网回退验证。Wi-Fi 接入点隔离仍待真机条件。 | [T05](issues/05-authorized-sync.md) | [S30](../../docs/tailcat.md#s30)、[S31](../../docs/tailcat.md#s31) |
| [T08](issues/08-origin-info.md) | **已完成（本机与合成数据范围）**。区分两种隧道 IP 和公网候选地址，保留逐条历史机器信息，三端可查看，离线仍能写入。真机跨网与转交由后续任务复验。 | [T05](issues/05-authorized-sync.md) | [S47](../../docs/tailcat.md#s47)、[S48](../../docs/tailcat.md#s48) |
| [T09](issues/09-pause.md) | **已完成（真实隧道回环）**。逐台暂停与全局暂停独立保存。已有连接停止收发待办，仍能更新名单，按剩余资格恢复。 | [T06](issues/06-offline-member.md) | [S45](../../docs/tailcat.md#s45) |
| [T10](issues/10-reconnect.md) | **已完成开发（S39 真机证据仍部分通过）**。[受控断网、单向重连、十副本分批恢复、路径切换和 Mac 与 Fedora 异网切换](issues/10-reconnect.md#本次验证结果)已实现并验证。组播互通时双端断网重启的真机证据仍待补。 | [T07](issues/07-nearby-pairing.md)、[T09](issues/09-pause.md) | [S39](../../docs/tailcat.md#s39)、[S49](../../docs/tailcat.md#s49) |
| [T11](issues/11-revoke.md) | **已完成（真实隧道回环）**。移除设备。采用新名单即断开旧连接，按证据显示资格，允许转交已接收的操作。 | [T06](issues/06-offline-member.md) | [S40](../../docs/tailcat.md#s40)、[S41](../../docs/tailcat.md#s41) |
| [T12](issues/12-roster-ack.md) | **已完成（真实隧道回环）**。追踪每次移除的名单确认。支持成员代转、跨版本核验和重启后追溯。 | [T11](issues/11-revoke.md) | [S42](../../docs/tailcat.md#s42)、[S43](../../docs/tailcat.md#s43)、[S44](../../docs/tailcat.md#s44) |
| [T13](issues/13-leave-rejoin.md) | **已完成（真实隧道回环）**。退组或被移除后用原目录重配，新身份双向合并离组修改，证明不足或已知冲突时保留原目录。 | [T04](issues/04-redemption-result.md)、[T11](issues/11-revoke.md) | [S23](../../docs/tailcat.md#s23)、[S26](../../docs/tailcat.md#s26) |
| [T14](issues/14-replace-member.md) | **已完成（真实隧道回环）**。按指定旧身份替换。支持局域网和远程重配，保留原副本暂停，不继承名单确认。 | [T07](issues/07-nearby-pairing.md)、[T09](issues/09-pause.md)、[T12](issues/12-roster-ack.md)、[T13](issues/13-leave-rejoin.md) | [S24](../../docs/tailcat.md#s24)、[S25](../../docs/tailcat.md#s25)、[S46](../../docs/tailcat.md#s46) |
| [T15](issues/15-transfer.md) | **已完成（真实隧道回环）**。双方确认转交管理权。冻结变更、断线续办，原签发端只读交付已生效的结果。 | [T04](issues/04-redemption-result.md)、[T07](issues/07-nearby-pairing.md)、[T11](issues/11-revoke.md) | [S03](../../docs/tailcat.md#s03)、[S04](../../docs/tailcat.md#s04)、[S05](../../docs/tailcat.md#s05)、[S35](../../docs/tailcat.md#s35) |
| [T16](issues/16-succession.md) | **已完成（真实隧道回环）**。核验接任记录与连续交接。第三方可代转，缺件补齐后恢复，可信冲突保持阻塞。 | [T09](issues/09-pause.md)、[T13](issues/13-leave-rejoin.md)、[T15](issues/15-transfer.md) | [S06](../../docs/tailcat.md#s06)、[S08](../../docs/tailcat.md#s08)、[S09](../../docs/tailcat.md#s09)、[S10](../../docs/tailcat.md#s10) |
| [T17](issues/17-rebuild.md) | **已完成（真实隧道回环）**。遗失管理设备或交接无法完成时显式重建。断开旧组，保留数据与必要核验记录。 | [T16](issues/16-succession.md) | [S07](../../docs/tailcat.md#s07)、[S12](../../docs/tailcat.md#s12) |
| [T18](issues/18-previous-group.md) | **已完成（真实隧道回环）**。只从直接前一组迁移。补齐可验证的旧记录，双方确认，先断旧组再带入离线修改。 | [T17](issues/17-rebuild.md) | [S13](../../docs/tailcat.md#s13)、[S14](../../docs/tailcat.md#s14)、[S22](../../docs/tailcat.md#s22) |
| [T19](issues/19-remote-migration.md) | **已通过**。[三轮异网双机复验](issues/19-remote-migration.md#异网复验通过)。私下传递一次入口，分开计算三个时限，兑换前双方复核。 | [T18](issues/18-previous-group.md) | [S15](../../docs/tailcat.md#s15)、[S16](../../docs/tailcat.md#s16)、[S20](../../docs/tailcat.md#s20) |
| [T20](issues/20-migration-recovery.md) | **已完成（真实隧道回环）**。[续办或取消中断的迁移](issues/20-migration-recovery.md#本次验证结果)。允许离线取消，结果过期后重新核验并替换残留登记。 | [T14](issues/14-replace-member.md)、[T19](issues/19-remote-migration.md) | [S17](../../docs/tailcat.md#s17)、[S18](../../docs/tailcat.md#s18)、[S21](../../docs/tailcat.md#s21) |
| [T21](issues/21-migration-transfer.md) | **已完成（真实隧道回环）**。[重建后再次转交管理权](issues/21-migration-transfer.md#本次验证结果)。接任者能重新核验迁移，不能连接旧组。 | [T19](issues/19-remote-migration.md) | [S19](../../docs/tailcat.md#s19) |
| [T22](issues/22-safe-uninstall.md) | **已完成（隔离目录）**。[按角色安全卸载](issues/22-safe-uninstall.md#本次验证结果)。保留目录可重装，删除前核对接任记录、组状态和停服结果。 | [T16](issues/16-succession.md) | [S51](../../docs/tailcat.md#s51)、[S52](../../docs/tailcat.md#s52) |
| [T23](issues/23-release-candidate.md) | **S50 待验**。rc.3 已在 Windows 和 Ubuntu 通过旧 full 原地升级、lite 另装、首次诊断、立即停服和重启后双向同步。仍缺完整三端双语正反例、访问审计、真实断电和独立审阅。 | [T08](issues/08-origin-info.md)、[T10](issues/10-reconnect.md)、[T20](issues/20-migration-recovery.md)、[T21](issues/21-migration-transfer.md)、[T22](issues/22-safe-uninstall.md) | [S50](../../docs/tailcat.md#s50)，汇总全量结果 |

## 如何安排实施

- **先做出双机演示。** T01 → T02 → T03 依次核实副本、建组、办妥入组。此时应能在两端看见同一成员关系。T05 完成后，再演示两台电脑各自离线写入、启用同步、重启后内容一致。T04 的丢响应重试可在 T03 后独立推进。
- **按可验证的结果分工。** T05 完成后，T06、T07、T08 可分别验证新成员互联、局域网配对和来源展示。T06 之后，暂停与移除可分别推进。T14 做同组替换，T15 做管理权转交，二者没有相互等待关系。
- **按场景收尾。** T16 完成后，重建迁移与卸载可以分开验收。T19 之后，迁移中断恢复还需 T14 的指定替换，接任后继续办理迁移可以单独推进。T23 汇集所有分支，检查本地候选，不执行发布。

`ready-for-agent` 表示任务范围和验收条件已写清。只有直接前置均完成时才可开工。并行工作时按任务划分责任，同一行为不重复派发。若两项需要改动同一处服务或界面，先约定共用接口和合入顺序。

## 共同验收要求

1. 每个任务从用户可观察行为验收。涉及交互时，同步交付本机接口、CLI、TUI、Web 的中文和英文入口与反馈，包括禁止操作、取消和恢复。仅适用于命令行的进程操作以实际命令验证，三端可见的组状态和权限保持一致。
2. 复用[已确认的主测试边界](spec.md#testing-decisions)。通过本机 API 驱动隔离副本，涉及传输时接入真实引擎、Tailcat 和本机 DERP/STUN。比较实际权限、名单版本、来源、操作向量与待办内容。否定用例还要核对两端未发生禁止的变更。
3. 凡是表中 S 编号，都须打开对应原文执行全部分支及反例。每条场景只在一个任务中结项。T02 只负责单机准备，S01 和 S11 均由 T03 结项。模拟网络、旧版测试及设计阶段的临时程序不能替代新版验收。
4. 已交付的路径保持可运行、可回归。尚未接入的入口不得默认授权、借用旧网络或报告成功。后续任务引入相关入口时补跑下表的交叉用例，避免早期任务等待尚未开发的功能。
5. 验收只使用隔离目录和合成数据。保留复现步骤、环境、预期、实测差异与脱敏证据。私钥、邀请、完整连接串和真实个人信息不进入材料。只对测试创建的临时目录执行卸载。

## 跨任务复验

| 先验证的行为 | 何时复验 | 需要观察的结果 |
| --- | --- | --- |
| T01 的服务归属和停服检查 | T02、T03、T09、T11、T22 各自接入时 | 组状态损坏不能删数据。两个目录指向同一端口，不能用错误身份加入、邀请、暂停、移除、停服或删数据。 |
| T02 和 T03 的建组选择 | T07 开启发现时 | 只浏览不建组，已发远程邀请不引起附近广播。 |
| T04 的兑换结果 | T04、T11 均可用时，以及 T15、T19–T21 | 重取结果不恢复已移除的资格。转交不续期，迁移重试不重复登记。 |
| T05 的远程权限与 T08 的机器信息 | T06–T08 均可用时，以及后续新增本机操作或展示时 | 对端只用本入口协议，广播无机器信息，日志与操作无连接秘密，转交不改来源。 |
| T06 的新成员首次互联 | T07、T09、T11 各自接入时 | 普通成员无批准或移除权限。暂停只阻止待办，增员名单仍可核验。移除后失效的身份不得恢复，历史来源保留。 |
| T09 的暂停与 T11 的移除 | 两项均可用时 | 暂停全部仍执行移除，恢复不会重新授权，已接收的操作仍可转交。 |
| T15 的冻结与取消 | T14、T15 均可用时，以及 T19、T21 | 普通、替换、迁移邀请和待批请求一并作废，取消不复活。已完成兑换仍按原期限交付。 |
| T17 的重建记录 | T18、T21 | 仅使用直接前一组的可信记录。旧组连接凭据不随交接转移，普通邀请不能迁入旧目录。 |
| T16 的接任证明 | T22 及 T23 | 仅在确认接任后才允许前任按普通成员删除，错误记录、仅有交出记录都不够。 |

以上复验不新增开工依赖。先到的任务覆盖已存在的路径，后到的任务完成组合验证，T23 检查全部结果。

## 验收记录

[场景清单](acceptance.md)按设计顺序记录每条场景的负责项与实测结果。在任务文件勾选已通过的条件，在清单中注明环境、版本、结果和证据。若完整场景依赖后续入口，先核实本项已具备的行为，记录仍待组合验证的步骤，场景继续标为待验。若环境不可用，写明受阻原因和未测分支。T23 只汇总实际结果。
