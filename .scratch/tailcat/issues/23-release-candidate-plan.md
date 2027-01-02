# T23 单版本升级与发布候选实施计划

> 设计前提已在 `HANDOFF.md` 中确认至 Q1–Q346。本计划只描述本地实现和验证，不授权提交、推送、创建草稿、打标签或发布。

**Goal**

在保留组身份、名单、逐条历史和未同步修改的前提下，完成旧 full 原地升级、旧 lite 手动重装和三平台候选验收，使 S50 及 T23 的 53 条场景有可复验结果。

**Architecture**

在现有追加式操作日志和逐字段 HLC 合并之上，增加独立的本机提交控制日志、稳定实体版本和受保护的升级状态机。业务操作仍进入现有 `Core.Mutate` 与同步协议，提交控制、重试、结束、卸载和升级状态单独持久化，重启时按版本、计划和回执重建，而不把本机控制记录发送给对端。

客户端通过同一 Local API 使用目标版本和规范化请求摘要。CLI、TUI、Web 共用服务端的清单解析、输入校验和冲突返回。更新器、安装器和卸载器在停服前完成来源、候选能力、目录归属和兼容性检查，任何无法核验的阶段保持保护。

**Tech Stack**

Go 1.27、Cobra、`net/http`、现有 JSONL 操作日志、现有 Tailcat 同步引擎、Web 原生 JavaScript、shell 安装器、Go test 和现有 GitHub Actions 配置。

**Spec**

`.scratch/tailcat/issues/23-release-candidate.md`、`HANDOFF.md` 第 2 节 Q1–Q346、`docs/tailcat.md#s50` 和 `.scratch/tailcat/acceptance.md#record-s50`。

## Global Constraints

- 每个平台只发布一个新版程序。full 原地升级，lite 使用相同状态目录手动重装，不引入 lite 别名。
- 旧程序不得读取旧登录材料，不自动加入旧设备组，不覆盖无法识别或无法完整核验的副本。
- 业务日志继续按来源节点追加，远端合并继续使用逐字段 HLC，提交控制日志、升级记录和本机提醒不得进入同步、SSE 或业务操作前缀。
- 新版业务请求的规范化业务部分不超过 1 MiB，完整本机请求不超过 2 MiB。同步推送、拉取和范围响应分别不超过 8 MiB，单批最多 500 条完整操作。
- 五分钟时钟回拨只阻止新的本机业务写入，不修改系统时钟，不伪造向量，不把单纯回拨判作历史损坏。
- 任何确认后的状态变化都要在执行前重新读取实例、目录、代次、目标、版本、计划和控制记录。无法证明结果时停止写入、同步、组变更、卸载或替换。
- 只使用隔离临时目录和合成数据进行本地验证。真机网络仅在条件改变时续验 S30 isolated 和 S39 outage。不得读取或记录真实邀请、密钥、完整连接串、真实身份或日常安装目录。
- 所有用户可见提示同时覆盖中文和英文。设计实验只能写入证据和未测范围，不能把实验结果直接标成 S50 通过。

## File Map

- `internal/model/types.go` 保存持久模型、规范化字段、实体版本和提交控制的公共 JSON 类型。
- `internal/control/types.go`、`internal/control/store.go`、`internal/control/plan.go` 保存本机提交控制、步骤计划、回执和清理状态。`journal.go` 通过 `internal/persist` 发布核验依据，业务类型取自 `model`，不进入同步协议。
- `internal/core/core.go` 负责 format 2 身份、HLC 受理门槛、业务同行控制记录、实体版本计算和重启恢复。
- `internal/opstore/log.go`、`internal/opstore/prefix.go` 负责严格解析、文件身份、连续前缀和受保护的诊断结果。
- `internal/store/store.go` 负责实体、删除状态、未归属清单和稳定快照。
- `internal/api/api.go`、`internal/apiclient/client.go` 暴露和调用本机目标版本、提交状态、清单候选、恢复和历史接口。
- `cmd/client.go`、`cmd/todo.go`、`cmd/ops.go`、`cmd/update.go` 提供 CLI 的明确目标、原文文件输入、提交续办、卸载和更新入口。
- `internal/tui/app.go`、`internal/tui/stream.go`、`internal/api/web/app.js`、`internal/api/web/index.html` 保持目标绑定、冲突输入和待核对提醒。
- `internal/clock/hlc.go`、`internal/sync/engine.go`、`internal/sync/handler.go`、`internal/sync/proto.go` 实现时钟回拨、范围核验、分来源补齐和请求字节限制。
- `internal/proc/remove.go`、`internal/update/update.go`、`install.sh`、`.github/workflows/ci.yml`、`.github/workflows/release.yml` 实现安全卸载、候选检查、安装替换和三平台产物约束。
- `cmd/*_test.go`、`internal/*/*_test.go`、`test/release_test.go` 承载定向单元、竞态、回环和候选验收。`.scratch/tailcat/acceptance.md` 和 `docs/tailcat.md` 只记录实际结果。

## Task 1 · 持久模型、格式 2 和严格历史读取

**Files**

