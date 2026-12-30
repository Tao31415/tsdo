# T12 · 按移除事件核对名单确认

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　已完成（2026-12-29，真实 Tailcat 回环与受控时钟）。S42、S43、S44 通过。

**直接前置**　[T11 按可信名单移除设备并保留历史](11-revoke.md)

**设计依据**　[ADR 0004](../../../docs/adr/0004-eventual-revocation-with-retained-history.md)、[ADR 0007](../../../docs/adr/0007-separate-replica-proof-from-membership.md)

## 要交付的行为

A 能查看仍在组内的哪些成员已执行某次移除。B 即使跳过中间版本、只能通过 D 传递确认，也能按实际采用的版本计入。

## 验收条件

- [x] B 保存名单且实际执行移除后才能出具可验证确认。A 仅在收到可信反馈后显示已确认，等待范围只含留组成员。在线、待办同步成功或未收到反馈均不代替执行证据。
- [x] 仅允许 B 联系 D，由 D 转交给 A。重复转交不重复计数，错误组别、错误签发成员或不匹配的移除记录不影响进度。
- [x] 第 6 版移除 C₁，B 直接采用第 8 版。验证同一 B 身份、名单延续和已执行该次移除三项齐备才显示“已确认（第 8 版）”。逐次去掉一项均不能计入。新身份不继承旧确认。
- [x] 名单多次变化、服务重启、旧邀请和结果过期后仍能定位具体被移除的身份并核验确认。组存续期间保留必要变更证据，无须永久保留旧连接串、邀请或完整机器详情，操作历史保留。

## 验证方式

用四个独立副本分别跑代转、跨版本、缺证和清理后重放。检查三端按每次移除列出的成员与版本，明确区分“尚未收到确认”和“未执行”。

## 场景与用户故事

