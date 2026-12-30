# T06 · 在管理设备离线时接纳新成员并补齐历史

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　已完成（2026-12-29，macOS arm64，真实 Tailcat 回环）。S02、S27、S36 通过。

**直接前置**　[T05 让两个已配对副本通过独立入口同步](05-authorized-sync.md)

**设计依据**　[ADR 0003](../../../docs/adr/0003-single-device-group-administration.md)、[ADR 0006](../../../docs/adr/0006-isolate-roster-verification-from-sync.md)、[ADR 0007](../../../docs/adr/0007-separate-replica-proof-from-membership.md)

## 要交付的行为

B 离线期间 A 批准 C。A 下线后，C 携带新版名单首次联系 B。二者能独立核验并同步，仍无权变更成员。

## 验收条件

- [x] B 用旧名单启动，C 通过组内验证入口证明自己在新版名单中，B 采用后才开放正常同步。两个成员都有最新名单时也能直接互补离线修改，无需 A 上线。
- [x] 分别替换为异组名单、不可信签名、过时名单和与连接不符的身份，拒绝越权和回退，不合并未授权数据。B 与 C 都不能签发邀请、批准或移除。
- [x] 同名成员分开显示。能区分当前成员、同步对端及从未直连的历史来源，无操作的新成员仍可见。空目录获得授权后可以分批补齐完整历史，升级目录沿用来源节点号。
- [x] 发现两个活跃副本复用来源身份时停止合并并提示保留原目录。另一成员正常转交同一来源的操作仍可接收和去重。不得声称仅凭向量可以发现全部克隆。

## 验证方式

用三个独立后台改变上线顺序，保持 A 不可达。对比正版名单与拒绝样例的首次可读时点、两端来源、向量和权限。用超过单轮容量的旧日志验证多轮补齐。

## 场景与用户故事