- Create `internal/control/types.go`, `internal/control/store.go`, `internal/control/plan.go`, `internal/control/journal.go`, `internal/control/store_test.go`, `internal/persist/file.go`, `internal/core/state.go`, `internal/opstore/inspect.go`
- Modify `internal/model/types.go`, `internal/core/core.go`, `internal/opstore/log.go`, `internal/opstore/prefix.go`, `internal/store/store.go`
- Integrate `cmd/server.go`, `cmd/misc.go`, `internal/i18n/i18n.go`, `internal/proc/remove.go`, `internal/api/api.go`
- Test `internal/core/core_test.go`, `internal/opstore/prefix_test.go`, `internal/store/store_test.go`, `cmd/task1_test.go`

**Interfaces**

- `control.Open(dir string, fsync bool) (*Store, error)` opens only the existing selected directory. Empty and linked directories are rejected. Independent handles cannot both publish the same next transition.
- `control.Store.Begin(req Request) (Record, error)` creates the next decimal-string submission version and persists the complete immutable plan before any business operation.
- `control.Store.MarkMaybeSent(id string, attempt Attempt) (Record, error)` records the same-storage “possibly sent” boundary before the network call.
- `control.Store.RecordStep(id string, result StepResult) (Record, error)`, `control.Store.End(id string, end EndIntent) (Record, error)`, `control.Store.Lookup(id string) (Record, error)`, and `control.Store.Clear(id string, proof ClearProof) error` validate local transitions. Task 4 still owns the execution protocol and coordination between clients.
- `core.Open` reads `state.json` format 2 with structured `node_id.value`, preserves node ID and creation time, and refuses malformed or incompatible state without creating a replacement identity.
- `opstore.Log` reports file identity, byte length, digest, valid continuous prefix, and a protected diagnostic state. A corrupt intent is never split into guessed fields.
- `store.Store.EntityVersion(kind, id string) (string, error)` returns a stable opaque version derived from the full entity ID, field set, field HLCs and deletion state. It is independent of the submission version and stable after replay.

**Steps**

- [x] Add JSON types for `Request`, `Plan`, `PlanStep`, `Attempt`, `StepResult`, `EndIntent`, `ClearProof`, and `Record`. Encode `uint64` versions as canonical decimal strings and reject negative, empty, duplicate, or non-decimal values.
- [x] Write table-driven tests for first receipt, repeated receipt, same ID with a different digest, version increments after every accepted attempt, end-after-retry ordering, lost response, and cleanup after a trusted terminal result.
- [x] Implement the append-only control log with one fsync boundary for each durable transition. Keep business operations and control records in separate files and make replay idempotent by version.
- [x] Add format 2 parsing tests for structured node IDs, preserved creation time, malformed JSON, missing fields, duplicate fields, and old state files that must remain protected until an explicit conversion path is used.
- [x] Extend opstore diagnostics to distinguish a valid stable prefix, an in-progress write, an invalid record, an unknown suffix, and a missing file. Add tests for a missing final newline, a shortened file, identity replacement, equal duplicate append, and semantically conflicting rewrite.
- [x] Add `EntityVersion` tests proving same-value rewrites, replay order changes, unrelated entity changes, delete and restore transitions, and field-HLC changes produce the specified stable or changed version.
- [x] Run `go test ./internal/control ./internal/core ./internal/opstore ./internal/store` and `git diff --check`. Do not start API or UI work until control replay and format diagnostics pass.

**本地验证范围（2027-01-01）**

本机四包普通及竞态测试、完整 `cmd`、差异检查和四套全仓回归均已通过（默认和 lite，普通与竞态各一套，每套 542 项测试及子测试），详见 [交接记录](../../../HANDOFF.md)。控制日志只保存字段提供情况、计划条件和回执元数据。控制文件的序号独立于业务序号与单笔版本。旧身份仍可只读解析，禁止普通启动时转换。异常来源只进入本机只读诊断，不能启动可写服务。文件身份与原始前缀对照以当前已打开文件的基准为限。显式格式转换、维护恢复、业务同行回执及正式候选的 S50 仍未验收。

## Task 2 · HLC admission, business mutation guards and API request limits

**Files**

- Modify `internal/clock/hlc.go`, `internal/core/core.go`, `internal/model/types.go`, `internal/store/store.go`, `internal/api/api.go`, `internal/api/api_test.go`, `internal/apiclient/client.go`
- Create or extend `internal/api/request.go`, `internal/api/version_test.go`, `internal/core/mutation.go`, `internal/apiclient/mutation_test.go`, `cmd/task2_test.go`
- Integrate `internal/opstore/log.go`, `internal/i18n/i18n.go`, `internal/api/web/app.js`, `internal/tui/app.go`, `cmd/client.go`, `cmd/todo.go`
- Check callers in `internal/tui/app_test.go`, `cmd/nearby_test.go`, `cmd/reconnect_test.go`, `cmd/rejoin_test.go`, `cmd/tailcat_test.go`
- Test `internal/core/core_test.go`, `internal/clock/hlc_test.go`, `internal/store/store_test.go`

**Interfaces**

