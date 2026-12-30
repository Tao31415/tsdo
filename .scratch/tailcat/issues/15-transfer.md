# T15 · 双方确认并可续办管理权转交

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　已完成真实 Tailcat 回环验收（2026-12-30，macOS arm64）。S03、S04、S05、S35 通过。T07 的 S30 真机条件另计。

**直接前置**　[T04 断线后取回同一次兑换结果](04-redemption-result.md)、[T07 通过附近设备和两屏核对码配对](07-nearby-pairing.md)、[T11 按可信名单移除设备并保留历史](11-revoke.md)

**设计依据**　[ADR 0002](../../../docs/adr/0002-separate-device-discovery-from-pairing.md)、[ADR 0003](../../../docs/adr/0003-single-device-group-administration.md)、[ADR 0005](../../../docs/adr/0005-transfer-or-rebuild-device-group.md)

## 要交付的行为

A 把同一组的管理权交给在线普通成员 B。准备阶段可以取消，交出后即使断网或重启也只能续办。A 可继续同步并按原期限交付已生效的结果。

## 验收条件

- [x] 仅现任管理设备能发起，目标须是同组在线普通成员，双方确认。准备时冻结增删，关闭配对入口，作废全部未用邀请和待批请求，保留已获准成员。正式交出前取消可恢复管理，旧请求不复活。
- [x] A 持久记录交出后、B 保存交接凭证前，双方都不能改名单。两端断网重启后能续办同一次交接，普通同步照常，A 不因超时、重启或缺回执取回权限。
- [x] B 保存交接凭证并生成接任记录后只有 B 能签发、批准或移除。A 继续按普通成员同步。离线的 C 回来后验证本次交接及新名单，组别不变，无需重配。
- [x] C 在 A 转交前已成功兑换，但响应丢失。转交后 A 仅在原 24 小时剩余期内向同一申请交付原结果，不延时、不改名单。A 退组或不可达时由 B 核对后安排重配，已经移除的身份不可借结果恢复。

## 验证方式

分别在准备、已交出、已接任未回执三处断开并重启，观察每台设备实际能执行哪些管理动作。后续接入替换和迁移入口时，逐一补验冻结、取消和失效。

## 场景与用户故事