- [S02 A 离线，B 和 C 都有最新名单和连接信息](../../../docs/tailcat.md#s02) · [用户故事 2](../spec.md#story-s02) · [验收记录](../acceptance.md#record-s02)
- [S27 新增电脑、原地升级、发现冲突各走一次](../../../docs/tailcat.md#s27) · [用户故事 27](../spec.md#story-s27) · [验收记录](../acceptance.md#record-s27)
- [S36 B 离线时 A 批准 C，随后 A 下线，C 首次联系 B](../../../docs/tailcat.md#s36) · [用户故事 36](../spec.md#story-s36) · [验收记录](../acceptance.md#record-s36)

## 本次验证结果

2026-12-29，macOS arm64，Go 1.27.5，Tailcat v0.8.0，tailscale.com v1.106.4。基于 `b27610b` 接续 T03–T05 工作树。三个独立状态目录、同名主机、不同端口，经本机 API 操作后台。使用[回环 DERP/STUN](../../../internal/testrelay/relay.go)和真实隧道。普通邀请来自 A，成员地址来自签名目录。A 在线批准 C 后停服，B 收到新版前没有 C 的地址。普通成员只能代转批准结果。

### 复现命令

```sh
export GOPROXY=off GOFLAGS=-mod=readonly
make check
go test -count=1 -tags lite -timeout=180s ./...
go test -count=1 -race -timeout=180s ./...
go test -race -count=6 -timeout=240s \
  -run 'TestTailcat|TestConflictRejectsWholeBatch|TestSameNameDevicePanel|TestIssuerRejectsDuplicateSource|TestSyncBidirectional|TestPrefixesAcrossRestart' \
  ./cmd ./internal/netx ./internal/core ./internal/tui ./internal/group ./internal/opstore ./test
go mod tidy -diff
go mod verify
git diff --check
```

### 场景和反例

| 检查 | 实测 |
| --- | --- |
| [S36 首次互联](../../../cmd/offline_member_test.go) · `TestTailcatOfflineAdmin` | A 与 B 入组后 B 停服。A 通过普通邀请接纳空目录 C，名单从第 2 版升到第 3 版。停止 A 和 C，重启 B 仍为原第 2 版。B 写入一条待办。C 启动后双方自动补齐，B 保留原身份并采用第 3 版。此时 3 名成员只有 B 写过操作。 |
| [S36 读权限](../../../internal/netx/offline_member_test.go) · `TestTailcatFirstContact` | 关闭外拨循环，保留真实服务。异组、名单签名错误、验证连接身份错配、用旧名单声称 C 已获准，核验均返回 403。每次都另测同步连接不可读，两份名单和两个快照不变。提交合法版本后收到无内容的名单变更通知，重新读盘为第 3 版，C 首次可读 B 的两条操作。持真实第 2 版证明的旧成员只能取得当前名单，不能回退或据此直读。 |
| [S02 双向离线编辑](../../../cmd/offline_member_test.go) · `TestTailcatOfflineAdmin` 后半段 | A 保持停服。B、C 分别在对方离线时写入，重开目录自动补齐为 3 条待办。B、C 序号分别为 3 和 1，来源、清单、待办及名单一致。均为普通成员，签发和取消邀请被拒，批准与移除入口尚未开放，拒绝后名单未变。T07 已复验审批，[T11 实测](11-revoke.md#本次验证结果)已复验普通成员无移除权。 |
| [S27 升级和空目录](../../../cmd/offline_member_test.go) · `TestTailcatUpgradeAndRelay` | 旧来源号和已有序号保留。空目录配对后取得 1,003 条从未直连来源的历史和升级副本的 2 条记录。重开目录按条比较来源、旧账号、地址和操作，重复接收新增 0 条。这个历史来源未获成员资格。 |
| [S27 单向拉取与转交](../../../internal/netx/offline_member_test.go) · `TestTailcatRelayMultiPage` | 周期设为 1 小时，只启用 B 外拨，B 补齐 A 的 1,003 条操作。停止 B 外拨，A 接纳 C 后关闭隧道。只有空目录 C 外拨，从 B 取到全部 1,003 条，每批上限 500。C 把末尾 5 条转交回 B，新增 0 条。再混入一条内容冲突的旧操作，返回 409，排在前面的合法新操作也未写入。 |
| [S27 两个活跃副本复用来源](../../../cmd/offline_member_test.go) · `TestTailcatDuplicateOrigin` | 两个独立目录仅用同一合成来源号，各自生成不同待办，向量相同。加入返回 409 `source_conflict`，无未决申请、无合并，双方可继续本地编辑。空目录仍能兑换原邀请。[签发端复核](../../../internal/group/invite_test.go)同样拒绝且不消耗邀请。 |
| [S27 已入组后发现冲突](../../../internal/netx/offline_member_test.go) · `TestTailcatDivergentPrefix` | 两边旧历史的末条操作和该来源向量相同，第一条内容不同。核对前缀发现分歧，双方显示来源冲突。拉取、推送、区间读取均返回 409，手动同步拒绝，未交换其他待办，本地仍能编辑。[批次测试](../../../internal/core/core_test.go)覆盖已落盘、待补缺口、同批重复、自身未发出的序号和合法转交。[摘要测试](../../../internal/opstore/prefix_test.go)复查重启、追加及缺失位置。 |

### 三端与升级实测

- 另从 `6cb6db9` 导出旧版 Core 及其本地依赖到临时目录，生成旧日志和 1,003 条第三方操作。用本次构建原地打开，核对来源号，追加操作后按上述顺序配对。A、B、C 的旧来源文件逐字节相同，B、C 的全部 4 份来源日志逐字节相同。
- 中英文 CLI 使用标准输入加入，核对 `devices`、`status`、重复来源提示与禁止签发。真实伪终端在设备页粘贴冲突邀请，核对保留原目录提示及 B、C 的三个成员短号。另有 [60×18 双语回归](../../../internal/tui/devices_test.go)覆盖滚动、同名、空历史、冲突提示及来源分离。
- Chromium 使用网页签发和粘贴，重复来源被拒，无未决申请。A 停服后 B、C 均显示 3 名同名成员、1/2 对端在线、4 个历史来源，普通成员无签发和结束入口。英文与中文在 320、375、720、1200 像素下均无对话框横向溢出。临时脚本未入库，测试服务均已停止。
- 基线新增测试曾报 `duplicate writer needs a distinct conflict warning`，原实现只提示邀请无效。改为申请端提前检查和签发端独立复核后通过。演练初次读取时空来源可能为 null，关闭 A 后在线数也会保留到最近一次成功联系超时或下一次失败。按最终状态复查通过。
- 上述检查与六轮重点竞态测试通过。关闭 CGO 后 darwin/arm64、linux/amd64、windows/amd64 的 full、lite 程序和 cmd、netx、tui 测试均编译通过。仅在 macOS 运行。没有真机跨网、附近广播、暂停或移除验收。冲突按直接对端阻塞，重启重新比较。完整目录克隆或备份回滚不受支持，不能仅凭向量识别所有克隆。
