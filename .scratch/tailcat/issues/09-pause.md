# T09 · 分别暂停指定设备与全部同步

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　已完成（2026-12-29，真实 Tailcat 回环）。S45 通过。

**直接前置**　[T06 在管理设备离线时接纳新成员并补齐历史](06-offline-member.md)

**设计依据**　[ADR 0001](../../../docs/adr/0001-use-tailcat-for-all-sync.md)、[ADR 0004](../../../docs/adr/0004-eventual-revocation-with-retained-history.md)、[ADR 0007](../../../docs/adr/0007-separate-replica-proof-from-membership.md)

## 要交付的行为

B 可以只暂停与 C 的双向同步，也可以暂停所有组成员。解除任一设置时，另一层设置继续生效。

## 验收条件

- [x] 暂停 C 后，B 与 C 不再直接发送和接收操作，包括即时推送、周期补齐、手动同步和已有连接。B 与 A 仍能互通，也可能经 A 收到来源为 C 的修改。
- [x] 叠加全局暂停并重启，双向待办传输保持停止，名单验证与更新仍可用。解除全局暂停后 A 恢复，C 仍暂停且界面可见。
- [x] 反过来，在全局暂停期间解除逐台暂停。全局暂停解除前不传待办，解除后仅对仍有资格的成员补齐历史。恢复不能替代重新入组。
- [x] 同名设备不混淆，暂停按本地副本独立保存。另一目录借用该端口操作时被拒绝，不影响原设置。

## 验证方式

控制 A、B、C 可达关系，分别验证直连被停、第三方仍可转交、全局停传及重启后恢复。先用新名单验证暂停不阻断更新，再与 T11 复验暂停期间的移除。

## 场景与用户故事