- [S03 A 与 B 双方确认转交，C 当时离线](../../../docs/tailcat.md#s03) · [用户故事 3](../spec.md#story-s03) · [验收记录](../acceptance.md#record-s03)
- [S04 A 开始转交时仍有未兑换邀请、待批准请求与已入组成员](../../../docs/tailcat.md#s04) · [用户故事 4](../spec.md#story-s04) · [验收记录](../acceptance.md#record-s04)
- [S05 A 交出管理权后断网，两端分别重启](../../../docs/tailcat.md#s05) · [用户故事 5](../spec.md#story-s05) · [验收记录](../acceptance.md#record-s05)
- [S35 C 的兑换响应丢失，A 已把管理权交给 B（Q45）](../../../docs/tailcat.md#s35) · [用户故事 35](../spec.md#story-s35) · [验收记录](../acceptance.md#record-s35)

## 本次验证结果

2026-12-30，`7fa1f9a` 加本地 T15 工作区，macOS arm64、Go 1.27.5、Tailcat v0.8.0。每个副本使用独立临时目录、合成身份和待办。本机 API 驱动真实 Tailcat、回环 mDNS 和本机 DERP/STUN。需要精确中断时只启动指定的周期引擎，避免其他连接抢先补齐状态。

### S03 双方确认与离线跟进

1. [TestTailcatHandoff](../../../cmd/handoff_test.go) 建 A、B、C 三成员组，停 C。普通成员发起和向离线 C 发起均失败。A 向 B 发起，B 确认接任，版本从 3 到 4。A 可同步、不可签发或移除。B 邀请 D 后，C 以原身份直接跟进到第 5 版，待办、向量和清单收敛。B 移除 D，A、C 跟进到第 6 版。
2. [TestTailcatHandoffNearby](../../../cmd/handoff_test.go) 核对两屏后仅 B 能批准 D。A 退组并离线新增待办，再由 B 在附近窗口明确批准替换 A 的旧身份。组内仍为 4 个成员，A 获得新身份，操作来源不变，序号加一，A、B、D 待办一致。
3. [TestHandoffRemovalHistory](../../../internal/group/handoff_test.go) 先移除一人、替换一人，再转交。B 仍能核对 C 在第 7 版给出的两条确认。原签发者 A 不欠自己签发的移除确认，但会为 B 签发的第 9 版移除出具确认。持旧名单的设备拒绝缺少交接凭证的移除，取得完整凭证后才显示已移除。

### S04 冻结与取消

- [TestTailcatHandoffNearby](../../../cmd/handoff_test.go) 分别保留普通和原目录重配申请，另签发普通邀请和指定替换邀请。准备时立即关窗。准备和取消后都拒绝旧审批，两种旧邀请都不能兑换。已登记的 3 个成员不变，A 可重新开窗。
- [TestHandoffCancel、TestHandoffDelayedPresentations、TestHandoffSupersededTarget](../../../internal/group/handoff_test.go) 覆盖已批准未兑换、拒绝、取消、重新发起、换目标、部分交接数据丢失。修复前，空响应、旧取消和旧提议触发 `delayed presentation erased accepted transfer`，已取消或拒绝的旧提议触发 `retired offer revived`。按对端保存请求顺序后五个分支均通过，重启后同样有效。
- [TestHandoffCancelRacesConsent](../../../internal/group/handoff_test.go) 同时递交同意和取消。取消先落盘则 A 仍可管理，交出先落盘则取消失败，重启后只有 B 可接任。与 S05 间隙用例一起使用 `-race -count=8` 通过。
- [本机归属和参数](../../../cmd/revoke_test.go) 拒绝旧实例、错误目标、旧版本、重复字段和缺少确认。[私有隧道](../../../internal/netx/tailcat_test.go)和[附近窗口](../../../internal/netx/nearby_test.go)均不提供 `/group/transfer`。迁移入口由 T19、T21 接入后补验。

### S05 交出后重启续办

- [TestTailcatHandoffGap](../../../internal/netx/handoff_test.go) 在准备、交出、接任未回执三处分别重开目录。交出后 A、B 都不能签发、移除或退组。只启动 C 的周期引擎，3 台各写 1 条待办，三方的 3 个来源、向量和内容收敛，C 看不到进行中的请求。B 保存接任记录后中断真实核验请求。再次重启只有 B 能管理，A 在重新核对同一次交接后才能退组。
- [TestHandoffResume](../../../internal/group/handoff_test.go) 推进 48 小时并重启双方，A 无法取消或恢复管理。改动接任凭证即拒绝，接受原记录后保留逐台暂停。B 可移除前任，前任核对移除证明后失去资格。

### S35 旧结果与核对重配

- [TestTailcatHandoffRecovery](../../../internal/netx/handoff_test.go) 截断首次成功兑换响应，完成交接并重启 A、C。分别验证原申请取回、已移除者取回、最后一个补确认响应丢失。A 不改名单，C 能以原身份跟进接任记录或保持已移除。最后一条结果已清理时，A 仍可签署结果不存在的答复，C 无需重兑。
- A 退组和离线两个分支原先均报 `could not replace residual registration`。修复后 C 先保留待取回状态，B 核对短号。C 放弃并重启后，普通邀请不能重复登记。B 指定旧身份，C 用原副本签署新申请，第 5 版仍为 3 个成员，身份已更换。[TestHandoffAbandonedRegistration](../../../internal/group/handoff_test.go) 另验错组、错签发者、错成员、错版本、丢失原副本证明和再次中断。
- [TestHandoffResult、TestHandoffLastReceiptLost](../../../internal/group/handoff_test.go) 以隔离时钟推进到兑换后 23 小时再转交。原截止前 1 秒取回内容完全相同。提前取得的质询在满 24 小时后也不能取回，重启不延时。已交出未回执时可补确认，B 接任后仍用原签发者核对。T04 的错申请、双重证明和到期清理继续回归。

### 三端与兼容性

- [CLI](../../../cmd/handoff_test.go) 和 [TUI](../../../internal/tui/handoff_test.go) 中英文验证确认、拒绝、取消、完整目标和请求绑定。另用临时 Go overlay 启动 3 个真实后台，第三台保留丢回包的待取回状态。60×18 伪终端两种语言均完成放弃确认、取消请求、拒绝、接任和查看待取回短号。
- Chromium 四窗口两种语言均验证取消确认、另一窗口撤销后旧确认失效、拒绝、接任、反向转交和待取回短号。320、375、720、1200 像素下弹窗无横向溢出。
- 从 `7fa1f9a` 导出旧版 Go 源码到临时目录，写出含第 4 版移除确认、全局暂停和待确认回执的真实 T14 记录。T15 读取后转交，重启双方，再向 A 补确认。版本为 5，B 保留暂停和移除记录。旧版可升级，办理转交前须升级组内各端。
- T07 的 S30 真机 Wi-Fi 接入点隔离在本次范围之外。第三方代转、连续交接、缺件与可信冲突仍由 T16 独立验收。

### 最终回归

在上述环境设置 `GOPROXY=off GOFLAGS=-mod=readonly`。所有命令均返回 0。

| 检查 | 结果 |
| --- | --- |
| `make check` | 格式、两种构建的 vet、Web 语法、13 个测试包和两种构建均通过。 |
| `go test -count=1 -timeout=360s ./...`，另加 `-tags lite` 再跑 | 两组各 13 个测试包通过。 |
| `go test -race -count=1 -timeout=480s ./...`，另加 `-tags lite` 再跑 | 两组各 13 个测试包通过。 |
| `go mod tidy -diff`、`go mod verify` | 无差异，模块校验通过。 |
| `gofmt -l .`、`node --check internal/api/web/app.js`、`git diff --check` | 通过。 |
| `CGO_ENABLED=0 GOARCH=amd64 GOOS=linux go build -o /dev/null .`，分别切换为 Windows 及 `-tags lite` | 两个平台各两种构建均编译成功。未在 Linux、Windows 运行本轮测试。 |
