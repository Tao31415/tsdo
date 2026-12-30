# T11 · 按可信名单移除设备并保留历史

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　已完成（2026-12-29，真实 Tailcat 回环）。S40、S41 通过。

**直接前置**　[T06 在管理设备离线时接纳新成员并补齐历史](06-offline-member.md)

**设计依据**　[ADR 0003](../../../docs/adr/0003-single-device-group-administration.md)、[ADR 0004](../../../docs/adr/0004-eventual-revocation-with-retained-history.md)、[ADR 0007](../../../docs/adr/0007-separate-replica-proof-from-membership.md)

## 要交付的行为

A 移除 C 后，各成员在获知时立即执行。用户能区分连接失败与已知移除，仍可查阅原有历史并继续离线编辑。

## 验收条件

- [x] 只有正确副本上的现任管理设备可以移除。新名单专门撤销目标成员身份，管理设备立即执行。其他成员可转交名单，尚未收到变更时可能仍与 C 互通。
- [x] 让 B 先接收 C 的修改再获知移除。采用名单即阻止新连接、终止已有双向传输并拒绝旧名单。B 仍可把已收操作交给 A，原始来源保留为 C，已交付数据不回滚。
- [x] C 只有连接失败时显示“无法连接，成员资格未确认”，取得可信移除证明后才显示“已被移除”。两种状态均可继续编辑和停止本机与原组联系。
- [x] 旧结果、原副本证明和旧连接均不能单独恢复被撤销资格。已生效结果的重取及暂停期名单更新分别在 T04、T09 可用后交叉验证。

## 验证方式

在存量连接活跃、离线和重新拨号三种状态下，观察新旧名单到达前后的读写权限。记录 A 未收到 B 确认的事实，完整的确认进度由 T12 验收。

## 场景与用户故事