- `core.Core.MutateIfVersion(kind model.OpKind, target string, fields map[string]any, expected string) (model.Op, string, error)` rechecks the expected entity version under the mutation lock and returns `target_changed` without consuming a submission version when the target changed before acceptance.
- `core.Core.EntityVersion(kind, id string) (string, error)` exposes the same server-computed value used by the API.
- `api` returns `entity_version` on list and todo reads and accepts the expected version in every existing-entity write.
- `api` uses a strict decoder for UTF-8 and a 2 MiB complete local request limit. The business payload is capped at 1 MiB before submission creation.

**Steps**

- [x] Add failing API tests for a stale version on edit, complete, priority change, delete, restore, list rename, list delete, move and add-to-list. Assert HTTP 409 with `target_changed`, unchanged business log, and no control version consumption before acceptance.
- [x] Implement `EntityVersion` serialization with canonical key ordering and explicit deletion state. Keep submission status versions in a separate type and file.
- [x] Add a `readRequest` helper that rejects invalid UTF-8, oversized business payloads and oversized complete requests before list creation or todo creation. Use compact JSON with only necessary escaping for newly emitted requests.
- [x] Tighten `normalizeDue` to reject every non-zero fractional second and accept only UTC-normalizable whole-second timestamps. Add tests for zero fractions, non-zero fractions, date-only values, offsets, invalid dates and whitespace.
- [x] Make `handlePatchTodo`, `handleDeleteTodo`, `handleRestoreTodo`, `handlePatchList` and `handleDeleteList` validate the expected entity version under the same lock as the mutation. A patch with no effective field change returns the current entity without a new operation.
- [x] Add API tests for 1 MiB exactly, 1 MiB plus one byte, 2 MiB complete requests, CR, LF, CRLF, trailing newline, U+FEFF, NUL, U+2028 and invalid UTF-8. Assert rejected requests create no list, todo, control record or business operation.
- [x] Run `go test -race ./internal/api ./internal/core ./internal/store ./internal/clock` before moving to client work.

**本地验证范围（2027-01-01）**

七项已通过。既有实体传 `entity_version` 或单个匹配的 `If-Match`。新增到已有清单或移动时核验 `list_version`，移动还须提供读取时的 `assignment`。确认新建的名称用 `new_list` 与正文一起校验。缺前提返回 428，目标已变返回 409 `target_changed`，实例失配仍返回 412。普通列表不显示已删除待办。按完整 ID 和实例前缀查详情，从有效删除、原始创建及当前胜出字段核验是否能直接恢复。无效归属不自动改投。

时钟只观察连续落盘上界，预验失败不消耗计数。本机请求按原始请求体 2 MiB、规范化业务字段 1 MiB 分开校验。核验条件和自动填充字段不计入业务字段。等价日期归一到 UTC 整秒，非零小数按原始输入拒绝。受理前的冲突和无效输入不追加业务或提交记录。此处处理尚未绑定提交 ID 的本机写入，正式拒绝凭据及已受理后的未执行结果留给 Task 4。

定向竞态、默认与 lite 标签的普通和竞态全仓回归均通过，每套 15 个测试包、632 项测试及子测试。另有 35 项本机带标签竞态、真实 Chromium 中英文新增删除撤销、Linux 和 Windows amd64 交叉编译。详见 [交接记录](../../../HANDOFF.md)。调用端已适配本次必需的条件字段，尚未完成 Task 3 的输入与交互验收。S50 仍待验。

## Task 3 · Explicit targets, raw text input and three-client binding

**Files**

- Modify `cmd/client.go`, `cmd/todo.go`, `internal/apiclient/client.go`, `internal/tui/app.go`, `internal/tui/stream.go`, `internal/api/web/app.js`, `internal/api/web/index.html`, `internal/i18n/i18n.go`
- Extend `internal/apiclient/input.go` and create `cmd/input_test.go`, `internal/tui/input_test.go`, `internal/api/web/input.test.js`
- Test `cmd/tailcat_test.go`, `cmd/rejoin_test.go`, `internal/api/api_test.go`
- Integrate `cmd/input.go`, `internal/model/due.go`, `internal/model/types.go`, `internal/store/store.go`, `internal/core/mutation.go`, `internal/api/api.go`, `internal/api/request.go`, `internal/api/undo.go`, `internal/api/input_test.go`, `internal/tui/selection.go`, `internal/tui/input.go`, `internal/tui/app_test.go`, `internal/api/web/input.js` and `Makefile`

**Interfaces**

- `findListByRef` returns a unique explicit ID match or a candidate set requiring confirmation. It never silently picks the first case-insensitive name match.
- `resolveTodo` returns the exact full ID and the `entity_version` shown to the user. A short ID is accepted only when it maps to one entity.
- `apiclient.ReadUTF8File(path string) (string, error)` uses strict UTF-8 decoding with BOM preservation and never stores the path or file contents in control logs.
- Each client keeps an in-memory `BoundTarget` containing list ID, todo ID, displayed entity version and input fields. Refreshing or reordering data cannot change the bound target.

**Steps**

