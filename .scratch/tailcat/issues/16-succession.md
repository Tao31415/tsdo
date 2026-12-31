# T16 · 凭接任记录完成交接并核验连续转交

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　已完成真实 Tailcat 回环验收（2026-12-30，macOS arm64）。S06、S08、S09、S10 通过。

**直接前置**　[T09 分别暂停指定设备与全部同步](09-pause.md)、[T13 本机退组后用原目录重新配对](13-leave-rejoin.md)、[T15 双方确认并可续办管理权转交](15-transfer.md)

**设计依据**　[ADR 0004](../../../docs/adr/0004-eventual-revocation-with-retained-history.md)、[ADR 0005](../../../docs/adr/0005-transfer-or-rebuild-device-group.md)

## 要交付的行为

A 丢失接任回执时可由第三方代转。离线多次转交后归来的成员能从已信任的管理设备开始核验，区分缺少凭证和可信冲突。

## 验收条件

- [x] B 接任后 A 只联系得到 C。由 C 转交匹配组别、交接和接任者的接任记录，A 核验后可以按普通成员退组。仅有单方交出、异组或其他交接的记录均不足以清除续办数据。
- [x] 离线期间 A 转给 B、B 再转给 D。A 和 B 都不可用时，由其他成员提供两份凭证，归来成员逐段核验后采用 D 的有效名单。拒绝 B 以旧管理身份新签的更高版本名单。
- [x] 缺少首段或首段属于别组时，保留数据和已有信任，只暂停受影响的同步，继续向组内索取。补齐同组凭证并复验后自动解除阻塞，用户主动设置的暂停继续有效。
- [x] 同一交接同时指向两个可信接任者时持续阻塞并提示显式重建，不能靠版本号或转交人数解除。单份无效材料不形成可信冲突，交接凭证本身不授予待办访问。

## 验证方式

先断开两位前任，再按缺件、补件、冲突和无效材料四组顺序送达。检查恢复后的暂停与管理权限。T22 复用接任记录的正反例检验能否安全删除。

## 场景与用户故事

