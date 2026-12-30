# tsdo 免登录同步交接 · T15 管理权转交

## 1. 当前总目标与验收标准

T14 已经由 [PR #2](https://github.com/Tao31415/tsdo/pull/2) squash 合并至 `7fa1f9a`，本地 main 已更新。T15 在 `feat/t15-transfer-administration` 实现并通过 [S03、S04、S05、S35](.scratch/tailcat/issues/15-transfer.md#本次验证结果)。A 发起并冻结增删，B 在线确认，正式交出后 A 不能恢复管理。B 持久接任前允许无人管理，既有同步继续。离线 C 自动跟进，原签发端只在原 24 小时剩余期限内交付同一申请的结果。

## 2. 已完成改动清单

T15 共涉及 38 个文件，33 个已跟踪、5 个新增。分支上 `6c22654` 实现可续办的交接与原结果交付，`6c70ca5` 接入本机 API 和三端操作并补齐真实回环测试。文档和验收记录单独提交。用户已授权提交、推送并创建指向 `main` 的草稿 PR，未授权转为就绪或合并。

- 新增 `internal/group/handoff.go`。AdminTransfer、succession、ChangeAdmin、receiveHandoff、succeed、adminAt、validTransfers、continues、acceptsSuccession 负责阶段、旧名单摘要、签名、授权交出与接任。validTransferState 和 setTransferSeq 按名单和对端保存请求顺序。
- `internal/group/{group,record,sync}.go` 的 Status、record、Roster、Present、Accept 保存和验证阶段，交出落盘后才发送，只向指定对端传递未完成的请求。非交接成员只接收已完成的签名历史。
- `internal/group/{invite,join,rejoin,revoke,ack,result}.go` 的 preserveIssuer、checkAttempt、registration.matches、clearJoin、checkProposal、admissions、extends、removalProof、ackHistory、deliveryRecord、CanServePairing 保持签发者、移除证据、原副本和期限。首次结果未知时明确放弃，保留经签名的公开登记标识供指定替换，丢弃本次申请密钥和回调。
- `internal/netx/{tailcat,verify}.go` 的 VerifyMember、ensureIssuer、authorize 独立核验在线对端、沿用同步身份，允许原签发端答复取回及最后一条确认。管理操作仍须核验权限。
- `internal/api/group.go` 的 changeAdmin 和 `internal/apiclient/client.go` 的 ChangeAdmin 接入本机 `POST /group/transfer`，校验组、版本、完整目标、请求号和确认。操作为 start、accept、decline、cancel。
- `cmd/devices.go`、`internal/i18n/i18n.go`、`internal/tui/{devices,nearby}.go`、`internal/api/web/{app.js,index.html}` 提供中英文操作、阶段提示与待取回短号。用法见[中文说明](docs/README.zh-CN.md#transfer-admin)。
- 新增 `cmd/handoff_test.go`、`internal/{group,netx,tui}/handoff_test.go`，共 15 个交接测试。另更新 `cmd/revoke_test.go`、`internal/netx/{nearby,tailcat}_test.go` 的本机归属、路由隔离和重开目录夹具。
- `README.md`、`CHANGELOG.md`、`docs/{README.zh-CN,architecture,protocol,tailcat}.md`、`.scratch/tailcat/{README,spec,acceptance,issues/15-transfer}.md` 及本文件同步更新。

## 3. 已运行验证与真实结果

2026-12-30，macOS arm64、Go 1.27.5、Tailcat v0.8.0。隔离目录、合成身份和待办、回环 mDNS、本机 DERP/STUN，全程使用 `GOPROXY=off GOFLAGS=-mod=readonly` 运行 Go 验证。

- `make check`、`go test -count=1 -timeout=360s ./...` 及其 `-tags lite` 版本、`go test -race -count=1 -timeout=480s ./...` 及其 `-tags lite` 版本各 13 个测试包通过。另有 `go mod tidy -diff`、`go mod verify`、`gofmt -l .`、`node --check internal/api/web/app.js`、`git diff --check` 通过。Linux、Windows amd64 各自 full、lite 交叉编译通过，未在这些平台运行。
- `go test -race -count=8 -timeout=160s -run 'TestHandoffCancelRacesConsent|TestTailcatHandoffGap' ./internal/group ./internal/netx` 通过。真实回环在准备、已交出、接任未回执三处重开目录。交出间隙三端待办与来源向量一致，B 接任后独占管理权。旧结果截止前 1 秒仍可取，满 24 小时不可取，最后一次确认丢回包可重试。
- 临时 Go overlay 启动三个真实后台。Chromium 四窗口和 60×18 伪终端均完成中英文验证。网页覆盖 320、375、720、1200 像素。另从 `7fa1f9a` 导出旧组包写入含移除、暂停和未确认回执的旧目录，full、lite 在竞态检测下通过升级、转交、重启和补确认。临时目录已回收。
- 已修复本轮发现的 `delayed presentation erased accepted transfer`、`retired offer revived` 和 `could not replace residual registration`。完整步骤见 [T15 验收](.scratch/tailcat/issues/15-transfer.md#本次验证结果)。本轮 T15 没有未解决的失败。

## 4. 未完成事项与下一步第一条指令

1. 首先执行 `git status --short --branch && git log -3 --oneline`，再用 `gh pr view feat/t15-transfer-administration --json url,state,isDraft,baseRefName,headRefOid,statusCheckRollup` 核对 T15 的远端状态。保留草稿，等待用户明确授权后再转为就绪或合并。不要重复提交或创建 PR。
2. 若单独要求继续 T16，先读 [T16](.scratch/tailcat/issues/16-succession.md) 和 [ADR 0005](docs/adr/0005-transfer-or-rebuild-device-group.md)，按 S06、S08–S10 独立验收代转、连续交接、缺件与可信冲突。
3. T07 的 [S30](.scratch/tailcat/issues/07-nearby-pairing.md#s30-双机复验) 已通过双机同名与进程隔离。仅在具备真实 Wi-Fi 接入点组播隔离环境时补验。迁移入口接入后的冻结与取消留给 T19、T21。

## 5. 关键约束与已排雷结论

- 交出凭证和接任记录分开。不得因重启、缺失回执或超时恢复管理。组锁内不做网络回调，角色切换保留原成员顺序。旧的空核验回应不能视作撤销新请求。转交前组内各端都须升级。
- 旧结果的签发权与交付权分开，取回不授予当前同步资格。待取回时先核对短号，再决定是否放弃和指定替换。旧成员签名不能计作新身份的确认。
- 不记录邀请、密钥、完整连接串或真实个人资料，不删除服务锁，不更改路由、防火墙或系统网络。不发版、不打标签、不建立外部工单。遵守用户的 78–80 轮交接规则。
