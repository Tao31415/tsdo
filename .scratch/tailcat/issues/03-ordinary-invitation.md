# T03 · 用一次性普通邀请加入已有组

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　已完成（2026-12-29，本机 API 范围）

**直接前置**　[T02 离线启动并显式创建个人设备组](02-create-group.md)

**设计依据**　[ADR 0002](../../../docs/adr/0002-separate-device-discovery-from-pairing.md)、[ADR 0003](../../../docs/adr/0003-single-device-group-administration.md)、[ADR 0007](../../../docs/adr/0007-separate-replica-proof-from-membership.md)

## 要交付的行为

A 通过私密渠道邀请 B。双方了解全量合并的影响，B 经专用输入提交邀请，成功一次即取得成员身份。此任务验收入组结果，实际互传待办由 T05 验收。

## 验收条件

- [x] 两台未入组设备分别选择创建和加入。只有现任且在线的管理设备能签发。签发和导入时都说明全部清单、待办、删除、转交历史、机器信息及无法收回的后果。取消时不变更名单。
- [x] 入口只支持专用粘贴或标准输入，不接受命令行参数，不自动写剪贴板。只开启普通邀请不启动附近广播。诊断、错误、历史和日志无邀请或完整连接串。
- [x] 用两个不同副本同时兑换。首位符合条件且成功的申请直接入组，不再二次审批。名单与版本仅增加一次，失败者没有成员权限。默认 5 分钟到期、主动取消或签发端离线分别不能完成兑换。
- [x] 拒绝已在其他组的副本、试图带原组历史并组的副本和目标组内已有身份的重复登记。核对两端原历史不变，普通邀请不能代替指定替换或迁移。
- [x] 多人组中，即使另一成员离线，管理设备也不得直接退组。仅剩自己时仍走结束确认。重试申请和切换本地目录均不能借用另一副本身份。

## 验证方式

从两端本机 API 办理，观察角色、成员数、名单版本和失败端状态。并发和关窗边界多次运行，检查未获准的第三台设备始终取不到待办。

## 场景与用户故事

- [S01 两台设备都未入组](../../../docs/tailcat.md#s01) · [用户故事 1](../spec.md#story-s01) · [验收记录](../acceptance.md#record-s01)
- [S11 A 尝试直接退组](../../../docs/tailcat.md#s11) · [用户故事 11](../spec.md#story-s11) · [验收记录](../acceptance.md#record-s11)
- [S28 两端各有历史，或一端已在另一个组](../../../docs/tailcat.md#s28) · [用户故事 28](../spec.md#story-s28) · [验收记录](../acceptance.md#record-s28)
- [S32 只打开远程邀请，两台设备尝试兑换同一邀请](../../../docs/tailcat.md#s32) · [用户故事 32](../spec.md#story-s32) · [验收记录](../acceptance.md#record-s32)

## 本次验证结果

macOS arm64，Go 1.27.5，工作树基于 T02 提交。以下测试只使用临时状态目录和合成待办，未打印邀请正文。

| 用例 | 实测结果 |
| --- | --- |
| `TestOrdinaryInvitation` | 两个各有本地历史的独立副本完成签发和加入。B 获得普通成员身份，A 看到两人名单和第 2 版，B 的本地历史不变。普通成员、已入组副本、另一组副本、结束组副本和签发端离线均被拒绝，失败端状态不变。两个新副本并发兑换同一邀请时只有一个成功，名单只升一次。多人管理员直接结束组被拒绝。 |
| `TestInvitationExpiryAndIssuerValidation`、`TestJoinRequestRejectsAmbiguousJSON` | 到期时刻拒绝兑换，回调 URL 不接受查询串，兑换请求拒绝重复或未知字段。 |
| `TestGroupPrivacy`、`TestDevicesCLI`、`TestDevicePanel` | 中英文 CLI、TUI 的创建、专用输入提示、取消和管理权限回归通过。CLI 不从参数读取邀请，TUI 不自动写剪贴板。邀请正文未出现在状态、诊断、历史、邀请记录或日志。 |
| `go test ./... -count=1`、`go test -race ./... -count=1`、`go test -tags lite ./... -count=1`、`go vet ./...`、`go vet -tags lite ./...`、`node --check internal/api/web/app.js`、`git diff --check` | 全部通过。 |

本项当时仅验证本机 API。[T05 实测](05-authorized-sync.md#本次验证结果)已接入实际隧道及待办同步，[T07 回环实测](07-nearby-pairing.md#本次验证结果)确认只浏览不建组、普通邀请不广播。真实跨网切换留给 T10。邀请签发服务重启后的未兑换作废和成功响应找回见 [T04 实测](04-redemption-result.md#本次验证结果)。