- [S06 B 已接任，A 只联系得到 C（Q64）](../../../docs/tailcat.md#s06) · [用户故事 6](../spec.md#story-s06) · [验收记录](../acceptance.md#record-s06)
- [S08 C 离线期间 A → B → D，两位前任均离线（Q48）](../../../docs/tailcat.md#s08) · [用户故事 8](../spec.md#story-s08) · [验收记录](../acceptance.md#record-s08)
- [S09 C 只收到 B → D，或第一段属于其他组（Q48、Q53）](../../../docs/tailcat.md#s09) · [用户故事 9](../spec.md#story-s09) · [验收记录](../acceptance.md#record-s09)
- [S10 同一次交接同时存在可信的 B → D 和 B → E（Q53）](../../../docs/tailcat.md#s10) · [用户故事 10](../spec.md#story-s10) · [验收记录](../acceptance.md#record-s10)

## 本次验证结果

2026-12-30，在 `ccecfe4` 之上的 T16 本地工作树验证。环境为 macOS arm64、Go 1.27.5、Tailcat v0.8.0、Node 26.15.0。所有设备均为隔离测试目录与合成身份。通过本机 API 和实际 Tailcat 核验、同步监听器连接本机 DERP/STUN。控制各端引擎的启停，排除其他在线路径提前补齐记录。此次不涉及真实跨网或 Wi-Fi 接入点组播隔离。

可在仓库根目录复现以下测试。

```sh
export GOPROXY=off GOFLAGS=-mod=readonly
go test -race -count=5 -timeout=240s -run 'Test(Tailcat)?Succession' ./internal/group ./internal/netx ./cmd ./internal/tui
```

[组状态用例](../../../internal/group/succession_test.go)、[真实回环](../../../internal/netx/succession_test.go)、[CLI](../../../cmd/handoff_test.go)和 [TUI](../../../internal/tui/handoff_test.go) 各重复 5 次，均通过。组内拒绝用例同时核对授权、原名单、续办数据和重启状态。

### S06 回执代转

1. `TestTailcatSuccessionRelay` 建立五台设备。A 把管理权交给 B，B 完成落盘时中止直连，A 只保存了交出凭证。重开 A，让普通成员先从 B 取得新版名单，再关闭 B。
2. A 直接退组被拒。只与普通成员交换后，A 从第 5 版升到第 6 版，能以普通成员退组，不能再签发邀请。
3. `TestSuccessionThirdPartyRelay` 另以三种不匹配的记录重试。异组、同组另一请求、缺接任回执均不能清除已交出状态。正确回执可由第三方代转。删除目录的实际卸载路径已由 [T22](22-safe-uninstall.md#s51-角色与交接)复验。

### S08 连续交接

C 停在第 5 版，离线期间完成 A → B、B → D。普通成员拿到 D 签署的第 7 版后，A、B、D 全部离线。C 从该成员核对两段签名，确认只有 D 为管理设备。无需重新配对。`TestSuccessionRejectsFormerAdministrator` 另让 B 基于旧身份签署含两次移除的更高版本。C 拒绝授权，原名单和权限不变。

### S09 缺件与补齐

- 使用真实核验挑战，测试副本在内存中签署只含 B → D 的材料。核验返回 HTTP 403，无待办授权。C 重开原目录仍保留第 5 版、离线待办、向量和缺件提示。只启动 C 的同步引擎，逐台与全局暂停同时生效时仍自动补齐到第 7 版。单独解除全局暂停不传待办。恢复最后一台后，双方两条待办和两个来源向量一致。
- `TestSuccessionGapOnlyHoldsSender` 分别省略首段和使用其他组签署的第一段。仅取消受影响对端的在途同步，另一台仍可交换。重复材料只通知一次。补到第 6 版不足以解锁，第 7 版完整链可由另一台提供。原入组确认尚未完成时也能重启续办。
- 初测两条路径均返回 `group_result_proof`。候选名单更新签发端时共用了原确认对象，导致本地签名失配。现已在核验前复制该对象，拒绝候选时不改变原确认。

### S10 可信冲突

- `TestTailcatSuccessionFork` 在隔离目录内保留 B 交接前的测试状态。关闭首条分支的 B 后，分别完成 B → D 和 B → E，E 再移除一名成员。C 已信任 D 的第 7 版，见到 E 的第 8 版仍保留原名单，取消在途请求，拒绝旧请求落盘。重启后拒绝按转交人数选边。D 收到证据后不能签发或移除。只知道 B 的 A 自动收到代转证据后保持第 6 版，重开仍阻塞。C 的原待办和向量不变，仍可本地新增。
- `TestSuccessionGapRevealsFork` 先给 C 孤立的 B → E，再给完整的 A → B → D。初测错误停在 `group_succession_pending`。修复后在采用候选名单前复核暂存签名，转为可信冲突并保留原名单。无效回执、重复同一接任者或只有异组材料均不能制造可信分叉。
- 三端提示保留目录、手动重建。实际重建入口由 T17 交付。本次未创建新组，未执行卸载。

### 三端反馈

CLI 和 60×18 TUI 的中英文测试覆盖缺件、冲突与管理操作限制。TUI 另验恢复后的操作入口。临时 Go overlay 仅为回环副本增加浏览器可访问的本机路由和测试停点。Chromium 在 320、375、720、1200 像素下检查中英文状态和成员行，设备弹窗均无横向溢出。补齐后提示自动消失，两层暂停保留。另让管理端先打开转交确认框再收到冲突。旧确认框自动关闭并提示名单变更，邀请与转交入口消失。「立即同步」以当前语言提示冲突。

使用临时 overlay 为上述回环副本绑定本机服务租约和测试端口。用本机编译的 `tsdo devices`、`tsdo status` 和 60×18 伪终端 `tsdo tui`（按 `v`）分别连接缺件和可信冲突副本。中英文均显示对应原因。冲突时 `tsdo sync` 与 `tsdo devices invite` 均拒绝并给出本地化解释。

### 全仓回归

以下四组均为独立执行，分别有 13 个测试包通过。

```sh
go test -count=1 -timeout=360s ./...
go test -count=1 -timeout=360s -tags lite ./...
go test -race -count=1 -timeout=480s ./...
go test -race -tags lite -count=1 -timeout=480s ./...
```

`make check`、`go mod verify`、`go mod tidy -diff`、`gofmt -l .`、`node --check internal/api/web/app.js`、`git diff --check` 通过。使用独立临时输出目录运行 `make release-local`，macOS arm64、Linux amd64、Windows amd64 的 full 和 lite 构建成功，六个产物的 SHA-256 校验均通过。本轮本地测试在 macOS 执行，构建产物未发布。

### CI 配对复测

`b3acfb4` 首轮 full 的 [分支检查](https://github.com/Tao31415/tsdo/actions/runs/52751975110/attempts/1) 和 [PR 检查](https://github.com/Tao31415/tsdo/actions/runs/52752037008/attempts/1) 分别在 TestRemoveOnlyCurrentMember、TestTailcatRemoveIdleAndRedial 报配对失败。同一提交的第二轮 full 通过，lite 的 [分支检查](https://github.com/Tao31415/tsdo/actions/runs/52751975110/attempts/2) 和 [PR 检查](https://github.com/Tao31415/tsdo/actions/runs/52752037008/attempts/2) 分别在 TestPauseCLI、TestTailcatSuccessionRelay 报同一错误。四次都在首次配对阶段，还未开始对应的业务操作。

Tailcat v0.8.0 按完整 URL 在进程内缓存 DERP 地图一小时。先前各测试只用回环端口区分 URL，端口复用时可能读到已关闭的中继。原 CI 日志未记录端口分配。本地用同一地址依次提供两个测试中继的地图，关闭首个中继后第二组配对在 11.11 秒报 `Cannot reach the issuer or relay`。现为每个测试中继分配独立 URL 路径。同一中继内仍共用缓存，应用的配对逻辑和超时保持不变。

新增 [TestPairAfterRelayMapPortReuse](../../../internal/netx/tailcat_test.go) 覆盖这一条件。以下两组均通过。

```sh
go test -race -count=20 -timeout=120s -run '^TestPairAfterRelayMapPortReuse$' ./internal/netx
go test -race -tags lite -count=20 -timeout=120s -run '^TestPairAfterRelayMapPortReuse$' ./internal/netx
```
