# tsdo 免登录同步交接 · T11、T12 本地验收完成

## 1. 当前总目标与验收标准

完成 [T11 移除设备](.scratch/tailcat/issues/11-revoke.md)。[S40](docs/tailcat.md#s40) 和 [S41](docs/tailcat.md#s41) 已通过。各副本获知移除后断开直接访问，保留并能转交已收操作，只有可信证明才能认定已移除。断联和已移除两种状态下均可离线编辑、本机退组。[S29、S34、S45](.scratch/tailcat/acceptance.md) 的交叉验证通过。

完成 [T12 名单确认](.scratch/tailcat/issues/12-roster-ack.md) 的 [S42](docs/tailcat.md#s42)、[S43](docs/tailcat.md#s43)、[S44](docs/tailcat.md#s44)。管理设备逐次显示留组对端的确认版本，支持其他成员代转、跳版和清理过期结果后的核验。未收到确认时不推断对方未执行。

用户最后要求暂不发布，只把本轮改动合成一个提交更新本地 `main`。基线 `5414c8d`，用 `git log -1 --oneline` 读取本地提交。未推送、未打标签、未发布，未改外部工单。远端 CI 仅覆盖基线。T01–T09、T11、T12 已交付当前范围，剩余 12 项。T07 的 S30 双机同名、Wi-Fi 组播隔离仍待真机验证，T10 保留。

## 2. 已完成改动清单

本轮共 53 个文件。完整测试证据见 [T11 实测](.scratch/tailcat/issues/11-revoke.md#本次验证结果)和 [T12 实测](.scratch/tailcat/issues/12-roster-ack.md#本次验证结果)。精确路径清单用 `git diff --name-status 5414c8d HEAD` 获取。

- `internal/group/revoke.go` 的 Removal、admissions、extends、Remove、AcceptRemoval、Leave、CanRemove、CanLeave 负责版本延续、单独签名证明、管理端撤销和本机退组。退组保留签名归属与原副本证明，清除成员私钥、私有目录和待确认回调。
- `internal/group/record.go`、`internal/group/group.go` 的 Roster、record.valid、status 和 End 分开持久化名单、个人移除证明和退组签名。管理端 LastRemoval 和 Member.Unconfirmed 只标记最近一次移除时已在组内的留组对端。不会根据在线推测确认。
- `internal/group/invite.go` 的 addMember 拒绝复用已移除身份。`internal/group/result.go`、`internal/group/join.go`、`internal/api/delivery.go` 的 Challenge、Deliver、CommitJoin、retrieve 在取回和确认路径附带、核实移除，保留原回执签章和时限。
- `internal/group/sync.go`、`internal/group/pause.go` 的 Accept、Present、Network、CommitTransfer 在采纳名单时取消传输，串行化最后的本地合并。`internal/netx/verify.go`、`internal/netx/tailcat.go` 的 gate、exchange、track、disconnect、retire 关闭双向 TCP 并清掉授权。旧成员经核验只能取得本人的独立证明。
- `internal/sync/engine.go`、`internal/sync/handler.go`、`internal/sync/proto.go` 的 merge、HandlePush、Status 拒绝失效传输，排除陈旧对端，区分失败与已证实移除。
- `internal/api/group.go`、`internal/apiclient/client.go`、`internal/apiclient/devices.go` 提供本机 remove、leave、结果状态和成员提示。`cmd/devices.go`、`internal/i18n/i18n.go`、`internal/tui/devices.go`、`internal/api/web/app.js`、`internal/api/web/index.html` 接入双语操作、确认与取消。CLI 用 `devices remove <成员短号>` 或 `devices leave`，TUI 按 `v` 后选成员按 `d`，本机退组按 `l`。
- 测试覆盖 `cmd/revoke_test.go`、`cmd/pause_test.go`、`internal/group/revoke_test.go`、`internal/api/delivery_test.go`、`internal/netx/revoke_test.go`、`internal/netx/pause_test.go`、`internal/netx/tailcat_test.go`、`internal/netx/nearby_test.go`、`internal/tui/devices_test.go`。
- 文档更新 `README.md`、`docs/README.zh-CN.md`、`CHANGELOG.md`、`docs/architecture.md`、`docs/protocol.md`、`docs/tailcat.md` 和 `HANDOFF.md`。本地记录在 `.scratch/tailcat/README.md`、`.scratch/tailcat/spec.md`、`.scratch/tailcat/acceptance.md` 和 `.scratch/tailcat/issues/` 下的 `01-local-replica.md`、`04-redemption-result.md`、`06-offline-member.md`、`09-pause.md`、`11-revoke.md`、`12-roster-ack.md`。

- T12 的 `internal/group/ack.go` 实现 `ackHistory`、`validAcks`、`mergeAcks`、`acknowledge`、`progress`。在 `internal/group/record.go` 保存成员签名，在 `internal/group/sync.go` 的 `Present` 和 `Accept` 中核实并代转。断开回调未结束时不产生本机新确认。`internal/group/revoke.go` 移除签发人时清理其确认，`internal/group/group.go` 的 `Status.Removals` 只在管理端显示，保留每次移除的目标身份和版本。
- T12 在 `internal/apiclient/devices.go`、`cmd/devices.go`、`internal/tui/app.go`、`internal/tui/devices.go`、`internal/i18n/i18n.go` 和 `internal/api/web/{app.js,index.html}` 提供双语确认记录。CLI 用 `tsdo devices`，TUI 按 `v`、`h` 后用左右键切换记录，网页展开「添加设备 → 名单确认」。
- T12 新增 `cmd/roster_ack_test.go`、`internal/netx/roster_ack_test.go`、`internal/group/ack_test.go`。更新 `cmd/revoke_test.go`、`internal/group/nearby_test.go` 和 `internal/tui/devices_test.go`。

## 3. 已运行验证与真实结果

2026-12-29，macOS arm64、Go 1.27.5、Tailcat v0.8.0。仅隔离目录、合成资料和本机回环 DERP/STUN。交接记录中 T11 阶段的[复现命令与结果](.scratch/tailcat/issues/11-revoke.md#复现命令与结果)如下。

- 设 `GOPROXY=off GOFLAGS=-mod=readonly`。T11 的 `make check`、`go test -count=1 -timeout=240s ./...` 及加 `-tags lite`、`-race`、两者同时添加均通过。四轮各 105 个顶层测试、72 个子测试。五轮重点竞态合计 155 个顶层测试、105 个子测试。均无跳过。
- `go mod tidy -diff`、`go mod verify`、`node --check internal/api/web/app.js`、格式和本地文档链接、`git diff --check` 通过。跨平台 full/lite 六个主程序校验和、78 个测试程序架构通过。Linux 和 Windows 仅编译。
- 真实 CLI、60×18 伪终端、Chromium 中英文各跑管理员移除和两种退组，共 18 项通过。网页双窗口核对过期确认，检查 320、375、720、1200 像素。临时演练通过 Go overlay 驱动后台，脚本未入库。
- 三端时序为 A 趁 B、C 停服移除 C，A 停服后 C 新编辑并交给仍持旧名单的 B。B 全局暂停时采用新名单并能独自向 C 交付证明，解除暂停后 A 收到 B 转交的操作，来源和向量仍为 C。四端另验 A 离线时 D 向 B 转交第 5 版，B 从第 3 版直接采纳，中止对 C 的拉取。
- 曾出现 `idle connection was not closed`、`stalled transfer not interrupted` 和 `outbound transfer to C did not stop`，均已修复。当前无遗留测试失败。

T12 复验见[命令与结果](.scratch/tailcat/issues/12-roster-ack.md#复现命令与结果)。最终 `make check`、模块检查、Web 语法和四轮全包测试通过，每轮 110 个顶层测试、85 个子测试，无用例跳过。五轮重点竞态共 95 个顶层测试、75 个子测试通过。交叉编译检查 6 个主程序和 78 个测试程序。四端 B 全局暂停时经 D 代转，重复转交只计一次。另用六个隔离目录让 B 从第 4 版直达第 8 版。第 6、7 版的移除分别记录第 8 版确认。保持外层签名有效并逐项去掉内层证据均不计入。受控时钟推进 24 小时零 1 分钟，旧结果清理、服务重启后首次验证和重复核验均通过。真实 CLI、60×18 伪终端和 Chromium 中英文验证了待确认和已确认两种状态。Linux 与 Windows 只做交叉编译。

## 4. 未完成事项与下一步第一条指令

1. 本轮到本地 `main` 为止。继续前执行 `git status --short --branch && git log -2 --oneline`。保留本地领先提交，未经用户新指示不要推送、打标签、发布或新建外部工单。
2. 下一项建议 [T13 原目录重新配对](.scratch/tailcat/issues/13-leave-rejoin.md)。先核对[任务总表](.scratch/tailcat/README.md)、[规格](.scratch/tailcat/spec.md)、[验收清单](.scratch/tailcat/acceptance.md)、[S23](docs/tailcat.md#s23)、[S26](docs/tailcat.md#s26) 和 [ADR 0007](docs/adr/0007-separate-replica-proof-from-membership.md)。
3. 先用两个隔离目录复现 B 退组、A 移除旧登记、两端各自离线编辑后 B 原目录重配。再测 B 先被移除、证明缺失或冲突、旧身份仍在名单等分支。旧身份仍在时不得普通加入，指定替换留给 T14。新成员身份不得继承旧名单确认。

## 5. 关键约束与已排雷结论

- 连接失败、HTTP 410、在线、待办收敛、原副本证明都不能单独证明资格变更或执行确认。保留操作来源。确认仅绑定当前组的原成员身份、具体移除和已采用版本的成员变更历史。不能把新名单或私有目录交给已移除者。名单积累移除记录后留意现有 16 KiB 邀请上限，长时间反复增删的容量未做专项验收。
- 先撤销授权、取消请求并关闭 TCP，再给底层路由 250 毫秒发送关闭报文。直接先断隧道会丢关闭报文。网络关闭和等待必须放在组锁外，处理移除证明时不能等待当前传输自己退出。
- 仅使用隔离状态目录。不手动删除运行中服务的锁。不要记录真实邀请、私钥、完整连接串或个人资料。不要触碰其他工作区。遵守用户的 78–80 轮交接规则。
