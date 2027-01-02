# T03 · 用一次性普通邀请加入已有组

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　已完成。2026-12-29 验证本机 API，2026-12-31 通过真实 Tailcat 回环补齐 [S11 与 S28](#s11-与-s28-复验)。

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

## S11 与 S28 复验

2026-12-31，基于 `f1159d9` 的 T03 工作树。macOS arm64，Go 1.27.5，Tailcat v0.8.0。本机独立临时目录、合成机器信息和待办，运行正式后台，通过本机 API 及 CLI 操作，使用回环 DERP/STUN 和真实 Tailcat 隧道。测试只在内存中传递邀请。

### S11 离线名单与退组

[测试](../../../cmd/group_boundaries_test.go)中的 `TestAdminExitOfflineRoster` 让 A、B 先同步，再停 B，等 A 实测在线数为 0 且对端为 `peer_unavailable`。修改前中英文 `devices end` 都只提示组已变更，测试报 `end did not explain the required transfer`。60×18 的 TUI 也未说明离线成员仍计入名单。后台本来就拒绝多人组直接退出。

- 现在 `devices leave` 与 `devices end` 都提示先转交。直接调用退组和结束接口均被拒绝。A 的名单、版本和本地内容保持不变。
- B 用原目录重开。A 发起转交，B 接受，两端确认第 3 版名单。A 以普通成员身份本机退组，保留历史，B 的名单不变。B 移除 A 的登记后，第 4 版名单只剩 B。
- B 使用旧版本确认被拒绝。`leave` 提示改用 `end`。取消结束保留原组，明确确认后重启为独立副本，原有清单、待办、向量和操作来源均保留。

### S28 跨组拒绝和首次合并

`TestOrdinaryJoinHistoryBoundary` 分别以中文和英文执行。A、B、C 各自创建同名清单、两条待办并删除其中一条。A 和 C 各自建组，B 尚未入组。

1. A 在签发时先看到双向合并提示。C 尝试导入 A 的普通邀请，被 `ErrAlreadyGrouped` 拒绝。A、C 的名单、快照与逐条操作来源不变，B 的快照也未变化。
2. B 仍能从标准输入提交同一邀请，提示先于输入说明，输出不回显邀请。A、B 最终采用同一份第 2 版名单，保留两个不同的清单和两条未删除的待办。两个来源共八条操作，含删除和原始机器信息，逐条比对一致。C 的名单和历史保持不变。

### 三端与复现

- CLI 经 Cobra 执行中英文命令。TUI 通过 [TestAdministratorExitPanel 与 TestOrdinaryInvitationWarnings](../../../internal/tui/devices_test.go) 核对 60×18 面板的成员行、转交提示和按键权限，核实签发和导入的完整提示出现在邀请及输入说明之前。首次比对未剔除跨行边框和终端颜色码，修正测试后通过。
- 临时浏览器联测以英文 1120×820、中文 375×820 各运行一次。用三个独立后台，A 在网页建组，C 已在另一组，C 没有导入入口。检查 A 签发及 B 导入前的清单、待办、删除、转交历史、机器信息、双向合并与无法收回提示。B 加入后核实同步，停 B 后 A 显示先转交，无直接退组和结束入口。A 移除 B 后可以取消或确认结束，保留两条待办。各阶段均无页面异常，设备对话框未横向溢出。跨组强制请求另由本机 API 测试覆盖。
- 复现时从仓库根目录运行以下命令。浏览器可按上一步在隔离副本上操作。真机网络不属于这两个场景，S30、S39 仍待相应环境。

```sh
export GOPROXY=off GOFLAGS=-mod=readonly
go test -race -count=3 -timeout=180s -run '^Test(AdminExitOfflineRoster|OrdinaryJoinHistoryBoundary|AdministratorExitPanel|OrdinaryInvitationWarnings|HandoffPanel|DevicePanel|RosterAckPanel|PausePanel|SameNameDevicePanel)$' ./cmd ./internal/tui
go test -count=1 -timeout=480s ./...
go test -tags lite -count=1 -timeout=480s ./...
go test -race -count=1 -timeout=600s ./...
go test -race -tags lite -count=1 -timeout=600s ./...
make check
go vet -tags 's15 s30 s49' ./...
go vet -tags 'lite s15 s30 s49' ./...
go mod verify
go mod tidy -diff
git diff --check
```

### 最终回归结果

定向竞态三轮共通过 93 项测试及子测试。最终全仓按 full、lite、full 竞态、lite 竞态的顺序串行通过，每轮 13 个有测试的包、428 项测试及子测试，另有 9 个包无测试。四轮分别用时 164.3、166.7、191.4、242.3 秒。`make check`、两套扩展标签 vet、模块、格式、Web 语法和文档链接检查均通过。浏览器联测复跑也通过。未改变组协议、网络配置、双版本构建或发布方式。
