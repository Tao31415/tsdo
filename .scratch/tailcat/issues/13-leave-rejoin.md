# T13 · 本机退组后用原目录重新配对

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　已完成（2026-12-30，真实 Tailcat 回环）。S23、S26 通过。

**直接前置**　[T04 断线后取回同一次兑换结果](04-redemption-result.md)、[T11 按可信名单移除设备并保留历史](11-revoke.md)

**设计依据**　[ADR 0002](../../../docs/adr/0002-separate-device-discovery-from-pairing.md)、[ADR 0003](../../../docs/adr/0003-single-device-group-administration.md)、[ADR 0007](../../../docs/adr/0007-separate-replica-proof-from-membership.md)

## 要交付的行为

普通成员可以主动断开本机与原组的全部联系，保留原始历史和原副本证明。回到原组时要重新获准，离组期间的操作随历史一并合并。

## 验收条件

- [x] B 退组后立即停止原组的名单交换、待办同步和重连，重启仍独立使用。A 的名单不会随之改动。退组不删除原副本证明，也不给该证明同步权。
- [x] 分别验证 B 主动退组后由 A 移除旧登记、B 已被移除两条路径。A 已无旧登记时，经重新配对取得全新成员身份，明确告知离组修改也会双向合并，保留原始来源及连续序号。
- [x] A 的名单仍列有旧身份时拒绝普通邀请重复登记，提示须明确替换。保留原目录不能直接加入另一现有组。指定替换见 [T14 实测](14-replace-member.md#本次验证结果)。
- [x] 只持有证明、缺失证明、检测到副本冲突分别验证。前者无法直接恢复访问，后两者不能认领旧身份或合并历史。给出保留目录、另建空目录加入的指引。

## 验证方式

用 A 与 B 在离组期间分别编辑，包括删除和恢复。对照退组前后名单、重启后的联系状态和重新获准后的操作向量。用同名、同地址的新目录验证不能冒认。

## 场景与用户故事

- [S23 B 主动退组或被移除，离组期间产生修改，再用原目录回到原组](../../../docs/tailcat.md#s23) · [用户故事 23](../spec.md#story-s23) · [验收记录](../acceptance.md#record-s23)
- [S26 原副本证明仍在、缺失、已发现副本冲突（Q49）](../../../docs/tailcat.md#s26) · [用户故事 26](../spec.md#story-s26) · [验收记录](../acceptance.md#record-s26)

## 本次验证结果

2026-12-30，本地 `40cc742` 加 T13 工作区改动，macOS arm64、Go 1.27.5、Tailcat v0.8.0。使用隔离目录、合成资料和本机 DERP/STUN。以下只记录可观察结果，不保存邀请、连接串和身份材料。

### S23 原目录回到原组

1. [TestTailcatRejoin](../../../cmd/rejoin_test.go) 先让 A、B 同步，再分别走 B 主动退组后由 A 移除旧登记、B 已核实自己被移除两条路径。B 主动退组时 A 的名单保持第 2 版。A 移除旧登记后升为第 3 版。两端重启，B 不能手动同步。A 删除一项，B 恢复另一项并新增一项。重新获准前 A 有 0 条可见待办，B 有 3 条，双方都未收到对方离组期间的操作。
2. B 用原目录重新配对。第 4 版仍只有两名成员，B 使用新成员身份和原来源节点。两端收敛到 2 条待办，A、B 的来源序号分别增加 1、2，删除和恢复的来源逐条相符。重启 B 后再写一条，B 的序号继续增加 1。[TestTailcatLeaveLocally](../../../cmd/revoke_test.go) 另验退组重启后原副本证明不变、无旧对端和名单更新。
3. [TestTailcatNearbyRejoin](../../../cmd/rejoin_test.go) 在回环接口发现并核对两屏。旧身份仍在时普通批准失败，移除旧身份后取消申请不修改名单、不传待办。再次核对并批准才登记新身份。[TestRosterAckEvidence](../../../internal/group/ack_test.go) 用原目录重配，旧身份的确认不会转给新身份。
4. [TestRejoinReceiptAfterRestart](../../../internal/api/delivery_test.go) 丢弃首次成功兑换响应并重开双方。取回只提交原申请，若再次被移除则仍显示已移除。取消或满 24 小时后放弃申请均恢复原组限制。管理员清掉残留登记后才能重试。
5. 前序实测已用真实 CLI、伪终端和 Chromium 走通中英文主动退组、已被移除两条路径。网页检查宽度为 320、375、720、1200 像素。[TestRejoinPanel](../../../internal/tui/devices_test.go) 回归双语合并提示、取消、冲突时禁用入口及 60×18 终端布局。见[操作说明](../../../docs/README.zh-CN.md#rejoin)。

### S26 证明、冲突和保留目录

- [TestTailcatRejoinBoundaries](../../../cmd/rejoin_test.go) 验证原副本证明不能恢复同步或取回旧结果。原目录不能跨组加入。旧登记仍在时拒绝重复登记，取消的邀请不能入组。重启后双方名单和历史不变。
- 仅在已停服的测试目录模拟遗失证明，原日志仍可读写。另一个目录只沿用旧节点号时被拒绝。同名、同地址、同服务端口的空目录能使用原邀请，以新来源和新身份加入，只收到组内历史。
- [TestRejoinAfterDetectedConflict](../../../cmd/rejoin_test.go) 让相同来源、相同序号对应不同操作。双方发现冲突后，退组、移除并重启仍拒绝原目录重配，双方操作向量和待办不变。[签发端测试](../../../internal/group/rejoin_test.go) 另验仅管理端记有冲突时也会拒绝，并核对两端暂停设置、证明与申请的绑定。没有声称能识别所有完整目录克隆。

### 复现命令与结果

```sh
set -e
export GOPROXY=off GOFLAGS=-mod=readonly
make check
go mod tidy -diff
go mod verify
node --check internal/api/web/app.js
go test -json -count=1 -timeout=300s ./...
go test -json -count=1 -race -timeout=300s ./...
go test -json -count=1 -tags lite -timeout=300s ./...
go test -json -count=1 -tags lite -race -timeout=300s ./...
go test -json -count=5 -race -timeout=300s \
  -run 'Rejoin|TestRosterAckEvidence|TestTailcatDivergentPrefix' \
  ./cmd ./internal/group ./internal/netx ./internal/api ./internal/tui
git diff --check
```

四种全包模式各有 13 个包执行测试，119 个顶层测试、103 个子测试通过。另有 9 个包没有测试文件，未跳过任何用例。五轮重点竞态共 55 个顶层测试和 145 个子测试通过。竞态检测均未报告数据竞争。

另用临时 Go overlay 在 full、lite 的 `-race` 模式下复核并发。每种构建各做 20 轮，在准备、兑换、重启后恢复三个阶段分别并发 8 次，每阶段仅一次成功。再用两个真实后台，主动退组与已被移除每种路径各跑 5 轮。每轮同时向 B 的本机接口提交 8 次相同邀请，仅一次返回 201，其余均提示申请进行中或已入组。A 的名单只从第 3 版升至第 4 版，B 重启后身份不变，离组待办仅合并一次。临时测试未入库。

跨平台使用新的临时目录，按 [Makefile](../../../Makefile) 执行 `make DIST="$dir/cross" release-local`。设 `CGO_ENABLED=0`，对 darwin/arm64、linux/amd64、windows/amd64 分别设置 `GOOS`、`GOARCH`，按构建模式分目录执行 `go test -c -o "$out/" ./...` 和带 `-tags lite` 的同一命令。6 个主程序的 SHA-256 校验通过。用 `file` 和 `go version -m` 核对全部 6 个主程序和 78 个测试程序的格式、架构、CGO 设置及构建标签。macOS 两种程序的 `version` 与 `devices --help` 可运行，Linux 和 Windows 仅交叉编译。未做双机真机、跨网或发布验收。旧身份仍在名单时的一次性指定替换归 [T14](14-replace-member.md)。