- [x] Add CLI tests for exact list IDs, unique names, multiple same-name lists, case-only matches, multiple Inbox lists, missing targets and explicit creation after a confirmed non-existence result.
- [x] Add `--title-file`, `--notes-file` and `--list-file` options using `ReadUTF8File`. Preserve all line endings, trailing newline and U+FEFF in memory, show invisible characters in the confirmation preview and reject a digest mismatch before submission.
- [x] Refactor CLI edit, done, remove and restore to send the displayed `entity_version` and to stop with the original input when the server returns `target_changed`. A second request must use a new submission ID bound to the newly displayed version.
- [x] Update TUI input state so list selection is assigned when editing begins. Refreshes preserve text and the original target. Target loss stops submission and shows candidates without writing a hidden fallback.
- [x] Update Web edit, delete undo and create forms with the same bound target structure. Undo stores the delete submission ID, operation ID, deleted entity version, original state directory and service instance. Restore after an intervening change requires a fresh confirmation.
- [x] Add an unassigned-list view. List deletion retains `list_id` in todo history and does not cascade, migrate or recreate the list.
- [x] Run CLI tests, the TUI package tests, `node --check internal/api/web/app.js` and the focused Web input test. Confirm both locales use the same error category and target details.

**本地验证范围（2027-01-01）**

七项按客户端交互范围完成。`GET /snapshot` 同时返回清单、待办、归属与版本。显式选中 ID 后出现同名清单不会改投，默认 Inbox 候选变化则须重选。CLI 文件输入支持确认预览、`--preview` 和 `--expect-digest`。TUI 和 Web 保留内存草稿和原引用，未归属不生成清单。Web 在独立编辑窗口显式保存，按删除操作管理撤销。

每次新写请求生成 128 位随机提交 ID。Web 的撤销绑定本次打开的副本、实例、删除请求 ID、操作、待办版本和清单版本。副本目录使用仅本次打开有效的不透明引用，网页看不到文件路径。客户端预览摘要和实例内撤销校验均不能代替持久回执。跨端补输入、重试、结束、提醒、正式拒绝及失效清单的多步恢复由 Task 4 衔接。无需重新实现本节的文件预览。

本机四套全仓各 15 个测试包、645 项测试及子测试通过。Node 6 项通过。中英文伪终端及 Chromium 已用隔离副本实测，Linux 和 Windows amd64 只交叉编译。见[交接记录](../../../HANDOFF.md)。S50 仍待验。

## Task 4 · Submission control API, retry, end and history views

**Files**

- Modify `internal/api/api.go`, `internal/apiclient/client.go`, `cmd/ops.go`, `internal/tui/app.go`, `internal/tui/stream.go`, `internal/api/web/app.js`, `internal/api/web/index.html`, `internal/i18n/i18n.go`
- Create `internal/api/submission.go`, `internal/api/submission_test.go`, `cmd/submission_test.go`, `internal/tui/submission_test.go`
- Test `internal/core/core_test.go`, `internal/netx/*_test.go` as applicable

**Interfaces**

- `POST /submissions` accepts one normalized request and immutable target binding, persists the original plan with the first decision and executes in that same request (Q301). There is no server pre-registration. The typed mutation routes use the same executor.
- `GET /submissions/{id}` returns the latest trusted state, plan version, step results, end intent and active-executor status. Client actions stay in the user store or same-origin IndexedDB. It never treats a stale response as the current result.
- `POST /submissions/{id}/retry` and `POST /submissions/{id}/end` perform authorization, target and version checks inside the control-store transaction. An end request covers all remaining steps of the original submission.
- `GET /submissions/history` paginates 20 records with a cursor bound to instance, query, position and display version. Ordering uses the trusted result version and its original record time, then generation and full ID, with unknown time in a separate section.

**Steps**

- [x] Add failing tests for two windows sharing one storage, lost response, retry followed by end, end followed by retry, a later explicit-not-executed result, an old-generation response and a duplicate ID with a different digest.
- [x] Implement the one-active-executor rule and durable `prepared → maybe_sent → accepted/unknown/ended` transitions. A process exit removes execution ownership without changing durable progress. Client disconnect does not cancel a live eligible executor.
- [x] Preserve an unverified end intent even when another window confirms retry. Block new retry or continuation until the end is queried or explicitly requested again. Only trusted success, terminal end or permanent refusal clears the reminder.
- [x] Add the pre-send transaction boundary. The sender marks “possibly sent” before network I/O. Cleanup rechecks that marker and requires a new confirmation when cleanup could race with delivery. Interrupted send or cleanup only triggers query, never automatic resend.
- [x] Keep the original plan in the first pending record and carry it into the first accepted business or control result. Missing plans, missing prior steps, conflicting receipts and old-generation records remain protected.
- [x] Add CLI, TUI and Web history tests for stable sorting, cursor invalidation after member or display changes, unknown times and English/Chinese pending-loss prompts.
- [x] Run focused API, core, CLI, TUI and Web tests with `-race`. Record any external service limitation as an unverified S50 branch rather than weakening the state machine.

**本地验证范围（2027-01-01）**

