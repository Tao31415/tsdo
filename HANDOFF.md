# tsdo 免登录同步交接 · T16 接任记录与连续交接

## 1. 当前总目标与验收标准

2026-12-30，在 `main` 的 `ccecfe4` 基础上完成 [T16](.scratch/tailcat/issues/16-succession.md#本次验证结果)。普通成员可以代转接任回执。长期离线成员能连续核验 A → B → D。缺件只暂停受影响的待办交换并自动补齐，原暂停保持。可信分叉跨重启阻塞，三端提示保留目录并手动重建。S06、S08、S09、S10 已通过本机验收。

<details>
<summary>T15 已合并基线</summary>

2026-12-30，T15 管理权转交已通过 [PR #3](https://github.com/Tao31415/tsdo/pull/3) squash 合并到 `main`，合并提交为 [`ccecfe4`](https://github.com/Tao31415/tsdo/commit/ccecfe4cdc1bb060f70bd1c21812d3667f2f08f4)。本地已切到 `main`，从 T14 的 `7fa1f9a` 快进到 `ccecfe4`，与 `origin/main` 一致。[主分支 CI](https://github.com/Tao31415/tsdo/actions/runs/52695102625) 通过。

[S03、S04、S05、S35](.scratch/tailcat/issues/15-transfer.md#本次验证结果) 均已通过。A 发起并冻结增删，B 在线确认。正式交出后 A 不能自行收回管理权。B 持久保存接任记录前允许暂时无人管理，既有同步继续。离线 C 自动跟进，原签发端只在原 24 小时剩余期限内交付同一申请的结果。

</details>

## 2. 已完成改动清单

分支 `feat/t16-succession` 共涉及 33 个文件，30 个修改、3 个新增。`94e2523` 实现交接历史核验和同步限制，`eaac891` 接入本机 API、三端提示与真实回环测试，`b3acfb4` 记录文档和验收。后续提交隔离回环测试的中继地址缓存。

- 新增 `internal/group/succession.go`。missingStep 按发送成员识别有同组签名的末段。fork、conflictsWith、validSuccessionEvidence 复核两个接任者、同一交出方、基准摘要、版本与资格。resolveSuccession 核对补件。blockSuccession 持久化并取消受影响的收发。
- `internal/group/{record,group,sync}.go` 的 record、Status、Member、Network、Present、Accept 保存证据，公开状态标志，验证代转，独立复制未确认交付，采用名单前复查待补件中的分叉。`internal/group/{handoff,pause,revoke}.go` 的 CanTransfer、BeginTransfer、CanLeave、AcceptRemoval 等约束交接、数据授权和退出。
- `internal/sync/engine.go` 的 syncPeer、Status 在阻塞期间保留名单核验，自动转交可复核的冲突证据。已阻塞的设备不再显示在线。`internal/api/api.go` 的 `POST /sync/now` 区分暂停、缺件与冲突。
- `internal/apiclient/{client,devices}.go`、`internal/i18n/i18n.go`、`cmd/devices.go`、`internal/tui/devices.go`、`internal/api/web/{app.js,index.html}` 提供中英文原因、逐台标记与权限提示，Web 在冲突到来时撤销旧确认框。
- 新增 `internal/group/succession_test.go`、`internal/netx/succession_test.go`。接手时位于 `internal/group/handoff_test.go` 的 T16 用例已整理到新文件，旧文件与基线一致。修改 `cmd/handoff_test.go`、`internal/tui/handoff_test.go` 验证两个终端入口。
- `internal/testrelay/relay.go` 的 New 为每个中继的 DERP 地图生成独立 URL 路径。`internal/netx/tailcat_test.go` 的 TestPairAfterRelayMapPortReuse 固定复用地图服务地址，验证旧中继关闭后仍能首次配对。
- 更新 `README.md`、`CHANGELOG.md`、`docs/{README.zh-CN,architecture,protocol,tailcat}.md`、`.scratch/tailcat/{README,spec,acceptance,issues/16-succession}.md` 及本文件。

<details>
<summary>T15 归档清单</summary>

T15 共涉及 38 个文件，33 个修改、5 个新增。原分支 `feat/t15-transfer-administration` 的三笔提交已合并为 `ccecfe4`。其中 `6c22654` 实现交接与原结果交付，`6c70ca5` 接入本机 API 和三端操作并补齐真实回环测试，`0c9cb13` 更新文档和验收记录。原分支在本地和远端均保留。

- 新增 `internal/group/handoff.go`。AdminTransfer、succession、ChangeAdmin、receiveHandoff、succeed、adminAt、validTransfers、continues、acceptsSuccession 负责阶段、旧名单摘要、签名、授权交出与接任。validTransferState 和 setTransferSeq 按名单和对端保存请求顺序。
- `internal/group/{group,record,sync}.go` 的 Status、record、Roster、Present、Accept 保存和验证阶段，交出落盘后才发送，只向指定对端传递未完成的请求。非交接成员只接收已完成的签名历史。
- `internal/group/{invite,join,rejoin,revoke,ack,result}.go` 的 preserveIssuer、checkAttempt、registration.matches、clearJoin、checkProposal、admissions、extends、removalProof、ackHistory、deliveryRecord、CanServePairing 保持签发者、移除证据、原副本和期限。首次结果未知时明确放弃，保留经签名的公开登记标识供指定替换，丢弃本次申请密钥和回调。
- `internal/netx/{tailcat,verify}.go` 的 VerifyMember、ensureIssuer、authorize 独立核验在线对端、沿用同步身份，允许原签发端答复取回及最后一条确认。管理操作仍须核验权限。
- `internal/api/group.go` 的 changeAdmin 和 `internal/apiclient/client.go` 的 ChangeAdmin 接入本机 `POST /group/transfer`，校验组、版本、完整目标、请求号和确认。操作为 start、accept、decline、cancel。
- `cmd/devices.go`、`internal/i18n/i18n.go`、`internal/tui/{devices,nearby}.go`、`internal/api/web/{app.js,index.html}` 提供中英文操作、阶段提示与待取回短号。用法见[中文说明](docs/README.zh-CN.md#transfer-admin)。
- 新增 `cmd/handoff_test.go`、`internal/{group,netx,tui}/handoff_test.go`，共 15 个交接测试。另更新 `cmd/revoke_test.go`、`internal/netx/{nearby,tailcat}_test.go` 的本机归属、路由隔离和重开目录夹具。
- `README.md`、`CHANGELOG.md`、`docs/{README.zh-CN,architecture,protocol,tailcat}.md`、`.scratch/tailcat/{README,spec,acceptance,issues/15-transfer}.md` 及本文件同步更新。

</details>

## 3. 已运行验证与真实结果

- 本机 macOS arm64、Go 1.27.5、Tailcat v0.8.0、Node 26.15.0，使用 `GOPROXY=off GOFLAGS=-mod=readonly`。详见 [T16 验收](.scratch/tailcat/issues/16-succession.md#本次验证结果)。
- `go test -race -count=5 -timeout=240s -run 'Test(Tailcat)?Succession' ./internal/group ./internal/netx ./cmd ./internal/tui` 通过。五副本断开前任及当前管理端后，仅由普通成员提供两段历史。逐台及全局暂停保留，恢复后两条待办和两个来源向量一致。另一组真实交接产生两个签名分支。冲突取消在途同步，原名单与本地编辑保留。
- 最终工作树的 `go test -count=1 -timeout=360s ./...`、`go test -race -count=1 -timeout=480s ./...` 及两者的 `-tags lite` 版本各 13 个测试包通过。`make check`、`go mod verify`、`go mod tidy -diff`、`gofmt -l .`、`node --check internal/api/web/app.js`、`git diff --check` 通过。临时目录 `make release-local` 生成 macOS arm64、Linux amd64、Windows amd64 各 full、lite 六个产物，SHA-256 校验通过。只在 macOS 运行测试。
- 临时 Go overlay 接入真实回环副本的本机 API。Chromium 中英文、320/375/720/1200 像素下检查缺件与冲突，验证补齐后自动清除、确认框失效和同步错误翻译。另用本机编译的 `tsdo devices`、`tsdo status` 和 60×18 伪终端 TUI 连接真实回环副本。缺件、冲突中英文均通过。确认冲突时 `tsdo sync`、`tsdo devices invite` 均返回本地化错误。
- 初测 `TestSuccessionGapOnlyHoldsSender` 返回 `gap was not distinguished group_result_proof`。候选名单需独立复制 delivery，避免破坏原签发端确认。`TestSuccessionGapRevealsFork` 曾返回 `trusted B to E was not compared with B to D group_succession_pending`。现已在采用候选前复核孤立末段。两项均已修复并加入回归。
- `b3acfb4` 的分支和 PR 检查先后在四个用例的第一次配对报 `Cannot reach the issuer or relay`。固定复用端口后在本地约 11 秒重现。隔离缓存后，新增回归在 full 和 lite 下分别通过 20 轮竞态测试。见 [CI 配对复测](.scratch/tailcat/issues/16-succession.md#ci-配对复测)。

<details>
<summary>T15 已完成验证与历史 CI 记录</summary>

2026-12-30，本地环境为 macOS arm64、Go 1.27.5、Tailcat v0.8.0。隔离目录、合成身份和待办、回环 mDNS、本机 DERP/STUN，本地使用 `GOPROXY=off GOFLAGS=-mod=readonly` 运行 Go 验证。

- `make check`、`go test -count=1 -timeout=360s ./...` 及其 `-tags lite` 版本、`go test -race -count=1 -timeout=480s ./...` 及其 `-tags lite` 版本各 13 个测试包通过。另有 `go mod tidy -diff`、`go mod verify`、`gofmt -l .`、`node --check internal/api/web/app.js`、`git diff --check` 通过。Linux、Windows amd64 各自 full、lite 交叉编译通过，Windows 未运行测试。
- `go test -race -count=8 -timeout=160s -run 'TestHandoffCancelRacesConsent|TestTailcatHandoffGap' ./internal/group ./internal/netx` 通过。真实回环在准备、已交出、接任未回执三处重开目录。交出间隙三端待办与来源向量一致，B 接任后独占管理权。旧结果截止前 1 秒仍可取，满 24 小时不可取，最后一次确认丢回包可重试。
- 临时 Go overlay 启动三个真实后台。Chromium 四窗口和 60×18 伪终端均完成中英文验证。网页覆盖 320、375、720、1200 像素。另从 `7fa1f9a` 导出旧组包写入含移除、暂停和未确认回执的旧目录，full、lite 在竞态检测下通过升级、转交、重启和补确认。临时目录已回收。
- 已修复本轮发现的 `delayed presentation erased accepted transfer`、`retired offer revived` 和 `could not replace residual registration`。完整步骤见 [T15 验收](.scratch/tailcat/issues/15-transfer.md#本次验证结果)。
- [分支 CI](https://github.com/Tao31415/tsdo/actions/runs/52691406303) 通过。[PR 首轮](https://github.com/Tao31415/tsdo/actions/runs/52691667366/attempts/1) 的 `TestRecoveryCLI/en` 报 `fixture did not reach issuer commit`，`TestTailcatHandoffRecovery/ack-lost` 报 `roster exchange failed`。同一提交 [重跑通过](https://github.com/Tao31415/tsdo/actions/runs/52691667366/attempts/2)。本地 full 两个完整测试各重复 8 次、lite 对应子用例各重复 25 次均通过。首轮失败未复现，根因尚未确认。
- 合并后，GitHub Actions 在 Ubuntu 上通过格式、vet、Web 语法、full 和 lite 测试及构建。`git diff --exit-code 0c9cb13 ccecfe4` 返回 0，确认合并后的文件树与原分支一致。`git rev-list --left-right --count main...origin/main` 返回 `0 0`。

</details>

## 4. 未完成事项与下一步第一条指令

1. 执行 `git status --short --branch && git log -3 --oneline` 核对基线。可在 [PR #4](https://github.com/Tao31415/tsdo/pull/4) 查看合并提交和 CI。阅读 [T16 验收](.scratch/tailcat/issues/16-succession.md#本次验证结果) 和上列关键文件，不重复实施。
2. 若要求开始下一项，先读 [T17](.scratch/tailcat/issues/17-rebuild.md)、[ADR 0005](docs/adr/0005-transfer-or-rebuild-device-group.md) 及任务内其余设计依据。手动重建入口、确认与隔离由 T17 交付。旧组卸载删除由 [T22](.scratch/tailcat/issues/22-safe-uninstall.md) 复验。
3. T07 的 S30 真实 Wi-Fi 组播隔离仅在具备对应环境时复验。迁移窗口冻结与取消仍归 T19、T21。

## 5. 关键约束与已排雷结论

- 缺件状态归发送成员，用户暂停归副本。保持两者独立。名单核验可继续，交接凭证单独不能授予待办访问。只转发可核验的分叉证据，不能相信对端自行声称的冲突。先有孤立末段再有完整链时也须比较两份接任记录。
- 两条真实签名分支仅在合成的临时测试目录内串行产生。不要在用户目录回退组状态。不要把测试夹具的目录复制为第二个活跃副本。Windows 仅交叉编译，未运行原生测试。
- 交出凭证和接任记录分开。不得因重启、缺失回执或超时恢复管理。组锁内不做网络回调，角色切换保留原成员顺序。旧的空核验回应不能视作撤销新请求。转交前组内各端都须升级。
- 旧结果的签发权与交付权分开，取回不授予当前同步资格。待取回时先核对短号，再决定是否放弃和指定替换。旧成员签名不能计作新身份的确认。
- 不记录邀请、密钥、完整连接串或真实个人资料，不删除服务锁，不更改路由、防火墙或系统网络。不发版、不打标签、不建立外部工单。遵守用户的 78–80 轮交接规则。