- [S40 B 未收到移除 C 的名单，先收到 C 的修改](../../../docs/tailcat.md#s40) · [用户故事 40](../spec.md#story-s40) · [验收记录](../acceptance.md#record-s40)
- [S41 C 离线归来，其他成员已拒绝 C](../../../docs/tailcat.md#s41) · [用户故事 41](../spec.md#story-s41) · [验收记录](../acceptance.md#record-s41)

## 本次验证结果

2026-12-29，在 `5414c8d` 基础上的 T11 本地工作树验证。macOS arm64、Go 1.27.5、Tailcat v0.8.0。所有服务均使用隔离目录、合成机器资料与待办，通过绑定副本的本机 API、真实 Tailcat 和回环 DERP/STUN 运行。未发布版本。

### S40 在获知时断开，保留已收历史

1. [三后台验收](../../../cmd/revoke_test.go)的 `TestTailcatRemoveKeepsRelayedHistory` 先让 A、B、C 拿到第 3 版，再停止 B、C。A 移除 C，名单升到第 4 版，只有 B 显示未确认。停止 A 后重开 B、C。此时 C 新建待办，B 仍持第 3 版，收到了这条操作。
2. B 暂停全部。停 C、开 A 后，B 采用第 4 版且保持暂停，B 已有快照未变，A 的向量仍空。恢复已移除身份被拒。再停 A、开 C，只有 B 能向 C 提供移除证明。C 显示已被移除，第二条本地待办重启后仍在。解除 B 的全局暂停并重开 A，两端仅收敛第一条待办，待办 ID、清单、全部操作向量和原始来源 C 均已核对。T11 阶段的 A 只看到待确认。[T12 复验](12-roster-ack.md#本次验证结果)中另行等待并核实 B 对第 4 版的签名确认。
3. [四端代转](../../../internal/netx/revoke_test.go)中，B 停在第 3 版，D 入组后取得移除 C 的第 5 版。A 离线后，由首次接触 B 的 D 转交。B 采用第 5 版，取消正在向 C 发出的拉取，未写入响应。
4. [存量连接与重拨](../../../internal/netx/revoke_test.go)先验证两个方向均能拉取。移除后，入站空闲 TCP 在两秒内关闭，旧的出站授权不可用，旧名单核验只返回独立证明。相同密钥重拨不能读区间，状态不再列出该对端。[中断传输](../../../internal/netx/pause_test.go)另在拉取回包前和推送正文剩最后一字节时撤销，均未新增操作。
5. [版本与证明](../../../internal/group/revoke_test.go)核实改写加入版、来源、证明、目标或留组成员资料均不能构成可信延续。旧成员 ID 不可再登记。新加入的 D 不在上次移除的等待名单中。再次移除后，以最新一次移除重新列出等待成员。最后只剩管理设备时可以确认结束组。

### S41 资格与本机退组

- [两种离线路径](../../../cmd/revoke_test.go)均先让两端同步一条待办，停成员，再分别保留登记或在管理端移除。管理端停服期间，原成员重启后只显示连接失败、资格未确认，仍能写入。第二条路径随后重开管理端，成员核实独立证明后才显示已被移除，仍能继续写入。空证明和成员、节点、原副本证明、版本、签名任一不符均不能认定移除。
- 两种状态分别验证错误组别、成员、版本及未确认退组被拒。确认退组后未改管理端名单，原始证明文件逐字节相同，重启后没有旧对端、手动同步被拒。本机和原组各自新增待办，管理端另加一台设备后，本机没有采用新名单或交换修改。普通邀请不能恢复原目录资格。
- 三端均保留本机历史和来源入口。管理设备不能按普通成员退组。T12 已复验每次移除的签名确认、代转和跨版本追溯。[T13 实测](13-leave-rejoin.md#本次验证结果)已复验两条原目录重配路径。本次没有真机跨网、组播隔离或 10 台设备验收。

### 组合回归与三端双语

- S29 的[错目录测试](../../../cmd/pause_test.go)中，两种语言下借用其他目录端口加入、签发邀请、暂停、恢复、移除和退组均被拒。无前缀或旧实例前缀移除返回 412。组、版本、完整成员 ID、确认值均核对。管理端不得移除自己，普通成员不得移除其他成员。配对、名单核验、同步和临时附近窗口均拒绝本机两个管理入口。
- S34 的[丢响应恢复](../../../internal/api/delivery_test.go)分别丢弃兑换响应和收件确认请求，移除后推进时钟六分钟并重启双方。重试只得到已被移除的状态，不能二次恢复。真实配对隧道另测丢弃首次成功响应、移除、取回及确认。原始回执和成功时间不变，未恢复同步。既有测试覆盖成功满 24 小时和已确认的清理。S45 的两层暂停回归和 S40 的暂停期间执行移除均通过。
- 用临时演练程序驱动三台同名真实后台，分别构建 CLI、打开 60×18 伪终端和 Chromium。每端中英文各执行一次完整流程，先取消后确认移除 C，再让 C 在已移除状态、B 在断联状态分别取消和确认本机退组，核对最终状态及本地待办。CLI 还检查错误参数和非管理员，TUI 使用方向键、`d`、`l`、`n`、`y`，另有[过期确认测试](../../../internal/tui/devices_test.go)。
- Web 在 320、375、720、1200 像素宽度检查对话框、成员行及按钮边界。两个窗口分别选择不同成员，另一窗口保存新名单后，旧确认自动失效。被移除者仅作为历史来源保留。退组时另一窗口也取消旧确认。未出现页面异常。三端用法见[中文说明](../../../docs/README.zh-CN.md#remove-device)。
- 最初连续两轮出现 `idle connection was not closed`、`stalled transfer not interrupted` 和 `outbound transfer to C did not stop`。直接停用隧道会丢弃 TCP 关闭报文。改为立即取消授权和传输、关闭 TCP、移出连接缓存，再给底层路由 250 毫秒发送关闭报文。挂起拉取的测试先读完请求体，确保服务端能观察客户端断开。修正后连续三轮竞态测试通过。

### 复现命令与结果

```sh
set -e
export GOPROXY=off GOFLAGS=-mod=readonly
make check
go test -count=1 -timeout=240s ./...
go test -tags lite -count=1 -timeout=240s ./...
go test -race -count=1 -timeout=240s ./...
go test -tags lite -race -count=1 -timeout=240s ./...
go test -race -count=5 -timeout=320s \
  -run 'Revoke|Remove|Removal|Leave|Pause|TestTailcatOfflineAdmin|TestTailcatUpgradeAndRelay|TestTailcatRelayMultiPage|TestTailcatDivergentPrefix|TestTailcatEntranceIsolation|TestTailcatImmediateGapRepair|TestTailcatFirstContact|TestReplicaPortReuse|TestSameNameDevicePanel|TestTailcatRecoveryRequiresCurrentRoster|TestRecoveryAfterLost' \
  ./cmd ./internal/api ./internal/group ./internal/netx ./internal/tui
go mod tidy -diff
go mod verify
git diff --check
```

以上全部通过。以 `go test -json` 统计，最终四轮全包测试每轮 13 个包执行测试，105 个顶层测试和 72 个子测试通过，未跳过用例。五轮重点竞态测试合计 155 个顶层测试和 105 个子测试通过，无跳过。另用临时测试覆盖文件驱动实际程序和回环后台，CLI、TUI、Web 中英文各一次，每次核对管理端移除、已移除者退组、未确认者退组。临时演练文件未入库。

按 [T08 编译命令](08-origin-info.md#跨平台编译)生成 darwin/arm64、linux/amd64、windows/amd64 两种标签的 6 个程序。SHA-256 全部通过。每组另编译 13 个测试程序，共 78 个，逐个核对文件格式和架构。仅 macOS 实际执行。工作树文档的本地相对链接和锚点检查通过。