正式提交、业务同行回执、独立日志核对、拒绝与时钟结果、重试、结束、三端查证与原文补输入已接通。双窗口与跨端、日志缺件、失效清单多步恢复、分页失效和无身份写入已有定向回归。四套全仓各 676 项通过。Web 的真实 Chromium 联测使用隔离副本和页面内确认代答。详见 [本轮交接](../../../HANDOFF.md)。

第六项本机回归已补齐。API 固定结果时间、未知时间、版本、进度和执行者独立变化均有检查，CLI 用实际后台翻页，TUI 用回环接口和 60×18 模型，Web 用 Node 加载正式界面处理器，验证中英文、旧页失效、刷新、静音和损失确认。联合定向竞态 60 项和 Node 13 项通过。控制日志首次追加另存 `submissions.first`，无业务行的拒绝也能识别日志与核验头同时丢失。旧日志在下一次实际追加时绑定。所有独立材料同时丢失或回退、旧代次换代链、维护恢复及 S50 仍未验收。

## Task 5 · Clock rollback, per-source sync progress and bounded transport batches

**Files**

- Modify `internal/clock/hlc.go`, `internal/core/core.go`, `internal/sync/engine.go`, `internal/sync/handler.go`, `internal/sync/proto.go`, `internal/opstore/prefix.go`, `internal/opstore/log.go`
- Create `internal/sync/batch.go`, `internal/sync/progress.go`, `internal/sync/progress_test.go`, `internal/core/clock_guard.go`, `internal/core/clock_guard_test.go`, `internal/model/sync.go`, `internal/netx/progress_test.go`, `internal/apiclient/progress_test.go`
- Test `internal/netx/reconnect_test.go`, `internal/netx/offline_member_test.go`, `internal/netx/tailcat_test.go`

**Interfaces**

- `clock.Clock.BusinessReady(now time.Time) (bool, time.Duration)` reports whether a new local business HLC is allowed under the five-minute rollback rule without changing the system clock.
- `core.Core` keeps bounded per-source blocked evidence containing only the first blocked position and normalized digest. It never advances that source vector until the missing prefix is accepted.
- `sync.Engine` may issue a verified range request for another source while one source is blocked, using the actual vector and prefix from a normal pull. A range response alone cannot prove prefix equality.
- `sync.Handler` enforces both the 500-operation cap and the 8 MiB complete JSON body cap for push, pull and range responses, without truncating an operation or claiming progress.

**Steps**

- [x] Add virtual-clock tests for exactly five minutes, five minutes plus one millisecond, counter exhaustion, observation-only clock raises and a rejected local write that leaves history and control records intact.
- [x] Add delayed-prefix tests for a sequence arriving 300,000 milliseconds ahead, a sequence arriving 300,001 milliseconds ahead, a gap that closes at the boundary, and a late conflicting copy. The valid prefix remains applied and the blocked suffix remains pending.
- [x] Implement bounded skipped evidence with an explicit memory limit. Same position and same digest is reconsidered after time recovery. A changed digest is rejected as a conflict. Evicted or post-restart evidence is not claimed to be recoverable.
- [x] Refactor `cycle`, `syncPeer` and `syncPeerAddr` to schedule safe sources independently while preserving existing per-member concurrency and retry limits. Permission changes, unverifiable prefixes and conflicts stop the local source.
- [x] Add JSON-size tests for 500 operations, 501 operations, exactly 8 MiB, 8 MiB plus one byte, one oversized operation and an 8-plus-1 split. Verify both push and pull use complete-message limits.
- [x] Keep reverse push independent when a normal pull is blocked, but require direct peer, source, contiguous range, comparable prefix and current authorization checks before sending.
- [x] Run `go test -race ./internal/clock ./internal/core ./internal/sync ./internal/opstore ./internal/netx` and then the existing full and lite focused sync tests.

**本地验证范围（2027-01-01）**

七项本地验证通过。缺口排空受同一写入保护，先比较合法来源同位置冲突再判断时间。跳过证据由 Core 共用，覆盖推送、普通拉取、范围与缺口缓存，最多 256 个来源。引擎在既有每成员一个在途任务和全局四个名额内轮转来源，读取总数含范围读取和常规前缀复核，反向仅使用对端实报向量。每个对端显示最多 16 个当前未补齐范围。时钟提示可解除，未收到远端确认时只报告未补齐。

验证覆盖 499、500、501 条超前操作，完整 JSON 恰好 8 MiB 和多一字节、单条超限、元数据超限、8 加 1 分批、合成旧对端大响应、错误对端及范围、授权取消和 45 个其他来源轮转。真实 Tailcat 回环测试检查一个来源受阻、其他来源和反向写入成功。全仓四套各通过 734 项。命令和限制见[交接记录](../../../HANDOFF.md)。不覆盖真实旧程序升级、外平台运行或真机断网，S50 仍待验。

## Task 6 · Safe uninstall, managed installation and candidate release

**Files**

