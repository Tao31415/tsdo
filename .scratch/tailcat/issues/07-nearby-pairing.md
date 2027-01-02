# T07 · 通过附近设备和两屏核对码配对

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　开发已完成，2026-12-30 完成 [Mac 与 WSL 双机复验](#s30-双机复验)。S31 通过，S30 仍部分通过。同名、进程级隔离和 [Fedora 异网回退](#fedora-异网回退)通过，Wi-Fi 接入点隔离待验。该真机补证不阻止进入后续开发任务。

**直接前置**　[T05 让两个已配对副本通过独立入口同步](05-authorized-sync.md)

**设计依据**　[ADR 0002](../../../docs/adr/0002-separate-device-discovery-from-pairing.md)、[ADR 0006](../../../docs/adr/0006-isolate-roster-verification-from-sync.md)

## 要交付的行为

用户主动打开限时局域网窗口，在加入端选择附近设备，核对两屏后由管理设备批准。组播受限时可以独立改用远程邀请。

## 验收条件

- [x] 仅在管理设备主动开窗时用 mDNS 和 DNS-SD 公布临时标识、协议版本和配对入口。浏览不会建组或签发邀请。已入组设备重连无需广播。
- [x] 两台同名设备同时开窗，选择其中一台，核对码只对应本次申请。展示双方历史及机器信息的合并范围。码一致仍须管理设备明确批准，批准前没有待办或授权。
- [x] 分别验证核对码不符、用户取消和默认 5 分钟超时。关闭后停止广播，不再接受申请。成功立即关窗，第二台不能沿用。局域网窗口和远程邀请互不连带开启或取消。
- [x] 两台设备实际同步。仅隔离验收进程的组播时，允许改用私密邀请。发现列表为空或发现成功均不代表隧道或成员资格状态。
- [ ] Wi-Fi 接入点隔离组播时，使用正常套接字设置复验空列表、私密邀请和双向同步。

## 验证方式

回环验证批准前后、并发申请和到期。另在真机上查验同名目标、广播字段、关窗和隔离组播回退，不把邀请、组内入口或机器信息保存在验收材料中。

## 场景与用户故事

- [S30 两台机器名相同的设备同时开放局域网窗口，或 Wi-Fi 隔离组播](../../../docs/tailcat.md#s30) · [用户故事 30](../spec.md#story-s30) · [验收记录](../acceptance.md#record-s30)
- [S31 仅打开局域网窗口，核对码不一致、取消或默认 5 分钟到期](../../../docs/tailcat.md#s31) · [用户故事 31](../spec.md#story-s31) · [验收记录](../acceptance.md#record-s31)

## 本次验证结果

2026-12-29，macOS arm64，Go 1.27.5，Tailcat v0.8.0，tailscale.com v1.106.4。在 `b27610b` 后的 T03–T06 工作树接续。独立临时目录、合成待办、同名设备和不同本机端口。通过本机 API 驱动后台。使用回环网卡上的真实 IPv4 mDNS、DNS-SD、[本机 DERP/STUN](../../../internal/testrelay/relay.go) 和真实 Tailcat 隧道。没有向物理局域网发布测试窗口。

### 复现命令

```sh
export GOPROXY=off GOFLAGS=-mod=readonly
make check
go test -tags lite -count=1 -timeout=180s ./...
go test -race -count=1 -timeout=180s ./...
go test -race -count=3 -timeout=270s \
  -run 'TestTailcatNearby|TestTailcatEntranceIsolation|TestNearby|TestDiscovery' \
  ./cmd ./internal/netx ./internal/group ./internal/discovery ./internal/tui
go mod tidy -diff
go mod verify
git diff --check
```

以上检查均通过，包括 5 个重点包的 3 轮竞态回归。关闭 CGO，分别设置 `GOOS`、`GOARCH`，对 darwin/arm64、linux/amd64、windows/amd64 的默认及 lite 标签执行 `go build`，并用 `go test -c` 编译 cmd、netx、discovery、group、tui 的测试。6 种组合均成功，仅在 macOS 运行。

单独停止其他演练后从另一独立副本扫描，空闲、仅签发普通邀请、开窗、取消、用原邀请入组这五个时点的窗口数依次为 0、0、1、0、0。两种语言的 CLI 按当次扫描选中目标后复测通过。临时后台和回环中继均已关闭。

### 权限、广播和失败分支

| 场景 | 操作与观察 |
| --- | --- |
| S01、S32 | [四后台测试](../../../cmd/nearby_test.go)先在独立目录浏览，未创建组记录、证明目录或隧道身份。只签发普通邀请没有开窗。取消普通邀请后原窗口仍能申请，关闭窗口后先前签发的有效邀请仍可兑换。T03 的并发兑换、重启作废和禁止参数导入回归通过。 |
| S30 同名目标 | 两个同名管理设备开窗，按临时编号选中 A。只有 A 与申请方出现相同的八位码。另一个管理端不能批准这个请求。另一台申请设备无法挤走当前申请。成功后只剩未使用的窗口。两端各自重启再编辑可自动同步，无需广播。 |
| S30 发现受限 | [拒绝与回退测试](../../../cmd/nearby_test.go)仅给加入端指定不存在的组播接口，浏览失败，使用已签发的普通邀请仍能入组并取得待办。覆盖发现不可用时的独立路径。实际 Wi-Fi 丢弃组播的情况仍须双机复验。 |
| S31 比对与取消 | [申请状态测试](../../../internal/group/nearby_test.go)逐项核对实际连接身份、摘要和随机申请号。码相同但未批准时不能兑换，码不符、未明确确认、两端分别取消和管理端重启均不增员。两边名单、操作向量、待办不发生禁止的变化。旧页面和旧申请不能批准或关闭新窗口。 |
| S31 过期与并发 | 可控时钟下截止前 1 纳秒可批准，恰好 5 分钟不能批准或兑换。替换已批准的成员身份被拒。8 路同时兑换同一申请只成功一次。另以临时 Go 测试覆盖层实等 301.17 秒，截止前 4 秒双方仍显示待批，到期后批准返回错误，双方关窗、名单和历史不变，再浏览找不到原窗口。 |
| S37、S38 | [报文测试](../../../internal/discovery/mdns_test.go)解包检查 PTR、SRV、TXT 及零 TTL 撤回。无机器信息、完整地址或私密邀请。[真实入口测试](../../../internal/netx/nearby_test.go)比对已配对组的常驻身份，广播不复用其节点或发现公钥。临时窗口拒绝 Web、本机接口、审批、名单、同步、兑换和取回。原有三个入口也拒绝非本用途的路由。 |
| T04、T06 交叉检查 | 丢弃私有兑换首次回包后，申请方仍独立。重启两端，用原证明取回第 3 版名单，确认后同步，管理设备没有再次增员。普通成员无法开窗或审批。合成相同来源号时，批准后仍拒绝登记，申请方显示保留目录提示，原历史不变。 |

### 三端与环境

- 按[中文说明](../../../docs/README.zh-CN.md#nearby-pairing)和[英文说明](../../../README.md#nearby-pairing)演练两个实际进程。CLI 检查选择、取消、批准、成员限制以及诊断和日志不含核对码。真实 60×18 伪终端完成选择、核对和批准。另有[双语面板回归](../../../internal/tui/nearby_test.go)检查合并提示、滚动选择、确认期间通知和取消。
- Chromium 两种语言、两个管理窗口和一个申请窗口，检查未勾选不能批准，另一窗口取消后清除原确认，重新选择、批准、显示成员及同步。320、375、720、1200 像素下对话框无横向溢出。两边独立创建的 Inbox 有不同列表 ID，分别打开两个列表后双方均看到两条合成待办。
- 初次丢回包测试重开管理端后没有启动同步引擎，取回报 `Cannot reach the issuer or relay`。按正式后台顺序启动引擎并等候组服务就绪后，单独在竞态检测下连续 4 轮通过。初次 CLI 并行演练使用上一次扫描的序号，其他测试窗口开关可能改变下一次排序。复测按当次屏幕上的临时编号选择。
- 2026-12-29 当次只实测本机回环。为了继续验收 S30，在两台同名真机上同时开窗，用另一个独立副本先后选中两者，核对只有目标显示相同的码，抓取并脱敏检查字段及撤回。再用允许两端访问 DERP、隔离组播的 Wi-Fi，复验列表为空、私密邀请入组及双向同步。只记录匿名设备和结论，不保存原始广播、邀请、私有地址或真实主机信息。

## S30 双机复验

2026-12-30，基线 `61d5f71` 加 T14 工作区和本次修正。A 在 macOS arm64 的 Wi-Fi 网卡上运行。B、C 在同一子网另一台电脑的 Ubuntu 24.04 WSL 2 镜像网卡上运行。两种测试程序均由 Go 1.27.5 以 `CGO_ENABLED=0` 构建，Tailcat v0.8.0 使用默认 DERP 目录。Linux 端实际执行了验收程序。这里只记录端到端结果，没有判定最终数据走直连或中继。

[双机程序](../../../cmd/s30_test.go)在三个临时目录启动正式后台，用绑定到各自目录的本机 API 操作。所有副本使用同一合成机器名，各自在监听启动前创建一条合成待办。SSH 只承载测试协调和私密邀请，不转发本机 API、发现报文或同步服务。程序在内存比对核对码、申请号、名单、向量、清单和待办，不打印这些值。两屏核对采用两端本机 API 返回值自动比对。三端人工交互的覆盖范围见上次回环记录。

| 分支 | 实测结果 |
| --- | --- |
| 双机同名 `shared` | A 和 C 同时开窗，双方都能看到两个窗口。B 先选 C，只有 B 和 C 显示同一组八位码，A 没有申请。取消后历史不变，B 仍独立。再次浏览只剩 A，B 选择 A，新申请与上次不同。两端核对一致且批准前没有合并。A 批准后 B 入组，C 保持一人和自己的待办。 |
| DNS-SD 实包 | [只读观察器](../../../internal/discovery/s30.go)逐个窗口在两端检查真实组播。解码后逐字节核对 PTR、SRV、TXT 及 TTL 15 的公告和 TTL 0 的撤回。关窗后重新浏览，不再收到该窗口的有效答复。未保存原始报文。 |
| 双机进程隔离 `host-only` | 仅两个测试进程将 mDNS 套接字的 IPv4 组播 TTL 设为 0，保留本机回送。双方能看到本机窗口，观察不到另一台的公告或撤回。B 选择本机 C 并取消，此时 A 仍在广播。B 连续两次浏览成功且列表为空，直接申请未发现的 A 被拒绝。A 私下签发普通邀请、关窗，B 经标准输入取得邀请后加入。未调整系统防火墙、路由或接入点。 |
| 两条成功路径 | A、B 都采用同一组第 2 版两人名单，确认已完成。双方各自拥有 A、B 两条待办，两个来源的向量和内容相同。C 的历史未混入，名单未变。 |
| 仍待实测 `isolated` | 当前 Wi-Fi 允许跨机组播。需在接入点确实隔离组播、双方仍能访问 DERP 且有独立 SSH 控制通道时，按下方命令使用正常组播 TTL 重跑。环境条件和实测结果缺一不可。S30 保持部分通过。 |

### 双机复现

无真机条件时只运行下列回环命令。它使用两个进程、测试 DERP/STUN 和独立组播端口模拟隔离，不会连接 SSH。

```sh
export GOPROXY=off GOFLAGS=-mod=readonly
go test -tags s30 -count=1 -timeout=180s -run '^TestS30(WorkerLifecycle)?$' ./cmd
```

仅在两台可信设备、允许发布测试窗口的网络中执行下面的双机命令。关闭其他测试窗口。对端须为 Linux amd64，提供 `sh`、`mktemp`、`head` 和 `sha256sum`。准备已核验主机身份、可非交互登录的 SSH 别名 `TSDO_S30_SSH`，以及同网段的本机 Wi-Fi 网卡 `TSDO_MDNS_INTERFACE` 和对端活动网卡 `TSDO_S30_PEER_INTERFACE`。不要将真实参数写入文件。

在当前终端指定一次 `TSDO_S30_MODE`。同一网络用 `shared`，仅限制测试进程用 `host-only`。另在已获准的两个不同网段上验证发现受限时用 `separate`，无需同网段。两端都须关闭 `TS_DEBUG_ALWAYS_USE_DERP` 和 `TS_DEBUG_NEVER_DIRECT_UDP`。验收未完成的分支时，先独立确认接入点确实隔离跨机组播、两端仍能访问 DERP 且控制通道独立，再选 `isolated`。该模式保留 UDP 5353 和 IPv4 组播 TTL 255。命令本身不改系统或接入点设置。

```sh
(
  set -eu
  umask 077
  export GOPROXY=off GOFLAGS=-mod=readonly
  : "${TSDO_S30_SSH:?}" "${TSDO_MDNS_INTERFACE:?}" "${TSDO_S30_PEER_INTERFACE:?}"
  case "${TSDO_S30_MODE:?}" in shared|host-only|separate|isolated) ;; *) exit 2 ;; esac
  export TSDO_S30_SSH TSDO_MDNS_INTERFACE TSDO_S30_PEER_INTERFACE
  unset TSDO_S30_BIN
  work=$(mktemp -d)
  cleanup() {
    for file in "$work/local.test" "$work/linux.test"; do
      if [ -f "$file" ]; then unlink "$file"; fi
    done
    rmdir "$work"
  }
  trap cleanup EXIT
  CGO_ENABLED=0 go test -trimpath -tags s30 -c -o "$work/local.test" ./cmd
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go test -trimpath -ldflags='-s -w' -tags s30 -c -o "$work/linux.test" ./cmd
  export TSDO_S30_WORKER="$work/linux.test"
  "$work/local.test" -test.run '^TestS30$' -test.v -test.timeout=300s -s30-mode "$TSDO_S30_MODE"
)
```

[单连接准备与清理](../../../cmd/test_peer_remote_test.go)在发出测试程序前检查包、场景标签和平台。上传、SHA-256 校验、运行和清理共用一条禁止转发的 SSH 连接。中断时只核对本次私有目录，禁止按前缀批量清理。旧预部署方式仍可单独设置 `TSDO_S30_BIN`，不与 `TSDO_S30_WORKER` 同用。[2026-12-31 本机复验](10-reconnect.md#2026-12-31-本轮复验结果)覆盖 S30 回环、临时程序校验与退出清理，未用新程序重新部署。

`isolated` 必须同时观察到本机窗口正常可见、对方公告和撤回均不可见、关闭本机窗口后两次成功空扫描、未发现的申请被拒、私密邀请加入后名单及双向内容一致。缺少独立接入点证据时，即使这些步骤通过也保留部分通过。

### Fedora 异网回退

2026-12-31，基线 `f1159d9` 加当前工作树。macOS arm64 的 Wi-Fi 与 Fedora 44 WSL amd64 的活动组播网卡处于不重叠的 IPv4 网段。经用户指定的 fish 入口核对对端，使用其 SSH 目标和独立控制通道。两端使用 Go 1.27.5、Tailcat v0.8.0、默认 DERP 目录和合成历史。按[双机复现](#双机复现)设置 `TSDO_S30_MODE=separate`。这次不覆盖组播端口或 TTL，不调整系统网络。

- 单连接传输校验通过。`TestS30` 用时 23.79 秒。双方都能发现本机窗口，观察期间没有收到另一端窗口的公告或撤回。B 选中本机 C 后取消，A 的窗口仍开放。B 连续两次成功扫描均为空，申请未发现的窗口得到 HTTP 409 和 `nearby_closed`，身份和历史未变化。
- 通过私密邀请加入后，A、B 名单均为第 2 版两名成员。两份清单、两条待办、两个来源各两条操作逐一核对一致。C 的单人组和历史不变。没有保留原始报文、控制消息或真实地址。
- 旧断言只检查申请是否报错。临时 Go overlay 将未发现目标的拒绝改成服务不可用，原用例仍通过。现在 [s30RejectedUnseen](../../../cmd/s30_test.go) 同时检查 HTTP 状态和原因，反例失败。主进程只报告固定的预期原因。`TestS30UnseenRefusal` 覆盖五种响应组合。
- 两个网段之间没有发现窗口，不能推断某个 Wi-Fi 接入点正在隔离组播。S30 仍为部分通过。后续只需在满足接入点条件时执行 `isolated`。

### 逐条历史复验

2026-12-31，在 `f1159d9` 的本地改动上执行。macOS arm64，Go 1.27.5。除比较两端结果外，[TestS30](../../../cmd/s30_test.go) 在开窗前保存每台副本自己的 Inbox、待办及两条操作来源。取消或拒绝后重新读取历史并比对。入组后各自核对原始实体和操作仍然一致，两名成员的向量均为 2，交叉核对两份清单、两条待办和四条连续操作。未选中的管理设备 C 保持原样。

`go test -race -tags s30 -count=1 -timeout=240s -run '^TestS30' ./cmd` 的共享与隔离回环、临时程序生命周期共 8 项测试及子测试通过。未在物理网卡上发布窗口，未复验 Wi-Fi 接入点隔离。

### 回环扫描串扰

联合 full 竞态与其他组播测试同时执行时，`TestS30/isolated` 在取消后由 A 重新扫描的 `s30_test.go:199` 失败。首轮只保留了行号。在另一轮复现 `browse failed=false, expected 1 test windows, got 2`。同时运行两份隔离回环，两个进程都预期只有一个窗口，实测分别收到三个和两个。原本只有隔离演练的子进程使用独立端口，各自的管理端都在 UDP 5353 上扫描。

[回环端口选择](../../../internal/discovery/s30.go)现在让每次演练的管理端先选临时端口。共享模式的两个进程共用该端口，隔离模式的子进程另选不同端口。只在套接字启动前选择，待所有副本和观察器关闭后恢复。仍严格比对完整列表。真机模式拒绝覆盖端口，继续使用 UDP 5353。

以下命令同时运行两份隔离回环。修正后两份均通过。用临时 Go overlay 单独改动 A 在比较时所持的原始来源，得到预期拒绝 `original operation history changed`，未改真实数据。后续联合回归见 [T10](10-reconnect.md#2026-12-31-指定路径与切换复验)。

```sh
(
  set -eu
  export GOPROXY=off GOFLAGS=-mod=readonly
  for n in 1 2; do
    go test -race -tags s30 -count=1 -timeout=180s -run '^TestS30$/^isolated$' ./cmd &
    if [ "$n" = 1 ]; then first=$!; else second=$!; fi
  done
  rc=0
  wait "$first" || rc=1
  wait "$second" || rc=1
  exit "$rc"
)
```

### 开窗取消与冷启动

- 首次联测两次在对端开窗阶段报 `S30 peer did not complete opening the other administrator`。仅凭该信息不能断定具体原因。另做 WSL 冷启动计时，三次成功开窗用时 7.39–8.43 秒，其中等待常驻服务初始化约 5.30–6.38 秒。验收程序现等待常驻同步与核验地址出现，最长 30 秒，随后只发一次开窗请求。服务的超时和窗口期限未延长。
- 在回环单独复现一个取消问题。`go test -count=3 -run '^TestTailcatNearbyCanceledOpen$' ./internal/netx` 修复前三次均报 `canceled opening left a live nearby window`。两轮独立扫描均能在取消后看到该窗口。[OpenNearby](../../../internal/netx/nearby.go) 现在在启动和发布过程中检查请求是否已经结束，回收本次临时服务和窗口。[回归](../../../internal/netx/nearby_test.go)验证立即重新开窗、成功返回后结束 HTTP 请求仍可被发现，最后手动关窗。`go test -race -count=5 -run '^TestTailcatNearbyCanceledOpen$' ./internal/netx` 通过。

### 复测汇总

- 最终双机运行 `shared` 41.65 秒，`host-only` 38.72 秒，两轮均通过。上传的 Linux 测试程序通过 SHA-256 比对。调试测试入口时远端 shell 一度把测试名正则解释成命令语法，出现 `S30 control channel closed`，给固定正则加引号后两轮复测通过。已移除两台机器上的临时程序和诊断覆盖层。
- `make check`、`go mod tidy -diff`、`go mod verify`、`git diff --check` 通过。`go test -count=1 -timeout=300s` 分别配合 `-tags lite`、`-race` 和 `-race -tags lite` 运行 `./...`，与默认测试一样，每轮均通过 13 个有测试的包。
- `go test -race -tags s30 -count=1 -timeout=200s -run '^TestS30$' ./cmd` 及 `go test -tags 'lite s30' -count=1 -timeout=200s -run '^TestS30$' ./cmd` 均通过。另以 `s30` 和 `lite s30` 两组标签对 `./cmd ./internal/discovery ./internal/netx` 运行 `go vet`，均通过。
