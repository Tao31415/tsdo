# T14 · 指定旧成员身份并一次完成替换

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　`ready-for-agent`

**直接前置**　[T07 通过附近设备和两屏核对码配对](07-nearby-pairing.md)、[T09 分别暂停指定设备与全部同步](09-pause.md)、[T12 按移除事件核对名单确认](12-roster-ack.md)、[T13 本机退组后用原目录重新配对](13-leave-rejoin.md)

**设计依据**　[ADR 0002](../../../docs/adr/0002-separate-device-discovery-from-pairing.md)、[ADR 0004](../../../docs/adr/0004-eventual-revocation-with-retained-history.md)、[ADR 0007](../../../docs/adr/0007-separate-replica-proof-from-membership.md)

## 要交付的行为

A 仍列着 B₁ 时，B 使用原副本重新配对。A 能明确选择要替换的身份，在一份新名单中让 B₂ 接替 B₁。

## 验收条件

- [ ] 远程在签发前选定 B₁ 并确认替换。局域网在两屏核对码一致后由管理设备批准替换。提示双方离组修改的合并影响。远程正确兑换不再审批，普通邀请不能新增第二个 B。
- [ ] 分别让 C 误用、先移除 B₁、先把 B₁ 换成 B₂。三次均拒绝，操作前后的成员数、名单版本和当前身份不变。不得降级成普通邀请或自动重定向目标。
- [ ] 匹配原副本证明且 B₁ 仍为指定目标时，以一次版本变化撤销 B₁ 并列入 B₂。新名单到达即拒绝旧身份，旧确认不计给新身份。来源节点和离组期间的序号连续。
- [ ] 另一成员原先暂停 B。可核实同一副本时延续暂停并允许手动恢复，同名同 IP 的新目录不继承。两者都不能继承旧身份的名单确认。

## 验证方式

比较局域网和远程两条完整路径。对同一目标并发发起替换只允许一次变更。重启后核对暂停、成员数、版本和确认归属，丢响应按同一次申请重取。

## 场景与用户故事

- [S24 A 仍列有 B₁，B 用原副本重配（Q42、Q49）](../../../docs/tailcat.md#s24) · [用户故事 24](../spec.md#story-s24) · [验收记录](../acceptance.md#record-s24)
- [S25 C 误用 B₁ 的替换邀请，或兑换前 B₁ 被移除、已换成 B₂（Q42）](../../../docs/tailcat.md#s25) · [用户故事 25](../spec.md#story-s25) · [验收记录](../acceptance.md#record-s25)
- [S46 B 暂停 C 后 C 换身份重新入组（Q47）](../../../docs/tailcat.md#s46) · [用户故事 46](../spec.md#story-s46) · [验收记录](../acceptance.md#record-s46)