- Modify `internal/proc/remove.go`, `internal/proc/replica.go`, `internal/update/update.go`, `cmd/ops.go`, `cmd/update.go`, `install.sh`, `internal/buildinfo/buildinfo.go`, `.github/workflows/ci.yml`, `.github/workflows/release.yml`
- Create `internal/proc/remove_scope_test.go`, `internal/update/manifest_test.go`, `test/release_candidate_test.go`
- Test `cmd/uninstall_test.go`, `internal/netx/uninstall_test.go`, `internal/update/update_test.go`

**Interfaces**

- `proc.PrepareUninstall` and `Uninstall.Run` identify the selected real directory, aliases, service, sibling replicas, installation coordination files and pending control storage before confirmation and again after the stop lock.
- `update.Run` supports check-only metadata inspection without download, lock creation or record mutation. Installation rechecks the release, unique three-platform manifest entries, current platform bytes, checksum and offline capability before stopping the service.
- `update.Options` resolves a recorded repository before an environment or built-in default. A repository change is a separate confirmation and cannot mix old and new materials.
- `release` manifest validation binds the candidate to the full source commit, tag, build parameters, script and four artifacts with lengths and SHA-256 digests.

**Steps**

- [x] Add uninstall tests for nested replicas, programs, coordination files, pending control records, symlinks, aliases, unknown ownership and parallel directories. Refuse recursive deletion when scope cannot be proven. Never follow a link outside the selected directory or read old login material.
- [x] Add loss-confirmation tests for in-progress, partial, unknown, local-only, muted and old-generation records. A trusted terminal record with no new action does not ask again. `--yes` cannot answer the separate loss confirmation.
- [x] Add update check tests proving no download, lock or state mutation. Validate release tag, draft and prerelease flags, unique assets and version direction before reporting availability.
- [x] Implement repository precedence and explicit source-change confirmation. Persist the chosen source and make interruption distinguish old and new source state. Conversion resume remains bound to the original source and candidate digest.
- [x] Add capability-floor tests for automatic replacement when other replicas cannot be checked. If the new program cannot preserve current identity, control, history and unfinished conversion capabilities, reject in-place replacement and allow only a separately verified installation path.
- [x] Update `install.sh` and release workflow to emit one full artifact for Linux x86_64, macOS arm64 and Windows x86_64, one checksum file and a reproducible candidate record. Reject duplicate platform entries, extra program aliases and changed bytes after acceptance.
- [x] Run shell syntax checks, update package tests, release manifest tests and a local `make release-local` into an isolated DIST directory. Do not contact or publish a real release source.

**本地验证范围（2027-01-01）**

七项按本轮本地范围完成。卸载增加 `internal/proc/remove_scope.go`、`remove_loss.go` 和 `internal/reminder/store.go` 的只读事务。候选解析在 `internal/candidate/`，安装记录和离线续办在 `internal/update/installation.go`，受管理程序从 `cmd/server.go` 取得启动和运行保护。构建与离线复核由 `internal/releasecmd/main.go` 统一执行。测试另见 `cmd/update_test.go`、`internal/update/installation_test.go` 和 `internal/candidate/candidate_test.go`。

四套全仓各 851 项通过。带候选目录单独执行 13 项，含模拟下载与 macOS arm64 真实安装。两次独立构建的程序清单和外置记录一致。额外别名、改动字节、清单或证据变化及缺验收记录时均拒绝。构建明确记录未提交工作树，不视为正式验收。仅用当前实现可识别的新版程序测试接管和续办，尚未实测旧 full、旧 lite、Windows 文件替换、真实断电或真实来源。详见[交接](../../../HANDOFF.md)。

**Task 6 完成时的范围与后续复验**

