# T04 · 断线后取回同一次兑换结果

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　已完成（2026-12-29，本机 API 范围）。S33 通过。S34 的移除后资格已由[T11 实测](11-revoke.md#本次验证结果)复验。

**直接前置**　[T03 用一次性普通邀请加入已有组](03-ordinary-invitation.md)

**设计依据**　[ADR 0002](../../../docs/adr/0002-separate-device-discovery-from-pairing.md)、[ADR 0004](../../../docs/adr/0004-eventual-revocation-with-retained-history.md)

## 要交付的行为

兑换已成功但响应丢失时，申请设备可以找回该次入组结果。未用邀请与已生成的结果在服务重启、过期和清理时有各自的行为。

## 验收条件

- [x] 分别在成功前重启签发服务和成功持久化后丢弃响应。前者旧邀请不能再用，后者重启后原设备仍能证明同一次申请并取回原结果。
- [x] 原邀请超过默认 5 分钟也能重取未到期结果。不同设备、同设备的另一次申请、仅持原邀请均取不到。重复或并发取回不增员、不提高名单版本、不恢复邀请。
- [x] 确认收到后立即清理，未确认则自成功满 24 小时清理。重启、重取均不重新计时。单独验证到期前、到期时和确认后的行为，成员登记不随结果清理而消失。
- [x] 超期仍未拿到结果时提示联系管理设备核对登记再重配。结果交付不得单独给予同步权限，接入名单和移除流程后复测被移除者重取结果也无法访问。

## 验证方式

在正常入组路径控制时间并丢弃首次成功响应，重启双方后比较名单、版本和资格。T11 复验移除，T15 复验转交，T19 和 T20 将同样的断点用于迁移。

## 场景与用户故事

- [S33 邀请成功兑换后丢失响应，或兑换前签发端重启](../../../docs/tailcat.md#s33) · [用户故事 33](../spec.md#story-s33) · [验收记录](../acceptance.md#record-s33)
- [S34 兑换成功后签发服务重启，原邀请已过 5 分钟](../../../docs/tailcat.md#s34) · [用户故事 34](../spec.md#story-s34) · [验收记录](../acceptance.md#record-s34)

## 本次验证结果

2026-12-29，macOS arm64，Go 1.27.5。工作树基于 `b27610b` 和未提交的 T03。本项使用隔离目录和合成待办，真实 HTTP 回调，未接入 Tailcat。修复前 `TestUnusedInvitationDiesWithIssuer` 复现 `restarted issuer accepted an unused invitation`。修复后通过。下列命令可复验仓库内用例。

```sh
GOPROXY=off GOFLAGS=-mod=readonly make check
GOPROXY=off go test -mod=readonly -tags lite -count=1 ./...
GOPROXY=off go test -mod=readonly -race -count=1 ./...
GOPROXY=off go test -mod=readonly -race -count=10 -timeout=180s \
  -run 'Test(Recovery|DeviceRecovery|ScheduledResult|Result|OrdinaryInvitation|UnusedInvitation|Redemption|IssuerRestart)' \
  ./internal/group ./internal/api ./cmd ./internal/tui
```

| 分支与仓库测试 | 操作和结果 |
| --- | --- |
| `TestUnusedInvitationDiesWithIssuer`、`TestIssuerRestartBeforeRedemption` | 换实例前缀和直接重开签发目录都拒绝旧邀请。原名单保持第 1 版，新邀请仍可办理。 |
| `TestRecoveryAfterLostResponse` | 第 4 分钟兑换，签发端已登记后截断响应。申请端重启，离线仍可编辑。原端口换成另一管理设备时取回失败、申请保留。原服务重启，超过 5 分钟后再截断首次取回响应。双方再重启，距成功满 24 小时还差 1 纳秒时 8 路并发续办仅本地提交一次，身份匹配、两人名单保持第 2 版。 |
| `TestResultBoundToReplicaAndApplication`、`TestResultsSurviveLaterRosterAndConcurrentReads` | 仅持邀请、异机申请、同副本另一次申请、只证明其中一把密钥、重复使用证明、篡改时间均不能取得或安装结果。签发端升至第 3 版后，8 路有效取回都得到原第 2 版。确认立即使旧结果和在途证明失效，不影响另一结果或当前名单。 |
| `TestRecoveryAtDeadline`、`TestScheduledResultExpiry` | 第 23 小时取回丢响应后重启，满 24 小时及以后均提示核对登记，成员仍在。Go 隔离时钟驱动真实清理循环，两份结果分别在各自期限清理，无需访问接口。旧确认、未确认、错申请均不能放弃本次申请。 |
| `TestRecoveryAfterLostAck` | 本地落盘后截断确认请求或响应，重开双方后仅补确认，已入组身份不变。已清理时须验证原签发端签名后才结束确认。 |
| `TestRedemptionWriteFault`、`TestRecoveryAfterLocalStorageFault` | 目录只读时分别阻断签发、申请落盘和确认清理，恢复写权限后可继续。签发后临时移开原副本证明，申请端拒绝提交或确认，离线编辑可用。恢复原文件后取回原结果。 |
| `TestRecoveryCLI`、`TestDeviceRecoveryPanel`、`TestSyncBidirectional` | 中英文 CLI、60×18 TUI 可取消放弃并继续恢复。未决申请阻止卸载删除。两端待办、来源和向量不随恢复变化。测试同步入口不接受兑换、取回和确认请求。 |

以上命令、`go mod tidy -diff`、`go mod verify`、`git diff --check` 通过。关闭 CGO 为 darwin/arm64、linux/amd64、windows/amd64 编译 full、lite 程序及 cmd、API、group、TUI 测试包，全部通过。仅 macOS 实际运行。

### 三端隔离演练

临时 Go 构建覆盖层只在签发端截断成功响应、阻断确认或推进测试时钟。恢复时双方均用原目录、原端口和新实例标识。申请端始终使用正常构建。临时脚本未入库。

- 中英文 CLI 均验证断线、待取回时拒绝删除、取消放弃、离线重试、结果取回、补确认、过期指引、确认放弃和本地继续建组。检查两端状态、诊断、日志和文件，未发现邀请正文泄漏。
- 中英文伪终端均通过 `v` 进入设备页，`x` 后按 `n` 保留申请，`u` 取回或补确认。
- Chromium 中英文各 5 个流程通过。验证取回、补确认、过期指引与放弃、离线放弃、另一窗口恢复后旧放弃确认失效。320、375、720、1200 像素宽度无弹窗横向溢出。

### 后续复验

T04 时使用原回环端口。[T05 实测](05-authorized-sync.md#本次验证结果)已将回调迁至真实配对隧道，验证取回第 2 版后须先核验第 3 版。T11 验证已移除者取回旧结果仍无访问权。T15 核对管理权转交后的只读交付，T19–T21 复验迁移。不得用本项的本机通过代替这些组合验收。
