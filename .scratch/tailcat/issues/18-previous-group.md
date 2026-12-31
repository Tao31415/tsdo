# T18 · 核验直接前一组并迁入离线历史

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　已通过本机真实 Tailcat 回环验收（2026-12-30，macOS arm64）。S13、S14、S22 通过。

**直接前置**　[T17 管理设备遗失或交接无法续办时重建组](17-rebuild.md)

**设计依据**　[ADR 0002](../../../docs/adr/0002-separate-device-discovery-from-pairing.md)、[ADR 0005](../../../docs/adr/0005-transfer-or-rebuild-device-group.md)、[ADR 0007](../../../docs/adr/0007-separate-replica-proof-from-membership.md)

## 要交付的行为

B 重建后，仍在直接前一组的 C 可以通过专门的重建迁移流程补齐证明。两端同意、断开旧组并得到新资格后，C 的离线修改才会进入新组。

## 验收条件

- [x] B 仅有旧组第 3 版，C 到第 5 版才加入。允许 C 补充可信签名名单和必要交接凭证，双方核对组别、名单延续、签发权、原成员身份及原副本证明。告知双方只能排除已经知道的移除。
- [x] 分别验证任一方已知第 6 版移除 C、同版冲突、异组、缺少交接凭证、仅持他人名单和任一方取消。拒绝迁移并保留原目录，不传待办。普通配对不能带入跨组历史。
- [x] 双方确认目标及全部历史合并后，C 先停止所有旧连接，再配对取得新身份并核验新名单。获准前无待办交换，获准后按暂停设置补齐离线修改。中断不自动重连旧组。
- [x] 连续重建 G₀ 到 G₁ 再到 G₂。一直留在 G₀ 的 C 不得直接带目录进入 G₂，可保留旧目录并用空目录申请。组内管理权多次转交不改变组别。

## 验证方式

从独立副本走一次完整迁移，记录断旧组、获准和第一条新组操作的顺序。给旧组留下可联络的成员，检查两个组不会同时同步。异地签发和计时由 T19 补齐。

## 场景与用户故事

