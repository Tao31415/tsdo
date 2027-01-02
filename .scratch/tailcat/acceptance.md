# 免登录同步 · 场景验收记录

[任务与依赖](README.md) · [测试边界](spec.md#testing-decisions) · [场景原文](../../docs/tailcat.md#待实现后的验收场景)

每行对应一个独立场景。点编号查看用户故事，点场景查看完整步骤和反例，点负责项查看验收条件。未验证的分支保持待验，不能因旧版回归或临时联测通过而标记完成。

结果填“待验”“受阻”“未通过”“部分通过”或“通过”。“部分通过”须写明未测分支和后续负责项。证据应含候选版本、环境、复现步骤、实际观察和未测分支。涉及用户操作的场景注明三端双语覆盖情况。真机发现与跨网证据单独标明设备和网络条件，使用匿名标识。

## 建组和转交

| 编号 | 场景 | 负责项 | 结果 | 证据或受阻原因 |
| --- | --- | --- | --- | --- |
| <a id="record-s01"></a>[S01](spec.md#story-s01) | [两台设备都未入组](../../docs/tailcat.md#s01) | [T03](issues/03-ordinary-invitation.md) | 通过 | `TestOrdinaryInvitation` 以两个独立本机服务完成创建、专用邀请加入和成员角色核对。T05 在独立目录通过真实 Tailcat 复验。[T07 实测](issues/07-nearby-pairing.md#本次验证结果)确认浏览不建组、不写入组或隧道身份。 |
| <a id="record-s02"></a>[S02](spec.md#story-s02) | [A 离线，B 和 C 都有最新名单和连接信息](../../docs/tailcat.md#s02) | [T06](issues/06-offline-member.md) | 通过 | [T06 真实回环与三端双语](issues/06-offline-member.md#本次验证结果) A 停服，B 和 C 持第 3 版名单，各自离线编辑，重启后自动收敛为 3 条待办。普通成员不能变更名单，T07 已复验普通成员不能开窗或批准。[T11 实测](issues/11-revoke.md#本次验证结果)已复验普通成员无移除权。 |
| <a id="record-s03"></a>[S03](spec.md#story-s03) | [A 与 B 双方确认转交，C 当时离线](../../docs/tailcat.md#s03) | [T15](issues/15-transfer.md) | 通过 | [T15 双方确认与离线跟进](issues/15-transfer.md#s03-双方确认与离线跟进) A、B 转交后由 B 邀请、附近批准和移除，A 仍同步。C 回来沿用原组和身份。A 退组后由 B 指定替换，来源序号连续。 |
| <a id="record-s04"></a>[S04](spec.md#story-s04) | [A 开始转交时仍有未兑换邀请、待批准请求与已入组成员](../../docs/tailcat.md#s04) | [T15](issues/15-transfer.md) | 通过 | [T15 冻结与取消](issues/15-transfer.md#s04-冻结与取消) 普通和替换待批、未用邀请随准备失效。取消、拒绝和重启都不复活旧请求，延迟消息不能清掉新同意。迁移入口已由 [T19](issues/19-remote-migration.md#s20-三个独立时限) 和 [T21](issues/21-migration-transfer.md#本次验证结果) 补验。 |
| <a id="record-s05"></a>[S05](spec.md#story-s05) | [A 交出管理权后断网，两端分别重启](../../docs/tailcat.md#s05) | [T15](issues/15-transfer.md) | 通过 | [T15 交出后重启续办](issues/15-transfer.md#s05-交出后重启续办) 两端重启，交出间隙无管理权限。C 与双方同步 3 个来源。B 落盘时中断回包，再次重启后仅 B 管理，A 收到接任记录才可离开。 |
| <a id="record-s06"></a>[S06](spec.md#story-s06) | [B 已接任，A 只联系得到 C（Q64）](../../docs/tailcat.md#s06) | [T16](issues/16-succession.md) | 通过 | [T16 回执代转](issues/16-succession.md#s06-回执代转) A 丢回执后仅联系普通成员，收到匹配记录才可退组。错组、错请求、缺回执均保留续办。[T22 卸载复验](issues/22-safe-uninstall.md#s51-角色与交接)通过。 |
| <a id="record-s07"></a>[S07](spec.md#story-s07) | [交接不可取消后 B 永久损坏（Q44）](../../docs/tailcat.md#s07) | [T17](issues/17-rebuild.md) | 通过 | [T17 交出后重建](issues/17-rebuild.md#s07-交出后重建) 接任者断开，前任重启后仍不能撤销交出。确认后独立建组，迟到交接只改变旧组。 |
| <a id="record-s08"></a>[S08](spec.md#story-s08) | [C 离线期间 A → B → D，两位前任均离线（Q48）](../../docs/tailcat.md#s08) | [T16](issues/16-succession.md) | 通过 | [T16 连续交接](issues/16-succession.md#s08-连续交接) C 离线跨两次交接，前任和 D 皆离线，仅由普通成员代转，验至 D。拒绝前任签署的更高版本。 |
| <a id="record-s09"></a>[S09](spec.md#story-s09) | [C 只收到 B → D，或第一段属于其他组（Q48、Q53）](../../docs/tailcat.md#s09) | [T16](issues/16-succession.md) | 通过 | [T16 缺件与补齐](issues/16-succession.md#s09-缺件与补齐) 缺首段或首段异组时只阻塞受影响的对端。补齐后仍遵守两层用户暂停，手动恢复后两端待办和向量一致。 |
| <a id="record-s10"></a>[S10](spec.md#story-s10) | [同一次交接同时存在可信的 B → D 和 B → E（Q53）](../../docs/tailcat.md#s10) | [T16](issues/16-succession.md) | 通过 | [T16 可信冲突](issues/16-succession.md#s10-可信冲突) 真实 B → D 与 B → E 分叉，较高版本、代转、重启均不能解锁。无效记录不形成冲突。三端提示重建，[T17](issues/17-rebuild.md#可信冲突与三端确认) 已复验重建入口。 |
| <a id="record-s11"></a>[S11](spec.md#story-s11) | [A 尝试直接退组](../../docs/tailcat.md#s11) | [T03](issues/03-ordinary-invitation.md) | 通过 | [离线名单与退组](issues/03-ordinary-invitation.md#s11-与-s28-复验)。B 停服，A 仍须先转交。B 重开并接任后 A 可本机退组。B 移除旧登记后才能确认结束，重启保留全部历史。 |

## 重建与迁移

| 编号 | 场景 | 负责项 | 结果 | 证据或受阻原因 |
| --- | --- | --- | --- | --- |
| <a id="record-s12"></a>[S12](spec.md#story-s12) | [A 遗失，B 保留数据重建组](../../docs/tailcat.md#s12) | [T17](issues/17-rebuild.md) | 通过 | [T17 遗失后重建](issues/17-rebuild.md#s12-遗失后重建) B 在 A 离线期间不能移除 A。重建保留未同步操作。旧组 A、C 和新组 B、空目录分别收敛，重启不串组。 |
| <a id="record-s13"></a>[S13](spec.md#story-s13) | [B 持有旧组第 3 版名单，C 带来第 5 版和离线修改（Q43）](../../docs/tailcat.md#s13) | [T18](issues/18-previous-group.md) | 通过 | [T18 回环](issues/18-previous-group.md#s13-补齐前组记录并迁移) B 的第 3 版与 C 的第 5 版通过交接核验，先断旧组再登记，解除暂停后两条待办收敛。 |
| <a id="record-s14"></a>[S14](spec.md#story-s14) | [C 提供第 5 版，但已知第 6 版移除 C，或同版名单冲突（Q43）](../../docs/tailcat.md#s14) | [T18](issues/18-previous-group.md) | 通过 | [T18 回环](issues/18-previous-group.md#s14-拒绝与撤销) 任一方已知移除、同版冲突、异组、缺件、仅持名单或任一方取消，均未迁移或传入待办。 |
| <a id="record-s15"></a>[S15](spec.md#story-s15) | [B 与 C 异地，B 重建后开启迁移核验窗口（Q50、Q55）](../../docs/tailcat.md#s15) | [T19](issues/19-remote-migration.md) | 通过 | [本机双进程](issues/19-remote-migration.md#s15-私密通道和指定副本)及[三轮异网双机复验](issues/19-remote-migration.md#异网复验通过)均通过。Mac 与 Linux 仅私传一次迁移入口。双方核对同一签发期限，确认前不传待办，确认后只登记一次，名单、向量及双来源历史一致。已验证慢速建连及两端清理。 |
| <a id="record-s16"></a>[S16](spec.md#story-s16) | [已签发迁移邀请，兑换前获知旧身份被移除、证明冲突或目标改变（Q56）](../../docs/tailcat.md#s16) | [T19](issues/19-remote-migration.md) | 通过 | [T19 六种复核](issues/19-remote-migration.md#s16-兑换前复查) B 或 C 先获知移除、冲突、目标变化均拒绝。未增员，向量不变。已断开的 C 保持独立。 |
| <a id="record-s17"></a>[S17](spec.md#story-s17) | [C 断开旧组后断网并重启（Q51）](../../docs/tailcat.md#s17) | [T20](issues/20-migration-recovery.md) | 通过 | [T20 重启与续办](issues/20-migration-recovery.md#s17-重启与续办)。真实回环覆盖轮换前、绑定后未送达和登记后丢响应。C 重启后独立编辑，原申请只登记一次，空回包和无签名的错误不能触发重发。新组历史未流回旧组。 |
| <a id="record-s18"></a>[S18](spec.md#story-s18) | [已兑换但响应丢失，新组离线，C 取消迁移（Q57）](../../docs/tailcat.md#s18) | [T20](issues/20-migration-recovery.md) | 通过 | [T20 离线取消](issues/20-migration-recovery.md#s18-离线取消)。B 已登记后下线。C 本机取消、重启仍独立，显示原登记供核对。另测取消正在等待的续办。B 恢复后可移除。三端中英文均已演练。 |
| <a id="record-s19"></a>[S19](spec.md#story-s19) | [B 重建后把管理权交给 D，C 还没有兑换（Q58）](../../docs/tailcat.md#s19) | [T21](issues/21-migration-transfer.md) | 通过 | [重建后接任](issues/21-migration-transfer.md#s19-接任后重新核验) 原核验与未用邀请失效。D 重启后无旧组连接，B 离线时重新核验并迁入 C。已登记结果仅由 B 按原期限交付，移除不因取回而失效。 |
| <a id="record-s20"></a>[S20](spec.md#story-s20) | [开窗第 4 分钟签发，第 8 分钟兑换（Q61）](../../docs/tailcat.md#s20) | [T19](issues/19-remote-migration.md) | 通过 | [T19 时限](issues/19-remote-migration.md#s20-三个独立时限) 第 4 分钟签发、第 8 分钟兑换通过，第 9 分钟整拒绝。结果满 24 小时或确认即清理。超时、取消、重启、交接均须重验。 |
| <a id="record-s21"></a>[S21](spec.md#story-s21) | [C 取消后旧结果到期，新组仍有该条登记（Q62）](../../docs/tailcat.md#s21) | [T20](issues/20-migration-recovery.md) | 通过 | [T20 明确替换](issues/20-migration-recovery.md#s21-到期后明确替换)。原管理端、接任者均验证 24 小时边界。重新核验后指定同一副本的登记，第 2 版至第 3 版仍为两人。目标被移除或先换人时拒绝。 |
| <a id="record-s22"></a>[S22](spec.md#story-s22) | [G₀ → G₁ → G₂ 连续重建，C 一直属于 G₀（Q52）](../../docs/tailcat.md#s22) | [T18](issues/18-previous-group.md) | 通过 | [T18 回环](issues/18-previous-group.md#s22-连续重建) 三次转交不改变组别。G₀ 原目录不能迁入 G₂，保留原目录并用空目录加入成功。 |

## 原副本和配对邀请

| 编号 | 场景 | 负责项 | 结果 | 证据或受阻原因 |
| --- | --- | --- | --- | --- |
| <a id="record-s23"></a>[S23](spec.md#story-s23) | [B 主动退组或被移除，离组期间产生修改，再用原目录回到原组](../../docs/tailcat.md#s23) | [T13](issues/13-leave-rejoin.md) | 通过 | [T13 实测](issues/13-leave-rejoin.md#本次验证结果) 主动退组与已被移除两条路径均通过。原目录重配后换成员身份，删除和恢复保留来源与连续序号。中英文 CLI、伪终端和 Chromium 通过，另验附近配对、丢响应及重启。 |
| <a id="record-s24"></a>[S24](spec.md#story-s24) | [A 仍列有 B₁，B 用原副本重配（Q42、Q49）](../../docs/tailcat.md#s24) | [T14](issues/14-replace-member.md) | 通过 | [T14 实测](issues/14-replace-member.md#本次验证结果) 两条路径均从第 2 版到第 3 版，仍为两人，双方离组编辑按原序号合并。并发、重启重取和中英文三端通过。 |
| <a id="record-s25"></a>[S25](spec.md#story-s25) | [C 误用 B₁ 的替换邀请，或兑换前 B₁ 被移除、已换成 B₂（Q42）](../../docs/tailcat.md#s25) | [T14](issues/14-replace-member.md) | 通过 | [T14 实测](issues/14-replace-member.md#本次验证结果) 错人、先移除、先替换均拒绝。拒绝后名单、当前身份和历史不变，未降级或改指后继身份。 |
| <a id="record-s26"></a>[S26](spec.md#story-s26) | [原副本证明仍在、缺失、已发现副本冲突（Q49）](../../docs/tailcat.md#s26) | [T13](issues/13-leave-rejoin.md) | 通过 | [T13 实测](issues/13-leave-rejoin.md#本次验证结果) 单持证明不能恢复访问。证明缺失、来源冲突、仍有旧登记和跨组申请均未改变名单或合并历史。同名同地址的空目录只能以新来源加入。 |
| <a id="record-s27"></a>[S27](spec.md#story-s27) | [新增电脑、原地升级、发现冲突各走一次](../../docs/tailcat.md#s27) | [T06](issues/06-offline-member.md) | 通过 | [T06 真实回环与三端双语](issues/06-offline-member.md#本次验证结果) 旧版目录沿用节点号，空目录多批补齐 1,003 条转交记录。同名、无操作和间接来源分开显示。重复来源与历史冲突均被阻止，合法转交去重。 |
| <a id="record-s28"></a>[S28](spec.md#story-s28) | [两端各有历史，或一端已在另一个组](../../docs/tailcat.md#s28) | [T03](issues/03-ordinary-invitation.md) | 通过 | [三副本首次合并](issues/03-ordinary-invitation.md#s11-与-s28-复验)。三端双语提示分享范围。C 已在另一组，导入被拒，双方名单与历史不变。B 仍能用该邀请加入，双向合并两份清单、待办、删除记录及逐条来源。 |
| <a id="record-s29"></a>[S29](spec.md#story-s29) | [同机两个状态目录指向同一个本地端口](../../docs/tailcat.md#s29) | [T01](issues/01-local-replica.md) | 通过 | [T01 实测](issues/01-local-replica.md#本次验证结果) · [T02 实测](issues/02-create-group.md#本次验证结果) 补测错目录创建、结束和旧页，均未改变另一副本。[T09 实测](issues/09-pause.md#本次验证结果)验证错目录邀请、暂停与恢复均被拒。[T11 实测](issues/11-revoke.md#本次验证结果)已复验错目录加入、移除、退组及未核验实例拒绝。 |
| <a id="record-s30"></a>[S30](spec.md#story-s30) | [两台机器名相同的设备同时开放局域网窗口，或 Wi-Fi 隔离组播](../../docs/tailcat.md#s30) | [T07](issues/07-nearby-pairing.md) | 部分通过 | [Mac 与 WSL 双机复验](issues/07-nearby-pairing.md#s30-双机复验)同名选择、实际广播及撤回、进程级组播隔离后空列表和私密邀请双向同步通过。另有[无网卡回退](issues/07-nearby-pairing.md#本次验证结果)。[回环逐条历史](issues/07-nearby-pairing.md#逐条历史复验)与[并行扫描](issues/07-nearby-pairing.md#回环扫描串扰)通过，[单连接双机步骤](issues/07-nearby-pairing.md#双机复现)已更新。[Fedora 异网回退](issues/07-nearby-pairing.md#fedora-异网回退)在不同网段以正常组播设置验证两次空扫描、指定拒绝原因和私密邀请双向合并。Wi-Fi 接入点隔离仍待 T07 实测。 |
| <a id="record-s31"></a>[S31](spec.md#story-s31) | [仅打开局域网窗口，核对码不一致、取消或默认 5 分钟到期](../../docs/tailcat.md#s31) | [T07](issues/07-nearby-pairing.md) | 通过 | [T07 实测](issues/07-nearby-pairing.md#本次验证结果)双语三端核对，未批准、错码、取消、5 分钟实等、并发和过期均按预期处理。首次成功关窗，重启自动同步。[T08 联合实测](issues/08-origin-info.md#五分钟到期和独立邀请)确认地址刷新不延时，窗口到期后仍有效的普通邀请可入组。 |
| <a id="record-s32"></a>[S32](spec.md#story-s32) | [只打开远程邀请，两台设备尝试兑换同一邀请](../../docs/tailcat.md#s32) | [T03](issues/03-ordinary-invitation.md) | 通过 | 两个并发本机 API 兑换只有一个成功，取消、过期检查入口和签发端离线错误保持名单不变。重启作废和结果恢复见 [T04 实测](issues/04-redemption-result.md#本次验证结果)。T05 已切换真实配对隧道，[T07 实测](issues/07-nearby-pairing.md#本次验证结果)确认单独签发邀请不广播。 |
| <a id="record-s33"></a>[S33](spec.md#story-s33) | [邀请成功兑换后丢失响应，或兑换前签发端重启](../../docs/tailcat.md#s33) | [T04](issues/04-redemption-result.md) | 通过 | [T04 实测](issues/04-redemption-result.md#本次验证结果) 两个独立服务丢弃首次成功响应和首次重取响应。重开原目录后仅原申请可取回，错误设备、另一次申请、旧邀请和重复证明均不能取回，名单仅升一次。未用邀请随签发服务重启作废。 |
| <a id="record-s34"></a>[S34](spec.md#story-s34) | [兑换成功后签发服务重启，原邀请已过 5 分钟](../../docs/tailcat.md#s34) | [T04](issues/04-redemption-result.md) | 通过 | [T04 实测](issues/04-redemption-result.md#本次验证结果) 超过 5 分钟可取回，确认后、成功满 24 小时和重启后均按原期限清理，登记保留。中英文三端已实测。T05 核实在第 3 版生效后取回旧版仍需重验。[T11 实测](issues/11-revoke.md#本次验证结果)验证重启后取回旧回执及仅重试确认均不能恢复资格。 |
| <a id="record-s35"></a>[S35](spec.md#story-s35) | [C 的兑换响应丢失，A 已把管理权交给 B（Q45）](../../docs/tailcat.md#s35) | [T15](issues/15-transfer.md) | 通过 | [T15 旧结果与核对重配](issues/15-transfer.md#s35-旧结果与核对重配) A 在原 24 小时内交付，同一申请补确认可重启，已移除者不恢复资格。A 离线或退组后，B 核对原登记并指定替换。 |

## 同步、名单确认和机器信息

| 编号 | 场景 | 负责项 | 结果 | 证据或受阻原因 |
| --- | --- | --- | --- | --- |
| <a id="record-s36"></a>[S36](spec.md#story-s36) | [B 离线时 A 批准 C，随后 A 下线，C 首次联系 B](../../docs/tailcat.md#s36) | [T06](issues/06-offline-member.md) | 通过 | [T06 真实回环与三端双语](issues/06-offline-member.md#本次验证结果) C 提交签名第 3 版，B 从第 2 版核验并落盘后才可读。错误组别、签名、连接身份和过时材料均不能取得待办或回退。 |
| <a id="record-s37"></a>[S37](spec.md#story-s37) | [C 仅连上 B 的名单验证实例](../../docs/tailcat.md#s37) | [T05](issues/05-authorized-sync.md) | 通过 | [T05 实测](issues/05-authorized-sync.md#本次验证结果) 真实名单隧道只接受核验，未知连接不能进同步服务。已验证错误签名、身份错配、地址篡改和失效的存量连接。[T07 实测](issues/07-nearby-pairing.md#本次验证结果)确认广播只含临时入口，未复用常驻服务身份或携带核验地址。 |
| <a id="record-s38"></a>[S38](spec.md#story-s38) | [已获授权的成员使用正常同步实例](../../docs/tailcat.md#s38) | [T05](issues/05-authorized-sync.md) | 通过 | [T05 实测](issues/05-authorized-sync.md#本次验证结果) 独立回环 DERP/STUN 和真实 Tailcat 配对后只允许拉取、推送、区间读取。含本机实例前缀的管理、读写、事件、网页和关停请求全部被拒。中英文 CLI、伪终端、Chromium 均已验证。 |
| <a id="record-s39"></a>[S39](spec.md#story-s39) | [两台电脑重启且 DERP 不可达，随后恢复网络](../../docs/tailcat.md#s39) | [T10](issues/10-reconnect.md) | 部分通过 | [受控断网](issues/10-reconnect.md#s39-受控断网) 双端重启后都发现独立窗口，同步对端仍不可达。各自新建、编辑，恢复原 DERP 后自动双向补齐，原身份、名单、逐条来源、清单和待办一致。单端重启且只由另一端发起也通过。[双进程回环](issues/10-reconnect.md#s39-双进程与真机步骤)复验原签名名单和两端历史，恢复后再次双向写入并检查同步连接流量。[本机指定路径与受控切换](issues/10-reconnect.md#受控路径切换)通过。[Mac 与 Fedora 异网实测](issues/10-reconnect.md#fedora-跨网切换)独立直连一次、直连转仅中继三次，外部临时网络阻断 UDP，全部通过。待两台设备在组播互通、DERP 不可达时同时重启并恢复。 |
| <a id="record-s40"></a>[S40](spec.md#story-s40) | [B 未收到移除 C 的名单，先收到 C 的修改](../../docs/tailcat.md#s40) | [T11](issues/11-revoke.md) | 通过 | [T11 实测](issues/11-revoke.md#本次验证结果) A 先移除，B 在获知前接收 C 新写的待办。暂停时采用新名单，解除后转交来源及向量不变。四端另验跨版代转、在途与空闲连接。 |
| <a id="record-s41"></a>[S41](spec.md#story-s41) | [C 离线归来，其他成员已拒绝 C](../../docs/tailcat.md#s41) | [T11](issues/11-revoke.md) | 通过 | [T11 实测](issues/11-revoke.md#本次验证结果) 真实回环断联与可信证明分别显示资格未确认和已被移除。中英文三端均可本机退组。两种状态都能编辑，重启保留历史与原副本证明。 |
| <a id="record-s42"></a>[S42](spec.md#story-s42) | [A 移除 C 后，B 只能联系 D](../../docs/tailcat.md#s42) | [T12](issues/12-roster-ack.md) | 通过 | [T12 实测](issues/12-roster-ack.md#本次验证结果) B 全局暂停时执行移除，D 独自转交原签名。重复代转不重复计数。尚在断开过程中时，即便拉取成功也保持待确认。 |
| <a id="record-s43"></a>[S43](spec.md#story-s43) | [第 6 版移除 C₁，B 直接确认第 8 版（Q54）](../../docs/tailcat.md#s43) | [T12](issues/12-roster-ack.md) | 通过 | [T12 实测](issues/12-roster-ack.md#本次验证结果) 第 6、7 版分别移除，B 从第 4 版直达第 8 版。逐次显示已确认（第 8 版）。身份、延续或执行证明任缺一项都不计入。 |
| <a id="record-s44"></a>[S44](spec.md#story-s44) | [名单多次变更并重启，旧邀请和兑换结果已过期（Q59）](../../docs/tailcat.md#s44) | [T12](issues/12-roster-ack.md) | 通过 | [T12 实测](issues/12-roster-ack.md#本次验证结果) 重启后清理过期邀请和兑换结果，仍能首次核验并去重。后续变更保留原事件身份和确认版本。真实回环复验历史、向量与来源。 |
| <a id="record-s45"></a>[S45](spec.md#story-s45) | [B 暂停 C，随后暂停全部并重启](../../docs/tailcat.md#s45) | [T09](issues/09-pause.md) | 通过 | [T09 真实回环与三端双语](issues/09-pause.md#本次验证结果) B 暂停 C 时可经 A 收到 C 的修改。全局暂停并重启后仍从第 3 版更新到第 4 版，双向待办不变。两种解除顺序均保留另一层设置，恢复后 6 条待办和向量一致。[T11 实测](issues/11-revoke.md#本次验证结果)复验全局暂停时仍执行移除，恢复不重新授权。 |
| <a id="record-s46"></a>[S46](spec.md#story-s46) | [B 暂停 C 后 C 换身份重新入组（Q47）](../../docs/tailcat.md#s46) | [T14](issues/14-replace-member.md) | 通过 | [T14 实测](issues/14-replace-member.md#本次验证结果) 四副本实测原目录换身份及重启后仍暂停，手动恢复才补齐。同名同 IP 新目录直接同步，二者均无旧确认。 |
| <a id="record-s47"></a>[S47](spec.md#story-s47) | [带旧账号和 IP 的副本升级，随后在线、离线各写一条操作](../../docs/tailcat.md#s47) | [T08](issues/08-origin-info.md) | 已通过（合成与本机范围） | [T08 本机实测](issues/08-origin-info.md#本次验证结果) 合成旧账号与地址转交后保持原样。离线创建、待批期间刷新地址后编辑，获批同步和重启后两条历史一致。真机跨网切换由 T10 复验。 |
| <a id="record-s48"></a>[S48](spec.md#story-s48) | [两个常驻实例均有地址、仅一个可用或均不可用（Q46）](../../docs/tailcat.md#s48) | [T08](issues/08-origin-info.md) | 已通过（合成与本机范围） | [T08 地址分类](issues/08-origin-info.md#来源与入口) 合成四种可用组合，回环实测无监听和两个常驻监听。临时窗口与客户端未替换常驻 IP。 |
| <a id="record-s49"></a>[S49](spec.md#story-s49) | [10 台设备各自产生修改，部分离线后陆续重连](../../docs/tailcat.md#s49) | [T10](issues/10-reconnect.md) | 通过 | [十副本分批恢复](issues/10-reconnect.md#s49-十副本分批恢复) 真实 Tailcat 回环，4 → 6 → 8 → 10 台交换待办。第 10 版名单、10 个连续来源、50 条操作、10 个清单、20 条待办逐份一致，单独重开所有目录通过。另测 4 台离线时连接复用、并发峰值 4、退避与在线写入。 |

## 升级和卸载

| 编号 | 场景 | 负责项 | 结果 | 证据或受阻原因 |
| --- | --- | --- | --- | --- |
| <a id="record-s50"></a>[S50](spec.md#story-s50) | [full 原地升级、lite 手动重装，各自沿用原目录](../../docs/tailcat.md#s50) | [T23](issues/23-release-candidate.md) | 待验 | [T02 实测](issues/02-create-group.md#本次验证结果) 旧 Core 合成样本和两种标签已验证离线编辑与历史连续。[rc.3 实机记录](issues/23-release-candidate-evidence.md#s50-rc3)覆盖 Windows、Ubuntu 两条升级路径、首次诊断、快速停服及各自机内双向同步。完整三端双语正反例、访问审计、真实断电与独立审阅待补。 |
| <a id="record-s51"></a>[S51](spec.md#story-s51) | [多人组管理设备、唯一成员和交接中设备分别尝试删除目录（Q60）](../../docs/tailcat.md#s51) | [T22](issues/22-safe-uninstall.md) | 通过 | [T22 角色与交接](issues/22-safe-uninstall.md#s51-角色与交接)。全员离线也须转交。仅剩本机先确认结束。缺回执、错组和错申请均保留进度，正确代转可解除限制。 |
| <a id="record-s52"></a>[S52](spec.md#story-s52) | [普通成员删除目录，管理设备保留数据卸载后重装（Q60）](../../docs/tailcat.md#s52) | [T22](issues/22-safe-uninstall.md) | 通过 | [T22 本机退组与重装](issues/22-safe-uninstall.md#s52-本机退组与重装)。普通成员删除不改远端名单。保留目录可恢复管理与交接，已移除成员不能获取新待办。 |
| <a id="record-s53"></a>[S53](spec.md#story-s53) | [本地端口属于另一目录、停服无法确认、组状态不可读（Q63）](../../docs/tailcat.md#s53) | [T01](issues/01-local-replica.md) | 通过 | [T01 实测](issues/01-local-replica.md#本次验证结果) · [T02 实测](issues/02-create-group.md#本次验证结果) 补测真实组记录及证明丢失、损坏时保留目录。[T22 复验](issues/22-safe-uninstall.md#s53-服务归属和停服)覆盖错端口、停服超时、记录损坏、服务重启与目录替换。 |