- [S45 B 暂停 C，随后暂停全部并重启](../../../docs/tailcat.md#s45) · [用户故事 45](../spec.md#story-s45) · [验收记录](../acceptance.md#record-s45)

## 本次验证结果

2026-12-29，macOS arm64，Go 1.27.5，Tailcat v0.8.0。基于 `b27610b` 和 T03–T08 本地工作树。使用隔离状态目录、合成机器信息和待办、真实后台、回环 DERP/STUN 与 Tailcat 隧道。所有操作从本机实例前缀进入。测试没有使用真实个人资料或外部配对服务。

### S45 两层暂停与历史转交

[四后台验收](../../../cmd/pause_test.go)使用同名设备 A、B、C，添加 D 触发新名单。每次检查隔离效果时，两端分别手动触发三轮，每轮再等两个 250 毫秒周期。对比双方完整快照，包括来源向量、清单和待办。

1. A 是管理设备。第 3 版名单下，三端先同步 C 的一条待办。停止 A，B 只暂停 C。B、C 各新增一条，两端各自保持两条。重启 A 后三端收敛为三条。B 收到 C 新增的待办，来源仍为 C。
2. B 叠加全局暂停后停服。A 新增待办并批准 D。重开 B，名单从第 3 版更新到第 4 版，两层暂停都保留。B 仍可新增待办。B 和 C 各有四条，内容与向量各自保持原样。B 的暂停没有写进 C 的设置。
3. 停止 D。B 解除全局暂停后与 A 补齐到五条，C 仍显示逐台暂停。停止 A，C 新增第六条，B 仍只有五条。B 再次全局暂停，期间只恢复 C，手动同步仍被拒。最后解除全局暂停，B 与 C 的六条待办、清单和向量一致，B 的普通成员身份和名单版本未变。

### 入口、并发和反例

- [真实隧道测试](../../../internal/netx/pause_test.go)先授权并成功读取，再暂停相同成员。拉取、推送、区间读取均返回 403，未进入同步处理函数，原快照未变。恢复后正常读取和推送。出站已缓存的授权也不能绕过本机暂停。
- 双方全局暂停，仅启动旧名单 B 的外拨循环。B 主动从 A 取得第 3 版名单，未进入任何待办处理函数。另在拉取回包延迟时暂停，旧回包未落盘。恢复后在一小时周期到来前自动补齐。再向已授权连接只写入除末字节外的推送正文，暂停能在三秒客户端超时前返回。解除暂停后补写旧正文没有新增操作，新请求成功。
- [偏好与收件确认](../../../internal/group/pause_test.go)验证确认回包不能覆盖在途修改，最后一条逐台设置清空后重开仍保留全局暂停。篡改本机偏好后拒绝使用损坏的组记录。
- 本机只接受当前组、名单版本和完整成员 ID 或 `all`。旧版本、其他组、本机、名称、节点号、截短 ID、空目标、重复或空布尔值被拒。错目录 CLI 的邀请、暂停、恢复全部被拒。没有实例前缀或旧前缀返回 412。另在[三个专用入口](../../../internal/netx/tailcat_test.go)和[临时配对窗口](../../../internal/netx/nearby_test.go)验证不能远程设置暂停。

### 三端双语

- 实际构建的 CLI 连接三台同名测试后台。中英文各跑逐台暂停、全局暂停、手动同步拒绝、先解除逐台再解除全局，逐步核对本机名单。命令和短号规则见[使用说明](../../../docs/README.zh-CN.md#pause-sync)。自动测试另覆盖短号冲突及错误目录。
- 60×18 真实伪终端两种语言均通过。用 `v`、↓、`p` 暂停选中成员，`g` 叠加并解除全局暂停，再按 `p` 恢复原目标。每步核对实际状态。[面板回归](../../../internal/tui/devices_test.go)另验管理端、选择保持与反向解除。
- Chromium 双窗口在 320、375、720、1200 像素宽度检查对话框及按钮边界。两种语言、两种解除顺序、另一窗口自动刷新、同名区分和本机无逐台按钮均通过。两次手动同步返回预期的 409 并给出对应语言的恢复提示，无未捕获页面异常。临时演练脚本不入库。

### 排查与边界

最初新增的测试依次复现 `pause returned 405`、`paused devices exchanged operations`。接入本机接口与双向传输检查后，反向解除出现 `pause returned 503`。清空最后一条逐台偏好时，空数组与落盘省略字段的签名编码不一致。统一空值编码后，重启和反向解除通过。测试中明确按来源节点取操作切片。

[T11 实测](11-revoke.md#本次验证结果)已复验暂停期间移除与恢复不能重新授权，[T14 实测](14-replace-member.md#本次验证结果)已复验原副本换身份后的暂停继承和手动恢复。S30 双机与 Wi-Fi 组播隔离、T10 真机跨网和 10 台设备分批重连不计入 S45。

### 复现命令与结果

```sh
set -e
export GOPROXY=off GOFLAGS=-mod=readonly
make check
go test -count=1 -timeout=240s ./...
go test -tags lite -count=1 -timeout=240s ./...
go test -race -count=1 -timeout=240s ./...
go test -tags lite -race -count=1 -timeout=240s ./...
go test -race -count=5 -timeout=240s \
  -run 'Pause|TestTailcatOfflineAdmin|TestTailcatUpgradeAndRelay|TestTailcatRelayMultiPage|TestTailcatDivergentPrefix|TestTailcatEntranceIsolation|TestTailcatImmediateGapRepair|TestTailcatFirstContact|TestReplicaPortReuse|TestSameNameDevicePanel' \
  ./cmd ./internal/group ./internal/netx ./internal/tui
go mod tidy -diff
go mod verify
git diff --check
```

全部通过。四轮全包测试每轮 13 个包执行测试、9 个包无测试文件，95 个顶层测试和 70 个子测试通过，无用例跳过。五轮重点竞态测试共通过 85 个顶层测试、35 个子测试。全包回归包括 T07 附近配对、T08 待批期间刷新地址和离线转交。测试统计使用 `go test -json`。

按 [T08 跨平台命令](08-origin-info.md#跨平台编译)另用临时输出目录编译，设置 `CGO_ENABLED=0`。darwin/arm64、linux/amd64、windows/amd64 两种构建标签的 6 个程序通过 SHA-256 校验，6 组各编出 13 个测试程序，文件类型与目标一致。仅 macOS 实际执行。无遗留测试失败。
