# T19 · 异地核验并签发指定副本的迁移邀请

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　已通过。S15 已通过本机双进程和三轮异网双机[复验](#异网复验通过)。S16、S20 通过。

**直接前置**　[T18 核验直接前一组并迁入离线历史](18-previous-group.md)

**设计依据**　[ADR 0002](../../../docs/adr/0002-separate-device-discovery-from-pairing.md)、[ADR 0005](../../../docs/adr/0005-transfer-or-rebuild-device-group.md)

## 要交付的行为

B 和 C 异地时，用户只需私下传递一次迁移核验窗口的临时连接信息。双方经该通道核验证明，B 确认后仅向 C 签发邀请，C 最终确认并兑换。

## 验收条件

- [x] 入口只供在线核验，不能直接兑换、入组或同步。只支持专用粘贴或标准输入，不自动写剪贴板，不经命令行参数、公开广播或日志传递。旧证明和邀请在原通道传送，无需导出文件。
- [x] 核验窗口默认 5 分钟。签发前超时、取消、服务重启或开始交接均须重新核验。B 核验并确认后签发只绑定 C 的迁移邀请，立即停止接收新申请。普通和替换邀请均不能代用。
- [x] C 核对目标和合并范围后先断旧组。签发后、兑换前分别让 B 或 C 得知旧身份已被移除、证明冲突或目标变化。六种组合都须终止，不增员、不传历史。已断旧组的副本保持独立。
- [x] 核验无误时 C 直接兑换，B 无需再次审批。第 0 分钟开窗、第 4 分钟签发、第 8 分钟兑换应成功。首次兑换须在第 9 分钟到期前，成功结果从第 8 分钟另计 24 小时或收到确认即清理。
- [x] 在不同网络上完成一次双机演示，核对两端实际登记和双向合并。

## 验证方式

用可控时间覆盖窗口到期、邀请到期及结果清理三组边界。从两端的申请状态和实际读写核验，另在不同网络上演示一段私密入口完成整个流程。

## 场景与用户故事

- [S15 B 与 C 异地，B 重建后开启迁移核验窗口（Q50、Q55）](../../../docs/tailcat.md#s15) · [用户故事 15](../spec.md#story-s15) · [验收记录](../acceptance.md#record-s15)
- [S16 已签发迁移邀请，兑换前获知旧身份被移除、证明冲突或目标改变（Q56）](../../../docs/tailcat.md#s16) · [用户故事 16](../spec.md#story-s16) · [验收记录](../acceptance.md#record-s16)
- [S20 开窗第 4 分钟签发，第 8 分钟兑换（Q61）](../../../docs/tailcat.md#s20) · [用户故事 20](../spec.md#story-s20) · [验收记录](../acceptance.md#record-s20)

## 本次验证结果

2026-12-30，`885fe41` 加本地 T17、T18、T19 工作树。macOS arm64、Go 1.27.5、Tailcat v0.8.0、Node 26.15.0。本机测试采用独立临时目录、合成身份和待办、真实同步引擎及测试 DERP/STUN。跨网结果单列。未修改系统网络或旧目录。

### S15 私密通道和指定副本

- [TestS15](../../../cmd/s15_test.go) 在两个进程启动三个正式后台。先暂停旧管理设备 A 的待办同步。B 持有旧组第 2 版，重建为新组第 1 版。C 加入旧组第 3 版，随后停止 A。B、C 各有一条独立待办。
- 准备旧组后只传递一次迁移入口。两端比较申请、目标、成员和窗口期限，批准后再次比对签发期限。C 未确认时旧身份不变，B 仍为单成员，两端向量未改变。C 确认后直接登记，B 无需再次批准。新组第 2 版、两个成员，两条待办、两个来源，名单、向量、清单和待办逐项一致。该测试在本机回环通过。
- [TestTailcatMigrationHistory 和 TestTailcatMigrationEvidence](../../../internal/netx/migration_test.go) 验证专用入口无待办读写、成员核验、同步、普通兑换、迁移兑换、审批、取回结果及关停权限。只持有名单无法取得申请资格。TestTailcatEntranceIsolation 从其他远端入口逐条拒绝迁移管理操作。
- [TestTailcatMigrationReviewEnds](../../../internal/netx/remote_migration_test.go) 另验普通、指定替换邀请不能用作迁移入口或带原目录跨组。TestTailcatMigrationDeadlines 在签发后用同组 D 的有效申请复试，D 不取得申请，原批准、期限和目标不变。TestMigrationExpires 验证错误的申请、成员、地址、副本签名及邀请均不能登记，六路同时兑换仅一次成功。

### S16 兑换前复查

[TestTailcatMigrationRecheck](../../../internal/netx/remote_migration_test.go) 使用真实核验与配对端点。下表六格均通过。各案检查 B 的名单版本和成员逐项不变，B、C 各自待办和向量不变。

| 首先获知变化的一方 | 原身份移除 | 证明冲突 | 目标变化 |
| --- | --- | --- | --- |
| B | D 带来旧管理端签发的后续名单，证明 C 已被移除。拒绝 D 的新申请并保存移除依据。 | D 带来同一旧管理端签署的同版不同名单。撤销当前批准，未改批 D。 | B 启动交接并在交出前取消。同版名单下，原邀请仍失效。 |
| C | C 经旧组核验收到自己的移除证明。 | 旧组核验收到同版、签名有效但地址承诺不同的名单。 | 同一新管理端为原申请签署了不同的兑换地址，C 与首次收到的邀请比对后拒绝。 |

B 先获知的三案均在正式配对处理器登记前暂停。此时 C 已处于独立状态，旧对端为零。B 拒绝后 C 保持已退组，未自动重连。C 先获知的三案均未发送正式兑换请求。冲突和改址由测试副本重签，签名本身有效。另以 [TestMigrationLateProofDuringDrain](../../../internal/group/remote_migration_test.go) 在 C 已持久断开、尚未绑定新地址时送达迟到移除、副本冲突和签名名单冲突。无效移除不影响流程，真实冲突阻止签出申请，重启后仍独立。

### S20 三个独立时限

[TestTailcatMigrationDeadlines](../../../internal/netx/remote_migration_test.go) 只推进组时钟，HTTP、隧道、登记和回执均走实际实现。

| 时点 | 实测 |
| --- | --- |
| 0 分钟开启，5 分钟整仍未批准 | 两端窗口过期。不能批准、发起新申请或断开旧组。 |
| 4 分钟批准 | 双方显示第 9 分钟到期。第 8 分钟可首次兑换，第 9 分钟整拒绝。[组测试](../../../internal/group/remote_migration_test.go) 另验到期前一纳秒可登记，到期瞬间即使已取得签名申请也不能登记。 |
| 8 分钟成功 | 正常回执后立即无法再取。另两案丢弃响应，重启两端。第 8 分钟加 24 小时前一纳秒仍可取回，取回后未重复登记。满 24 小时未回执则不可再取，名单仍在，未取得结果的 C 未获同步权限。 |

TestTailcatMigrationReviewEnds 分别在签发前取消、重启签发服务、开始并取消管理权交接。旧确认均失效。新窗口及申请标识全部更换，再次批准不会使旧确认有效。交接开始时普通邀请与替换邀请也失效。

### 三端交互

- [CLI](../../../cmd/migration_test.go) 与 [TUI](../../../internal/tui/migration_test.go) 检查中英文提示、准确的本机时限和原申请确认。入口仅通过专用输入和标准输入传递，未新增剪贴板或广播操作。申请及查询不回显入口。
- 临时 Go overlay 启动真实后台。60×18 伪终端在两种语言下粘贴、核对、取消确认、重新批准、接收签发期限并确认迁移。初次中文驱动在退出时等待过久，改进驱动回收后两种语言均通过。
- Chromium 双页面在 320、375、720、1200 像素检查两端选择、期限、私密输入清空、Escape、撤销、重开及最终迁移。初测连续取消到 720 像素时，Escape 关闭整个设备面板，下一次核对按钮超时。现在先由内层确认处理 Escape，中英文各四种宽度均通过。临时交互驱动未进入产品。

### 可复现验证

在仓库根目录运行。默认使用本机回环，S15、S30 的双机模式必须显式选择。

```sh
export GOPROXY=off GOFLAGS=-mod=readonly
cases='^Test(Migration|TailcatMigration|TailcatEntranceIsolation)'
go test -race -count=3 -timeout=480s -run "$cases" ./internal/group ./internal/netx ./internal/tui ./cmd
go test -race -tags 's15 s30' -count=1 -timeout=300s -run '^Test(S15(WorkerLifecycle)?|S30)$' ./cmd
go test -tags 'lite s15 s30' -count=1 -timeout=300s -run '^Test(S15(WorkerLifecycle)?|S30)$' ./cmd
go test -count=1 -timeout=480s ./...
go test -tags lite -count=1 -timeout=480s ./...
go test -race -count=1 -timeout=600s ./...
go test -race -tags lite -count=1 -timeout=600s ./...
make check
go vet -tags 's15 s30' ./cmd ./internal/netx ./internal/discovery
go vet -tags 'lite s15 s30' ./cmd ./internal/netx ./internal/discovery
go mod verify
go mod tidy -diff
gofmt -l .
node --check internal/api/web/app.js
git diff --check
```

### 验证汇总

- 定向竞态 3 轮，4 包通过。S15 与 S30 两种标签组合均在本机双进程通过。S30 共用的控制管道、摘要和监听准备移至 [test_peer_test.go](../../../cmd/test_peer_test.go)。未把本机 S30 计作接入点隔离实测。
- 全仓 full、lite 的普通和竞态测试各 13 包通过。`make check`、两套额外标签的 vet、模块、格式、网页语法和差异检查均通过。以临时 `DIST` 运行 `make release-local`，macOS arm64、Linux amd64、Windows amd64 两种构建的 6 个产物均通过 SHA-256 校验。只在 macOS 执行本轮产品测试。
- 启动交互检查时曾出现 `package crypto/internal/fips140cache is not in std` 和 Go 缓存文件缺失。核对标准库目录存在后，重建临时测试程序通过。Playwright 包装器一度报 `ENOTCACHED`，改用已有的本地 CLI 0.1.27。未更改依赖或删除全局缓存。
- **首次双机受阻（2026-12-30，已于次日完成复核及旧文件清理）。** Mac 与 Linux x86-64 测试机的活动 IPv4 网段无重叠。远端临时程序上传后，校验连接提示 `Tailscale SSH requires an additional check.`。未取得远端摘要，未运行双机测试。清理连接也未完成，已停止两次挂起的本地 SSH 客户端。须先由设备所有者完成身份复核，按交接记录核对并清理临时文件，再从当前工作树重新编译复测。没有保存核验链接。

### 双机准备与退出清理

2026-12-30 续验。通过原测试机的既有 SSH 连接方式检查上次上传的路径，仍提示 `Tailscale SSH requires an additional check.`。本次在 19 秒后退出，未得到远端文件状态，未上传新文件。当日尚未完成复核和旧文件清理。后续见[异网双机实测](#异网双机实测)。

- [单连接测试程序](../../../cmd/test_peer_remote_test.go) 在传输前检查本机文件的 Go 包、构建标签和目标平台。远端准备等待上限 25 秒。原先的分次登录可能在传输成功后卡在身份复核。现在同一个远端 shell 创建私有目录、校验 SHA-256、执行测试并在退出时删除指定文件和空目录。校验不一致时不启动对端。退出码异常时仍须核对清理结果。
- `TestS15WorkerLifecycle` 在本机验证正常结束、进程失败、摘要不符及上传不全四条路径。各自核对临时目录已消失。初测将程序与后续控制消息一次性写入，限长读取可能预读后续内容，导致 `wrong worker exit status`。改为与双机流程一样，收到相同摘要后才发送控制消息。两套标签的定向测试和 vet 均通过。
- 从当前工作树构建 macOS arm64 和 Linux amd64 程序，本机分别核对摘要。临时 Go overlay 验证仅接受 Linux 测试程序，拒绝 macOS 程序和文本。另用本机 shell、原生测试程序和测试中继演练传输、校验、单次迁移、名单与双来源历史收敛，核对临时目录已移除。未通过 SSH 执行 Linux 程序，未取得远端摘要。

### 异网双机实测

2026-12-31，`885fe41` 加 T17–T19 工作树。macOS arm64 与 Linux x86-64 的活动非隧道 IPv4 网段无重叠。本人复核后通过原 SSH 连接核实旧目录、文件属主和类型、程序标识，清理旧程序及空目录并确认路径不存在。未调整网络、系统时间、服务锁或 SSH 配置。

- 重新构建两个测试程序，本机 `TestS15` 和四项 `TestS15WorkerLifecycle` 通过。首先出现 `test peer did not complete trusted SSH login and worker preparation`。复用本人核验过的 SSH 连接后，25,821,344 字节的未压缩程序传输超过 180 秒，报 `worker upload failed`。确认截断程序及其目录已清理。
- 使用预部署模式，经同一连接向唯一的私有临时目录传输 xz 压缩的 7,534,508 字节，耗时 114.13 秒。远端解压后与本机 Linux 程序 SHA-256 一致。测试仅通过 SSH 协调，不转发服务端口。三次独立运行分别于 19.83、18.65、16.62 秒报告 `test peer did not complete private verification`。C 已成功加入旧组，A 已停止，B 已开窗并发送一次入口。未取得双方核验结果，未签发、兑换或验证双向历史合并。
- 临时 Go overlay 仅记录申请失败的阶段和固定错误类别，以及管理端窗口和申请是否存在。重新构建、传输并核对摘要后再测，17.13 秒观察到 `worker diag-apply-group_invitation_offline, host window=true claimed=false`。C 已解析入口并生成申请，[申请回调](../../../internal/api/migration.go)在拨号阶段失败，[错误映射](../../../internal/api/delivery.go)把 dial 错误映射为 `ErrInviteOffline`。B 仍有窗口，尚未收到申请。三次只读采样显示对端时钟领先约 10 秒，未改动时钟。尚无证据说明具体拨号失败的原因。
- 预部署的两个程序均在测试退出后逐一删除并确认空目录消失。已关闭本次 SSH 连接，清理本机测试程序和诊断覆盖层。S15 保持部分通过。下次单独检查 [临时监听](../../../internal/netx/migration.go) 与 [Tailcat 拨号](../../../internal/netx/tailcat.go) 的就绪时间、上下文与断连，禁止记录连接地址、入口或未经筛选的网络错误。

### 异网复验通过

2026-12-31，`885fe41` 加本地 T17–T19 工作树。沿用原可信的 macOS arm64 与 Linux amd64 测试设备，活动非隧道 IPv4 网段无重叠。只用临时目录、合成副本和测试待办。未更改网络、系统时间或 SSH 配置。

1. 临时覆盖层只区分超时、取消和其他拨号错误，并检查开窗上下文、监听生命周期、Tailcat 握手和 HTTP 申请是否到达。默认配置两轮分别在 17.44、16.97 秒失败。两次均为拨号超时。开窗请求已经结束，监听仍存活，B 收到 Tailcat 握手，但没有收到申请。仅把入口发送延后 7 秒，32.75 秒通过。恢复立即发送，延长首次核验连接的等待后，两次分别在 31.48、29.76 秒通过。这些是诊断对照，不计入正式验收。
2. [TestTailcatMigrationSlowRelay](../../../internal/netx/remote_migration_test.go) 在开窗返回后将新 DERP 连接延后 5.5 秒，保留已建立的连接。原配置在 5.73 秒报告 `verification did not bind the same selection`，窗口仍在且无申请。修复后测试通过，两端核对同一个未批准申请，截止不变，B 仍是唯一成员。测试命令为 `go test -count=1 -timeout=40s -run '^TestTailcatMigrationSlowRelay$' ./internal/netx`。
3. [迁移核验客户端](../../../internal/netx/migration.go) 允许新隧道拨号最多 9 秒，单次 HTTP 请求最多 9.5 秒，仍受本机客户端 10 秒限制。仅[首次申请与原通道查询](../../../internal/api/migration.go)使用该客户端。没有固定等待、重复提交或放宽任何签发、兑换、取回期限。普通配对、最终确认、兑换和日常同步沿用原设置。实测证明原来的 5 秒拨号上限会截断建连，未单独确定公网中继或传输路径中哪一段出现延迟。
4. 从同一工作树重新编译两个平台的程序，去掉所有诊断覆盖层。原生 `TestS15` 和四项 `TestS15WorkerLifecycle` 通过。Linux 程序按下方慢速链路步骤部署，校验 SHA-256 后，执行三次 `./local.test -test.run '^TestS15$' -test.v -test.timeout=300s -s15-remote`。分别用时 **29.79、30.58、27.33 秒，全部通过**。每轮在旧组准备完毕后立即私传一次迁移入口。双方申请、签发期限一致，C 确认前仍在旧组，B 未增员，向量和待办不变。确认后新组第 2 版、两名成员、两个来源，名单、操作向量、清单和两条待办全部一致，无未完成的登记或回执。
5. 诊断程序首次传输中断，只在核对远端已传前缀的字节数和 SHA-256 与本机一致后续传。诊断、正式程序分别在各自的私有目录中执行，退出后核对文件和空目录均已删除。已关闭控制连接并清理本机程序和覆盖层。先前的失败见[异网双机实测](#异网双机实测)。

T21 加入后在最终工作树再次执行上方全套本机复现命令。三轮定向竞态、S15/S30 两套标签、full 与 lite 的普通和竞态测试、静态检查及六个临时构建产物的校验均通过。上述三轮异网双机记录来自 T19 修复后的工作树，未包含后续 T21 改动。

### 双机复现

在两个可信且可联网的测试环境执行。准备已核验主机身份、允许非交互连接的 SSH 别名，设为 `TSDO_S15_SSH`。对端为 Linux amd64，须能直接访问 Tailcat 的中继服务，并提供 `sh`、`mktemp`、`head` 和 `sha256sum`。程序只在临时目录运行。SSH 不转发本机 API、核验、配对或同步端口。仅为搭建旧组传递一次普通邀请，随后只私传一次迁移入口。签发、兑换和同步都走 Tailcat。两端不打印私密内容。

```sh
(
  set -eu
  umask 077
  export GOPROXY=off GOFLAGS=-mod=readonly
  : "${TSDO_S15_SSH:?}"
  export TSDO_S15_SSH
  unset TSDO_S15_BIN
  work=$(mktemp -d)
  cleanup() {
    rm -f "$work/local.test" "$work/linux.test"
    rmdir "$work"
  }
  trap cleanup EXIT
  CGO_ENABLED=0 go test -trimpath -tags s15 -c -o "$work/local.test" ./cmd
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go test -trimpath -ldflags='-s -w' -tags s15 -c -o "$work/linux.test" ./cmd
  export TSDO_S15_WORKER="$work/linux.test"
  "$work/local.test" -test.run '^TestS15$' -test.v -test.timeout=300s -s15-remote
)
```

观察校验成功、单次登记、两条来源历史完全一致和测试最终通过。连接异常中止时，仅核对本次输出的临时目录及其中的 `s15.test`，不得批量删除。旧的预部署模式仍可单独使用 `TSDO_S15_BIN` 指向远端已有测试程序，该模式由部署者清理。两个变量不能同时设置。


慢速链路可在本机将 Linux 测试程序压缩为 xz 流，通过已经核验的 SSH 连接送到 Linux 的 `xz -dc`。使用 `umask 077` 和 `mktemp -d /tmp/tsdo-s15.XXXXXXXX` 建立专用目录，只向其中的 `s15.test` 写入。核对解压文件和本机原程序的 SHA-256 一致后设置权限 700。上方脚本改为取消 `TSDO_S15_WORKER`，将 `TSDO_S15_BIN` 设为该远端文件路径。运行同一条测试命令，无论结果如何，核对路径后仅删除本次文件，用 `rmdir` 移除空目录并确认不存在。传输不稳定时可将原始程序按 2 MiB 切片，逐片独立压缩、远端解压追加。每次续传前须确认路径、属主、文件类型、已收长度及对应前缀的 SHA-256，一旦不符立即停止。最终仍须校验完整文件再赋予执行权限。