- [S42 A 移除 C 后，B 只能联系 D](../../../docs/tailcat.md#s42) · [用户故事 42](../spec.md#story-s42) · [验收记录](../acceptance.md#record-s42)
- [S43 第 6 版移除 C₁，B 直接确认第 8 版（Q54）](../../../docs/tailcat.md#s43) · [用户故事 43](../spec.md#story-s43) · [验收记录](../acceptance.md#record-s43)
- [S44 名单多次变更并重启，旧邀请和兑换结果已过期（Q59）](../../../docs/tailcat.md#s44) · [用户故事 44](../spec.md#story-s44) · [验收记录](../acceptance.md#record-s44)

## 本次验证结果

2026-12-29，基线 `5414c8d` 加本地 T11、T12，macOS arm64、Go 1.27.5、Tailcat v0.8.0。仅用隔离副本、合成机器信息和本机 DERP/STUN。名单确认独立于配对结果的收件确认。后者仍有 24 小时时限。

### S42 只由 D 转交

1. [四端真实隧道](../../../internal/netx/roster_ack_test.go)的 `TestTailcatRosterAckRelay` 通过本机 API 建组、加入和移除。关闭周期调度，显式选择核验双方。B 已全局暂停。A 在第 5 版移除 C，仅等待 B、D。D 先联系 A，A 只计 D。D 再联系 B，B 采用第 5 版并移除 C。此时 A 仍未收到 B 的确认。
2. 关闭 B、C 的网络。D 两次联系 A，A 只列 B、D 各一次，均显示第 5 版。普通成员本机状态不提供管理员的进度列表。原 S40 的[历史转交测试](../../../cmd/revoke_test.go)也已复验 B 的第 4 版确认。
3. `TestTailcatContactIsNotConfirmation` 在 B 已落盘、断开回调尚未返回时，用真实名单核验和拉取取得 A 的操作。此时 A 仍显示尚未收到确认。释放回调后 B 才签名，A 记入第 4 版。未用在线状态、待办传输、来源节点或原副本证明推断确认。

### S43 跨版本与缺证

1. [真实后台重启测试](../../../cmd/roster_ack_test.go)的 `TestTailcatRosterAckRestart` 使用 A、B、C、D 四个独立目录，另用两个短期目录产生指定版本。B 全局暂停，B、D 停在第 4 版。第 5 版加入 E，第 6 版移除 C，第 7 版移除 E，第 8 版加入 F。A 只等 B、D。D 重启后直接确认第 8 版。
2. 停止 A，恢复 B。B 通过 D 从第 4 版直接采用第 8 版，保持全局暂停。D 收到反馈后发出本机 `group` 事件。停止 B、D。A 单独重启仍只看到 D 的反馈。D 重启，A 的两条记录才各自显示 B 已确认（第 8 版）。A 再次重启后结果不变，C 的待办、原始来源和向量不变。
3. [缺证测试](../../../internal/group/ack_test.go)的 `TestRosterAckEvidence` 保持 D 的外层签名有效，逐项改为缺件、错组、其他成员签发、仅原副本证明、错事件、同版本不同变更历史、仅签版本、未来版本、过早版本、后加入身份和空签名。全部不计入。篡改外层消息也不能改变进度。无效与有效确认混传时只计有效项。第 6 版的确认不会清除第 7 版的等待状态。

### S44 清理与追溯

- 用测试时钟推进 24 小时零 1 分钟，重开 A、D，执行与后台相同的过期清理。未用邀请已过期，历史结果不可取回。A 在清理后首次收到并核验第 8 版证据，再接收重复代转。第 9 版再次移除时，旧的确认仍为第 8 版。先前的 C₁ 与同来源的新身份可区分。
- T12 验证 B 被移除后旧确认没有转给新身份。[T13 实测](13-leave-rejoin.md#本次验证结果)已改用原目录和原副本证明重新配对，重新核对了确认归属。旧登记仍在时的指定替换由 T14 负责。篡改持久确认后，重开组状态不可用。普通状态没有签名、连接串、私有证明或邀请字段。
- [三端双语](../../../docs/README.zh-CN.md#roster-confirmations)用临时 Go overlay 驱动真实后台，检查 B 离线和恢复后两种状态。中英文 CLI、60×18 伪终端和 Chromium 均核对两次移除与实际确认版本。网页保持展开，确认数自动从 1/2 变为 2/2，重开一致。320、375、720、1200 像素宽均无横向溢出。另有 [TUI 回归](../../../internal/tui/devices_test.go)覆盖短号前缀冲突、无留组对端、滚动、只读按键及刷新。临时演练程序未入库。

### 复现命令与结果

```sh
set -e
export GOPROXY=off GOFLAGS=-mod=readonly
make check
go mod tidy -diff
go mod verify
node --check internal/api/web/app.js
go test -json -count=1 -timeout=320s ./...
go test -json -count=1 -tags lite -timeout=320s ./...
go test -json -count=1 -race -timeout=320s ./...
go test -json -count=1 -tags lite -race -timeout=320s ./...
go test -json -race -count=5 -timeout=320s \
  -run 'RosterAck|TailcatContactIsNotConfirmation|TailcatRemove|RemovalHistory|TailcatPause|PausePanel|RemoveOnlyCurrentMember' \
  ./internal/group ./internal/tui ./internal/netx ./cmd
git diff --check
```

以上检查通过。full、lite 以及各自的竞态模式每轮有 13 个包执行测试，110 个顶层测试和 85 个子测试通过。每轮 JSON 中的 9 个跳过项对应 9 个无测试文件的包，没有用例跳过。五轮重点竞态回归合计 95 个顶层测试和 75 个子测试通过。三平台交叉编译使用独立临时目录。设 `CGO_ENABLED=0`，分别为 darwin/arm64、linux/amd64、windows/amd64 运行 `go build -trimpath -o "$dir/tsdo" .` 和 `go test -c -o "$dir/tests/" ./...`，两条命令再加 `-tags lite` 各跑一次。6 个主程序的 SHA-256 校验和及全部 78 个测试程序的格式、架构核对通过。仅在 macOS 执行。未打标签或发布。