维护、旧数据离网只读、首次授权转换、接纳追加及可信意图恢复已有本机回归。参见[本轮交接](../../../HANDOFF.md)。已补明确换代链、旧代次查证、损失确认、运行期断网、恢复前一稳定头及启动时程序身份复核。本机回归不能证明所有外部替换与进程中断均可检测。Task 7 已补[安装中断与原来源重取冲突](23-release-candidate-evidence.md#s50-managed)。仍缺真实断电、跨平台锁与权限实测、正式受验材料及独立复核。旧程序不能由新版自动约束。禁止用手工改写 state.json 或跳过受保护记录替代正式路径。

## Task 7 · T23 scenario matrix, documentation and final gates

[53 条复验矩阵](23-scenario-matrix.md#scenario-tests)逐项链接本批通过的测试和既有验收记录，另列 Q1–346 的复验入口。原 53 条状态不变。以下各批结果只对应各自程序、命令和环境，最终受验提交仍须重跑门禁。

**受管理安装与逐场景核对（2027-01-02）**

[本批文件、命令及 Q341–344](23-release-candidate-evidence.md#s50-managed)对应 `test/s50_update_darwin_test.go`。两组安装测试覆盖中英文、独立换源确认、程序共用时的停服与替换、专用副本缺失和损坏、同字节异文件拒绝、按原来源和原标签重取。已完成安装后若只剩清理标记，续办不重装。实际两个版本能力相同，缩减拒绝由合成夹具验证。

[通过清单](../../../HANDOFF.md#t23-passed-tests)按包和顶层名称比对。四套全仓各通过 376 项，唯一跳过的 `TestReleaseCandidate` 已指定 rc.1 另跑。扩展两套各 15 项，受控切换单独 1 项。上述全仓和扩展组早于新增的 `s50` 断言。补核后安装定向 12 项含子测试，两套 S50 脚本均通过。此前的 `make check` 和交叉编译结果见[交接第 3 节](../../../HANDOFF.md#t23-previous-gates)，不计入本次运行。尚缺原始发布程序、真实发布源、干净提交与受验四附件、完整访问审计、真实断电、跨平台实机、完整三端双语逐项验证和独立审阅。S30 与 S39 真机条件未变。

**文件绑定复核（2027-01-02）**　未跟踪文件检查发现 `internal/api/web/submission.js` 末尾空行。去掉一个 LF 后重新构建两版程序，[单列修正后文件与实际通过的定向用例](23-release-candidate-evidence.md#s50-managed-recheck)。原全仓和完整脚本记录不转计到新文件。两组扩展 `go vet` 已通过，53 条编号、标题、状态与实际测试入口逐一核对一致。

**本机升级演练（2027-01-01）**

[本机证据](23-release-candidate-evidence.md#s50-local)记录了旧标签程序、旧更新器本地响应、两端重新配对和重启，以及独立的伪终端与浏览器演练。测试入口为 `test/testdata/s50.sh`、`test/testdata/s50legacy/main.go` 和 `test/s50_darwin_test.go`。本地沙箱禁止读取合成登录材料，不证明程序从未尝试访问。第 3 项仍待独立发布原件及实际旧网络隔离证据。现场结果不写入审批文件。

**三端交错和中断复验（2027-01-01）**

已增加 [Q295–302、Q311–316、Q329–335 分项记录](23-scenario-matrix.md#三端交错补验)和[三端联测命令及本轮证据](23-release-candidate-evidence.md#s50-clients)。可用本地候选复验 CLI 与 TUI 的共享存储、Chromium 同源及独立配置、换端口、未决结束、丢回复、原文续办、分页、卸载和两处日志追加故障。受验原件、断电及其他平台的现场验证仍缺。

**同步、终局记录与启动复验（2027-01-01）**

[Q336–340 及相关中断记录](23-release-candidate-evidence.md#s50-wire)补充旧 full 和 lite 处理器的实际大响应、转换后候选双向补齐、拒绝和结束记录的两处中断、启动等待期间替换和合成目录访问检查。真实发布原件、断电、完整访问审计和外平台执行仍缺。当时的候选停服异常在 12 轮中复现 3 次。

**本机停服与共用程序复验（2027-01-02）**

[本轮记录](23-release-candidate-evidence.md#s50-shutdown)列出原停服超时、连接状态及修复后文件绑定。仅在停止本机 HTTP 服务时清理仍在等首个请求头的连接，保留活跃响应与原时限。TestS50LegacySync 连续 24 轮通过。另有中英文共用受管理程序实测，核对错端口、显示提示后确认前重启、原实例持续写入和程序独占锁。未实测跨系统替换。

**首次转换中断与原任务续办（2027-01-02）**

[本轮记录](23-release-candidate-evidence.md#s50-conversion)列出候选进程被终止和创建、替换文件受阻时的落点。TestS50LegacyConversion 系列以旧 Core 生成的原目录验证全部 16 种阶段、身份与完成记录组合，另测准备期间三次明确接纳、封存后历史变化、九类原件异常及复位。另用同源码不同内嵌版本的本地夹具验证原任务续办。修复离线 doctor 和 info 的冲突提示。两套本机脚本和四套全仓通过，未进行真实断电或外平台实机复验，保留正式验收门禁。

**发送与容量边界复验（2027-01-01）**

[本轮证据](23-release-candidate-evidence.md#s50-boundaries)补充 Q330 的两进程交错，Q333 的终端原文和四条整包边界，分页进度变化、离线页面、控制行已写而核验头替换受阻、14 页历史换代。仅发送暂停点使用单独编译的测试程序。任务清单的最终门禁仍要在正式受验提交上执行。

**Files**

- Modify `.scratch/tailcat/acceptance.md`, `.scratch/tailcat/issues/23-release-candidate.md`, `docs/tailcat.md`, `docs/protocol.md`, `docs/architecture.md`, `README.md`, `docs/README.zh-CN.md`, `CHANGELOG.md`
- Modify `test/release_test.go`, `cmd/s15_test.go`, `cmd/s30_test.go`, `cmd/s39_test.go` only where the accepted S50 steps require a new local harness
- Create `.scratch/tailcat/issues/23-release-candidate-evidence.md` and `.scratch/tailcat/issues/23-scenario-matrix.md`
- Verify `test/s50_update_darwin_test.go` via `test/testdata/s50.sh` and check both locales against the documented recovery paths.

**Interfaces**

- The evidence document records candidate version, source commit, build parameters, four artifact lengths and digests, exact command, environment class, result and unmeasured branch for every S50 step.
- The acceptance table keeps `待验`, `受阻`, `未通过`, `部分通过` and `通过` distinct. A design decision never changes a product result by itself.
- `test/release_test.go` runs local candidate checks without tagging, pushing or publishing.

**Steps**

- [x] Build the scenario matrix from Q329–Q346 and the earlier Q1–Q328 rows. Include shared and independent storage, send and cleanup races, raw text and byte limits, nested uninstall scope, rollback and bounded cache, per-source progress, source changes, capability loss, offline continuation and candidate binding.
- [ ] Add local tests for the 53 scenarios that can run with synthetic replicas. Each test names the exact positive and negative branch, records both locales where user interaction is involved and leaves external-network branches explicitly unverified.
- [ ] Add the S50 harness for old full in-place upgrade and old lite manual reinstall. Check node ID, creation time, op sequence, old account and addresses, lists, todos, deletion history and unsynced edits before and after. Verify no old login material is read and no old group is contacted automatically.
- [x] Add the three-platform artifact check. Run `make release-local DIST=<isolated-dir>`, check the checksum file, inspect the four files, and record only local results. Do not create a tag, release or draft.
- [ ] Update docs with the final behavior, the protected failure states, CLI/TUI/Web bilingual interaction and the limits of local versus real-network evidence. Remove obsolete T23 login and lite instructions while retaining historical verification scope.
- [x] Run the final serial gates with `GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local`.

```bash
make check
go test -count=1 -timeout=480s ./...
go test -tags lite -count=1 -timeout=480s ./...
go test -race -count=1 -timeout=600s ./...
go test -race -tags lite -count=1 -timeout=600s ./...
go vet ./...
go vet -tags 's50 s15 s30 s39 s49 s39switch' ./...
go vet -tags 'lite s50 s15 s30 s39 s49 s39switch' ./...
go mod verify
go mod tidy -diff
gofmt -l .
node --check internal/api/web/app.js
sh -n install.sh
git diff --check
```

- [ ] Re-run only the affected S30 isolated and S39 outage real-device branches if their network conditions change. Do not mark an item through because a loopback or synthetic relay test passed.
- [ ] Write the final evidence and update S50 only from actual candidate results. Leave the plan and `HANDOFF.md` with an explicit list of remaining blocked or unmeasured branches.

**rc.1 合并后门禁（2027-01-02）**　[本轮记录](23-release-candidate-evidence.md#s50-native-batch)绑定 `5361f5f` 和同批 rc.1。四套各通过 377 项顶层，无跳过。先前的 404 已解除。[公开预发布实测](23-release-candidate-evidence.md#s50-public-rc1)在 Mac 完成旧 full 原地升级和 lite 缺件后另装。[锁与替换验收包](23-release-candidate-evidence.md#s50-native-kits)已在 Mac 复验。[Windows 11 和 Ubuntu 24.04](23-release-candidate-evidence.md#s50-native-results)分别用留存包通过 `TestS50Native`，复核七项输入、进程和目录清理。[Windows 和 Ubuntu 的公开源双路径](23-release-candidate-evidence.md#s50-public-native)均已完成，rc.1 仍有 Windows 首次离线诊断误报、Ubuntu 重启后立即停服超时两项反例。[开发版回归](23-release-candidate-evidence.md#s50-development)与 rc.3 的实跑结果分开记录。仍缺完整三端双语正反例、访问审计、真实断电和独立审阅。上方历史缺口按各批次理解。S50 仍待验。

**rc.3 正式升级复验（2027-01-02）**　[旧 full 公开下载和 lite 独立安装](23-release-candidate-evidence.md#s50-rc3)按 Windows 11、Ubuntu 24.04 的顺序完成。[验收包与命令](23-release-candidate-evidence.md#s50-rc3-replay)固定到 `70212b2`。`TestS50PublicRC3` 在两台分别运行，首次诊断 8/8、快速停服 24/24。两份 QA 包独立重建一致，安装和候选检查 13 项、定向竞态 24 项均通过。没有重建发布程序或重复发布。

第 3 项的两条程序升级路径已完成本批实测。合成登录标记检查无法证明没有任何读取尝试或旧网连接，因此该项和最终验收仍保留未勾选。Mac 上的公开源升级仍是 rc.1 的结果。两台分别在各自回环上同步，未验证跨系统直连、S30 接入点隔离或 S39 双端断网重启。

## Commit and execution boundaries

This plan does not authorize a commit, push, PR, tag, release, or merge. Each task must first pass its focused tests and a `git diff --check`. Once the user authorizes implementation, execute tasks in order with a reviewable commit boundary after Tasks 1–2, 3–4, 5, 6 and 7. Keep the branch local until the user separately authorizes external actions.

## Self-review

- Spec coverage is mapped from Q1–Q346 into persistence, mutation guards, client binding, submission control, sync, uninstall/update and S50 evidence tasks.
- No task assumes that a lost response proves non-execution. Unknown outcomes stay protected and queryable.
- No plan step changes the sync protocol to carry local control records or uses a timestamp, vector or logical prefix as sole migration evidence.
- The plan does not claim that current code, existing tests or design experiments already satisfy S50.