- [S13 B 持有旧组第 3 版名单，C 带来第 5 版和离线修改（Q43）](../../../docs/tailcat.md#s13) · [用户故事 13](../spec.md#story-s13) · [验收记录](../acceptance.md#record-s13)
- [S14 C 提供第 5 版，但已知第 6 版移除 C，或同版名单冲突（Q43）](../../../docs/tailcat.md#s14) · [用户故事 14](../spec.md#story-s14) · [验收记录](../acceptance.md#record-s14)
- [S22 G₀ → G₁ → G₂ 连续重建，C 一直属于 G₀（Q52）](../../../docs/tailcat.md#s22) · [用户故事 22](../spec.md#story-s22) · [验收记录](../acceptance.md#record-s22)

## 本次验证结果

2026-12-30，以 `885fe41` 加本地 T17 重建实现为基线。macOS arm64、Go 1.27.5、Tailcat v0.8.0、Node 26.15.0。用本机 DERP/STUN、独立临时状态目录、合成身份和待办。通过本机 API 驱动实际传输和同步引擎。远程跨网、完整中断续办、转交后重新核验分别由 T19、T20、T21 验收。

### S13 补齐前组记录并迁移

[真实回环测试](../../../internal/netx/migration_test.go) 的 TestTailcatMigrationHistory 按以下顺序观察。

1. A 创建组，加入 B、D。B 仅有第 3 版，暂停全部并重建。旧组 A → D 在第 4 版完成交接，D 第 5 版加入 C。C 和 D 双向核验。C 对 B 的原副本设置单独暂停。B、C 各新增一条独立待办。
2. B 开私密核验窗口，C 申请。两端显示同一组号对和原成员身份。B 核验 C 提供的名单、A → D 的交接、两把原身份密钥的持有证明和新成员公钥。C 核验 B 的前组身份与新管理资格。提前确认被拒绝，C 仍能联系 D。B 批准不改变成员数、名单版本或任一操作向量。
3. 在 B 的正式配对处理器登记 C **之前**，观察 C 已独立、迁移待完成、旧对端为零。B 随后从第 1 版变为第 2 版。C 复核结果后按新身份入组。核验和同步地址均已更换，D 通过旧地址不能再核验 C。旧连接、临时私密入口未写入新组名单。
4. 重启 B、C，原有全局和逐副本暂停仍在。解除后才交换操作。两端各有相同两条待办、两个来源和相同向量，D 没有取得新组待办。重复提交未增加成员。

### S14 拒绝与撤销

- TestTailcatMigrationRemoval 分别在 B 看到第 6 版后重建、C 收到移除、批准后 C 才收到移除三个停点验证。第 5 版不能恢复已失效的身份。两端均无新增待办，C 保留本地编辑。
- TestTailcatMigrationEvidence 对合成记录重签，分别在真实核验通道送入有效签名的同版不同名单、缺交接记录的名单和只有他人名单而无持有证明的请求。均返回 409，两端名单、申请状态和待办不变。异组和跨代由 TestTailcatMigrationOneGeneration 验证。
- TestTailcatMigrationCancel 复核普通邀请、迁移入口互不代用。任一端否定、管理端撤销、申请端在批准后取消均未断开 C 与旧组的核验。TestTailcatMigrationInterrupted 在断开后注入传输身份重置失败，重启不联系旧组，能离线编辑和本机取消。
- [组状态测试](../../../internal/group/migration_test.go) 另验错误签名、错误目标、替换新地址、缺少任一证明、迟到同步租约、断开后撤批、6 次并发兑换仅登记一次、取回原结果及保留期限。TestMigrationRememberKnownRemoval 在 D 补交第 6 版移除后取消申请，重启 B 再拒绝 C 的第 5 版。撤销申请不能抹去已核实的移除。
- TestTailcatEntranceIsolation 补齐五条本机路由。临时核验入口另验拒绝直接读待办、同步、普通配对、正式兑换、本机审批、管理和关停。

### S22 连续重建

先让 B 从 G₀ 重建 G₁。D 从空目录加入，B → D → B → D 三次转交后组号仍为 G₁。B 再重建 G₂，C 一直只持有 G₀。使用 G₂ 迁移入口或普通邀请都不能带入 C 的原目录。另一个空目录能加入 G₂，C 的原身份及离线编辑不变。

### 三端交互

- [CLI](../../../cmd/migration_test.go) 中英文实际启动后台，核对错误目录、命令行多余参数、专用标准输入、两次确认、空输入、等待批准、取消和完成。只在显式开启时返回入口，状态及申请结果不回显。
- [TUI](../../../internal/tui/migration_test.go) 核对双语提示、粘贴隐藏、取消、目标绑定及窗口不足禁止确认。另用临时夹具在 60×18 伪终端分别于两端确认、返回、重新确认，检查组状态及离线待办同步。首轮中文驱动退出码 1，未提供具体失败步骤。改进夹具退出与异常记录后，中英文分别通过，未因该退出调整产品行为。
- 临时 Go overlay 连接两台运行中后台，Chromium 中英文在 320、375、720、1200 像素宽度检查核对信息和确认提示。两端显示一致，无横向溢出。取消后可重新开窗，Escape 返回核对页。成功后原身份发生变化，B 取得离线编辑。临时浏览器及伪终端夹具未写入仓库。
- 三端步骤见[中文使用说明](../../../docs/README.zh-CN.md#migrate-group)，授权和断开顺序见[协议](../../../docs/protocol.md#previous-group-migration)。

### 可复现验证

在仓库根目录逐条执行。回环测试自行启动中继，使用临时目录并清理。

```sh
export GOPROXY=off GOFLAGS=-mod=readonly
cases='^Test(Migration|TailcatMigration|Rebuild|TailcatRebuild|TailcatSuccessionFork|TailcatEntranceIsolation)'
go test -race -count=5 -timeout=400s -run "$cases" ./internal/group ./internal/netx ./internal/tui ./cmd
go test -race -tags lite -count=5 -timeout=400s -run "$cases" ./internal/group ./internal/netx ./internal/tui ./cmd
go test -count=1 -timeout=420s ./...
go test -tags lite -count=1 -timeout=420s ./...
go test -race -count=1 -timeout=500s ./...
go test -race -tags lite -count=1 -timeout=500s ./...
make check
go mod verify
go mod tidy -diff
gofmt -l .
node --check internal/api/web/app.js
git diff --check
```

- 两种构建各 4 包通过五轮定向竞态检测。补强取消后的已知移除持久化后，单独执行 `go test -race -count=1 -run '^TestMigrationRememberKnownRemoval' ./internal/group` 通过，再运行最终版全仓四组，每组 13 个包通过。
- 多套回归同时运行时，首次 `make check` 在 TestTailcatRosterAckRestart 报 `Server did not stop within 5s. Retry after it exits.`，清理时另报 `state directory is in use`。保留原超时和锁，单独执行 `go test -race -count=5 -run '^TestTailcatRosterAckRestart$' -timeout=180s ./cmd` 通过。串行重跑 `make check` 通过。
- 模块、格式、网页语法和差异检查通过。临时目录执行 `make release-local`，macOS arm64、Linux amd64、Windows amd64 的 full、lite 共六份产物经 `shasum -a 256 -c checksums.txt` 校验通过。仅在 macOS 运行测试，未发布产物。
