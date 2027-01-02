# T10 · 断网后自动重连并在十台设备间收敛

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　开发已完成，受控断网与十副本分批恢复通过。S39 仍部分通过，S49 通过。[Mac 与 Fedora 跨网直连、仅中继及切换](#fedora-跨网切换)通过。双端重启时 DERP 不可用、仍可跨机发现再恢复的真机证据待验。该真机补证不阻止进入后续开发任务。

**直接前置**　[T07 通过附近设备和两屏核对码配对](07-nearby-pairing.md)、[T09 分别暂停指定设备与全部同步](09-pause.md)

**设计依据**　[ADR 0001](../../../docs/adr/0001-use-tailcat-for-all-sync.md)、[ADR 0006](../../../docs/adr/0006-isolate-roster-verification-from-sync.md)

## 要交付的行为

两台电脑在没有可用 DERP 的环境重启仍能编辑，恢复网络后自行补齐。多台设备陆续离线和归来时，在线设备不因重试积压而停摆。

## 验收条件

- [x] 重启并阻断 DERP（受控回环），能浏览附近设备也不宣称已建隧道。两端可独立新增修改。恢复后无需重新开窗、输入地址或配对，离线修改自动补齐。
- [x] 真机验证跨网自动重连，分别记录允许 UDP 直连、仅能中继和路径变化的可观察结果。一次探测仅代表该次路径，不据此承诺始终直连。
- [ ] 两台真机重启时 DERP 均不可达、组播互通，复验离线修改和恢复后自动补齐。
- [x] 用 10 个独立副本分别写入，部分离线、部分暂停并分批归来。保持在线的成员先互相同步。观察连接复用、并发上限和离线重试间隔能退避，不把 10 台设为产品上限。
- [x] 所有成员恢复连通且按需解除暂停后，逐台比较成员名单、每个来源的连续向量、清单及待办内容。重开目录仍一致，不能仅对比条数。

## 验证方式

提交真机与受控规模两份结果。记录每轮可达关系、合成改动、重试与收敛观察，不用模拟网络代替跨网和中继验证。

## 场景与用户故事

- [S39 两台电脑重启且 DERP 不可达，随后恢复网络](../../../docs/tailcat.md#s39) · [用户故事 39](../spec.md#story-s39) · [验收记录](../acceptance.md#record-s39)
- [S49 10 台设备各自产生修改，部分离线后陆续重连](../../../docs/tailcat.md#s49) · [用户故事 49](../spec.md#story-s49) · [验收记录](../acceptance.md#record-s49)

## 本次验证结果

2026-12-31，`885fe41` 加 T17–T22 与本次 T10 工作树。macOS arm64、Go 1.27.5、Tailcat v0.8.0。所有副本使用独立临时目录、合成机器信息和待办。通过三端共用的本机 API 操作后台，使用真实 Tailcat 和回环 DERP/STUN。没有修改系统网络、接入点、系统时钟或日常安装。未新增交互入口，本次没有进行三端人工操作。

### S39 受控断网

- 原有 `TestTailcatSyncAndRestart` 只让地图 URL 不可用，持久区域中的中继仍工作。`TestTailcatLostRelayOnRestart` 在停掉中继后分别重开两个目录，验证离线写入，不验证中继重新可用。
- [TestTailcatRestoreRelay](../../../cmd/reconnect_test.go) 先让 A、B 各自建待办、加入同一组并同步。两端停服，排除原直连和存量 DERP 会话。[测试中继](../../../internal/testrelay/relay.go)拒绝新 DERP 会话，保持地址不变。重开两个目录，各自浏览到另一测试中继上的独立窗口。确认中继实际拒绝了连接，两边在线数均为 0，原成员显示 `peer_unavailable`。各自修改已有待办并新建一条，只有本机向量增加 2。
- 恢复同一中继，不重启、不手动同步、不开新窗口、不再次入组。双方自动得到两条修改后的待办和两条新增待办。原成员身份、第 2 版名单、连续向量、清单、待办字段及逐条历史来源均一致。
- [TestTailcatReconnectOneWay](../../../internal/netx/reconnect_test.go) 仅由 A 发起，先验证两次拉取复用同一条已获准的连接。停 B、A 写入、确认连接失败，再重开 B 并写入。B 只监听，不主动回拨。修复前 A 在 B 重开后 30 秒仍报 `original sender failed to reconnect to a restarted listener`。修复后双方获得三条待办，清单和向量相同。
- 接收端重启丢失内存授权。曾成功握手的 Tailcat 客户端即使换了 TCP 连接也会跳过首次握手。[持久核验通道](../../../internal/netx/verify.go)与[同步通道](../../../internal/netx/tailcat.go)发生传输故障后，下次发现仍有该成员才按持久身份与已签署地址重建通道，重新核验。不会重放失败请求、轮换身份或把 HTTP 拒绝视为传输故障。两项真实回环回归均连续三轮通过竞态检测。

### S49 十副本分批恢复

[TestS49](../../../cmd/scale_test.go) 使用十份目录和十个正式后台。每人先建独立清单和待办，A 建组，另九人依次用普通邀请入组，每次确认新版名单和历史已在当时的所有副本上一致。每人再分别改自己的清单名、改原待办标题并新增一条待办。用每次写入端返回的实体和原始来源记录建立预期结果。表内操作、清单和待办数均为该轮每个参与同步的副本应有的值。

| 可交换待办的设备 | 该轮操作 | 操作 | 清单 | 待办 |
| --- | --- | ---: | ---: | ---: |
| A–J | 核实第 10 版名单和十份初始历史 | 20 | 10 | 10 |
| E–H | A–D 停服，I、J 暂停全部，E–H 写入。I、J 保持原向量 | 32 | 10 | 14 |
| B、C、E–H | B、C 重开后写入，管理设备 A 仍离线 | 38 | 10 | 16 |
| A–H | A、D 重开后写入，I、J 仍暂停 | 44 | 10 | 18 |
| A–J | I、J 暂停时各自写入，确认没有互传及外泄，再解除暂停 | 50 | 10 | 20 |
| 逐个单独重开 | 先全停，每次只开一个，避免邻居先修复再检查 | 50 | 10 | 20 |

每轮核对组号、角色和管理权限、原成员身份、完整成员列表、精确向量、全部清单和待办字段。逐页读取来源，要求每个来源从 1 到向量上界连续、无重复，并比对每条操作的目标、类型、时间及当时机器信息。最终每个来源均有 5 条操作。十台是验收规模，成员数没有相应的产品限制。

初次三轮竞态中的第二轮在快速连续增员时超时，脱敏摘要为 `ordinary join failed … context deadline exceeded`。当时尚未开始断网步骤。无法仅凭一次超时判断是传输、资源竞争还是名单切换导致。最终夹具在每次增员后都逐份核对当时的完整名单、向量、来源与内容，确认完成再办理下一次。失败只输出副本序号、是否超时及是否待确认。没有等待固定时长、自动重发邀请或延长产品超时。下列结果适用于逐次办妥入组的十副本恢复场景，未证明快速连续增员不会超时。

另做快速增员对照。用临时 Go overlay 将 `cmd/scale_test.go` 中每次增员后的 `checkScale` 改为全体加入后只调用一次，仍保留后续所有分批恢复、重开及脱敏断言。对 `./cmd ./internal/netx` 执行 `go test -race -tags s49 -count=5 -timeout=480s -run '^TestS49'` 并指定该 overlay。两项各 5 轮均通过，未再次复现超时。原失败原因仍待确认。临时覆盖层已清理。

### 连接复用、并发和退避

- [调度回归](../../../test/schedule_test.go)在 Go 虚拟时间中通过 HTTP 边界观察真实引擎。改动前一秒周期的连续失败请求为 `[0 1 2 3 4 5 6 7 8]`。原引擎只限制拉取，9 个对端、8 次连续写入并触发补齐时测到 `got 76 simultaneous requests, want 4`。
- 改动后前 8 秒发起于 `[0 1 3 7]` 秒。失败后以配置周期为初始等待，逐次加倍，上限 30 秒。实际发起还须等下一轮检查和空闲名额。手动重试成功后重新从初始周期计算。单次推送失败保留下一次编辑修复缺口的机会。排队期间的修改合并为一次按向量补齐。两项调度用例连续 20 轮竞态通过。初版测试计数器曾报告 `WARNING: DATA RACE`，加锁后复测通过。
- [TestS49RetryTraffic](../../../internal/netx/scale_test.go) 另建十副本，只由 A 发起真实同步。B–E 在第一次拉取前停服，F–J 全部收到 A 的 8 次连续写入。观察到复用连接，并发峰值 4。以一秒检查周期测得一轮竞态运行中四个离线对端第一次失败结束至再次请求为 1.89–6.93 秒，第二次为 2.96–5.01 秒。已知离线重试最多同时占三个名额，排队会使单次观测超过退避下限。确定的倍增及封顶行为由虚拟时间另验。

### 真机复验待办

[跨网路径分支](#fedora-跨网切换)已通过。当前两个网段无法互相发现窗口，不能满足 `outage` 前提。S39 保留部分通过。[S30](07-nearby-pairing.md#s30-双机复验) 的 Wi-Fi 接入点隔离也保留待验。历史 S15 异网迁移、回环及进程级组播限制不能代替这些测试。

1. 准备两台可信真机、独立控制通道及已隔离的合成数据。两端正常配对一次，核对首次同步。另在允许发现、无法访问 DERP 的测试环境同时重启两端，验证离线编辑和发现结果，恢复 DERP 后检查自动补齐。
2. 已完成的跨网分支可按以下方式复验。分别在允许 UDP 直连、只允许中继的跨网环境，观察实际同步连接的路径。在路径改变前后各做双向写入，确认未重新配对也能自动补齐。按两端身份、签名名单、连续来源、清单及待办逐一核对。没有观察到目标路径时保持待验。
3. 只记录匿名设备、网络条件、探测时点、路径类别、结果及恢复耗时。单次 DiscoPing 的直接端点或中继区域仅说明该次探测。禁止记录原始端点、机器信息、地址、邀请、密钥或连接串。

### S39 双进程与真机步骤

2026-12-31，基于 `f1159d9` 的本地工作树。[TestS39](../../../cmd/s39_test.go) 默认在回环启动两个进程。每端使用新建的临时目录和正式后台，写入合成清单和待办。两个进程只经私有管道传递协调消息、一次普通邀请、临时发现标识和结果摘要。同步流量由 Tailcat 承担。每个检查点都比对原成员身份、原签名名单、第 2 版两人名单、完整向量、两份清单、待办字段和逐条历史，写入端还核对本地操作返回的实体。合成来源不得包含真实机器账号或地址。

| 模式 | 条件与操作 | 应观察到的结果 |
| --- | --- | --- |
| `loopback` | 本机两进程，初次同步后都停服，测试中继拒绝新会话。两端重启并分别浏览另一个进程的独立窗口。 | 已发生中继拒绝，两端仍能发现窗口，原成员不可达。离线修改原待办并各加一条，恢复后自动合并，再做一轮带路径采样的双向写入。只作本机回归。 |
| `loopback-direct` | 同一回环恢复步骤，保留正常 UDP 设置。 | 两端在恢复后重新观测到 `direct`，再各自写入。若只有中继路径，此模式不能通过。 |
| `loopback-relay` | 仅为这次命令设置 `TS_DEBUG_ALWAYS_USE_DERP=true`，两个进程启动时都禁止 Tailcat 直连。 | 两端都在 `relay` 路径上收发增长。另核对专用测试 DERP 在写入与收敛期间实际发出的包数增加。 |
| `outage` | 两台真机在允许组播的同一测试网络。两端停服后按提示独立确认 DERP 均已不可达，输入 `offline`。等待两端重启、扫描和写入。保持阻断，输入 `restore`，看到计时提示后才恢复 DERP。 | 双方能看到对方独立窗口。同步端均为 `peer_unavailable`，各自仅本机序号加 2。恢复后每端 4 条待办、每个来源 4 条操作。耗时从恢复提示算到双方核对完成，含人工恢复和控制通道延时。 |
| `direct`、`relay` | 两台真机跨网。前者应允许 UDP 直连，后者须独立确认只能经 DERP。 | 两端均在所选路径上观测到收发计数增加，再分别修改并新增，核对一致后复查两端流量。每端 4 条待办。 |
| `direct-relay`、`relay-direct` | 按模式名顺序准备跨网环境。第一轮完成后保持两个后台和控制通道运行，在外部切换测试网络，确认第二种条件后按提示输入 `relay` 或 `direct`。 | 同一对副本、同一组成员连续通过两轮路径观测及写入。最终每端 6 条待办，两个来源各有 6 条连续操作。不得重启后台、重配、手动同步或再开配对窗口。 |

[只读路径观测](../../../internal/netx/s39.go)只编入 `s39` 标签，读取同步服务端的 Tailcat 状态。只接纳该成员当前获授权的活跃连接，排除核验、配对、无双向流量和其他对等中继。选中直接端点时记录 `direct`，未选中直接端点且有 DERP 区域时记录 `relay`。后者可能包括尝试直连期间的回退。必须另有网络条件佐证才可判定“仅中继”。同一阶段写入前后要求路径类别和连接身份匹配、收发字节数均增长。写入前若连接或路径变化、计数回退，重新积累样本。两端就绪后在写入前重取基线，排除等待另一端期间的流量。写入和等待收敛期间每 100 毫秒取样，结束时再复查。任何样本出现路径或身份变化、失去授权、计数回退均使该阶段失败。真机直连样本排除无效端点、回环、共享地址空间和控制隧道的 IPv6 地址段。没有调用主动探测，也不承诺每个包走同一路径。只看发现、就绪状态或单个路径样本不能判为通过。

#### 本机复现

```sh
export GOPROXY=off GOFLAGS=-mod=readonly
go test -race -tags s39 -count=1 -timeout=300s -v -run '^TestS39' ./cmd ./internal/netx
go test -race -tags s39 -count=3 -timeout=420s -v -run '^TestS39$' ./cmd -args -s39-mode=loopback-direct
TS_DEBUG_ALWAYS_USE_DERP=true go test -race -tags s39 -count=3 -timeout=420s -v -run '^TestS39$' ./cmd -args -s39-mode=loopback-relay
go test -tags s39switch -count=1 -timeout=480s -v -run '^TestS39Switch$' ./test
```

#### 受控路径切换

单独的 [TestS39Switch](../../../test/s39_switch_test.go) 仅支持本机，要求本机 Go 支持竞态检测，且模块缓存中有未替换的 `tailscale.com v1.106.4`。测试使用临时模块文件，在依赖的独立副本中给 `sendUDPBatch` 和 `sendUDP` 增加可控丢包。通过 Go overlay 将[双进程测试](../../../test/testdata/s39_switch_test.go)加入本次 cmd 测试构建，启用竞态检测。普通构建、模块缓存、系统网络均不改变。升级依赖时须复核这两个发送函数。

1. 启动两个正式后台和独立的本机 DERP/STUN，配对一次，核对两端原始历史。首次观测到直连后各改一条、增一条。
2. 两个进程都开始丢弃发往对端的 UDP 包。要求两边确实发生丢包、路径自行转为中继、写入后[测试中继的转发计数](../../../internal/testrelay/s39.go)增加。这里只读汇总包数，不采集报文或端点。包数可包含后台流量，不能换算成待办数量。
3. 停止丢包，等待两端自动恢复直连，再做同样的双向修改。全过程不重启、不重新配对、不手动触发同步。每阶段核对同一后台、成员身份和第 2 版签名名单，清单数始终为 2，待办数从 2 依次变为 4、6、8，每个来源的连续操作数也从 2 增至 8。

这是本机受控实验。只能说明这套测试构建在指定丢包条件下的行为。真机断网与跨网切换仍按下节执行，不能使用调试开关或测试依赖副本。

#### 双机复现

只在已获准的两台可信设备与测试网络中运行。确认对端为 Linux amd64，具备 `sh`、`mktemp`、`head`、`sha256sum`。通过独立的 SSH 通道协调，预先核验主机身份并设置可非交互登录的别名 `TSDO_S39_SSH`。不得转发应用端口。中继和直连测试所用网络须与控制通道隔离，防止控制链路也成为可用的直连路径。程序不会改系统网络。

先确认两端均未启用 `TS_DEBUG_ALWAYS_USE_DERP` 或 `TS_DEBUG_NEVER_DIRECT_UDP`。在终端设定 `TSDO_S39_MODE`，一次验证一行中的一种真机模式。只有 `outage` 需要额外提供两端的活动组播网卡，且须允许发布测试窗口。运行时按提示输入模式名确认起始环境。限制每次远端测试执行在 12 分钟内，断网复验还须在独立窗口的 5 分钟有效期内完成扫描。未达到条件、控制通道中断、窗口过期或没有目标路径样本，均不能据此结项。

```sh
(
  set -eu
  umask 077
  export GOPROXY=off GOFLAGS=-mod=readonly
  : "${TSDO_S39_SSH:?}" "${TSDO_S39_MODE:?}"
  case "$TSDO_S39_MODE" in
    outage)
      : "${TSDO_MDNS_INTERFACE:?}" "${TSDO_S39_PEER_INTERFACE:?}"
      export TSDO_MDNS_INTERFACE TSDO_S39_PEER_INTERFACE ;;
    direct|relay|direct-relay|relay-direct) ;;
    *) exit 2 ;;
  esac
  export TSDO_S39_SSH
  unset TSDO_S39_BIN
  work=$(mktemp -d)
  cleanup() {
    for file in "$work/local.test" "$work/linux.test"; do
      if [ -f "$file" ]; then unlink "$file"; fi
    done
    rmdir "$work"
  }
  trap cleanup EXIT
  CGO_ENABLED=0 go test -trimpath -tags s39 -c -o "$work/local.test" ./cmd
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go test -trimpath -ldflags='-s -w' -tags s39 -c -o "$work/linux.test" ./cmd
  export TSDO_S39_WORKER="$work/linux.test"
  "$work/local.test" -test.run '^TestS39$' -test.v -test.timeout=900s -s39-mode "$TSDO_S39_MODE"
)
```

同一条 SSH 连接负责创建私有目录、校验 Linux 程序的 SHA-256、运行与清理。只在连接异常时核对当次目录。不要保留原始日志、目录路径、摘要或身份。实测记录只写匿名两端、版本、外部确认的网络条件、各阶段路径类别、耗时、名单和内容核对结果、未测分支。

### Fedora 跨网切换

2026-12-31，基线 `f1159d9` 加当前工作树。A 为 macOS arm64，B 为 Fedora 44 WSL amd64，Go 1.27.5，Tailcat v0.8.0。两端活动物理或虚拟以太网与 Wi-Fi 的 IPv4 网段不重叠，SSH 的两个端点都使用独立的隧道地址。只用合成数据，默认 DERP 目录，未启用传输调试开关。两端均使用上方双机命令构建的程序，没有替换依赖。只记录程序读到的路径类别、耗时和包数。

| 双机运行 | 直连就绪 / 写入至核对 | 仅中继就绪 / 写入至核对 | B 丢弃的出站 UDP 包 | 测试用时 |
| --- | --- | --- | ---: | ---: |
| 原环境 `direct` | 2.266 秒 / 115 毫秒 | 未切换 | 不适用 | 15.98 秒 |
| `direct-relay` 初验 | 3.478 秒 / 111 毫秒 | 7.256 秒 / 427 毫秒 | 42 | 20.44 秒 |
| `direct-relay` 脚本复验 1 | 3.480 秒 / 108 毫秒 | 8.163 秒 / 414 毫秒 | 45 | 20.19 秒 |
| `direct-relay` 脚本复验 2 | 3.329 秒 / 121 毫秒 | 6.957 秒 / 525 毫秒 | 42 | 20.21 秒 |

每轮只配对一次。两端原始签名名单与成员身份不变，每轮写入都在原清单修改并新增，两个同步监听端都在目标路径上观察到收发计数增长。直连阶段各 2 份清单、4 条待办。切换的三轮最终各 2 份清单、6 条待办、两个来源各 6 条连续操作，逐条内容与历史一致。切换时没有重启、重配、开窗或手动同步。就绪时间从开始等待本阶段路径算起，不包含人工操作和下发限制的时间。丢包数只说明网络限制实际生效，不能换算成经 DERP 的待办数。采样间隙不能逐包证明路径。

#### 复现网络条件

1. 按上方[双机复现](#双机复现)先运行 `direct`。切换需要 Fedora 普通用户可创建临时用户和网络命名空间，具备 `pasta`、`iptables`、`ip6tables` 和 `awk`。只在可信环境执行。使用预部署模式，在 B 以 `umask 077` 和 `mktemp -d /tmp/tsdo-s39.XXXXXXXX` 建立本轮独占目录。将 Linux 程序和[受限网络启动脚本](../../../test/testdata/s39_fedora.sh)分别放为 `s39.worker`、`s39.test`，逐项比对本地与远端 SHA-256，匹配后赋予权限 700。不要把具体路径或摘要写入记录。
2. A 沿用刚构建的本机程序与已核验的 SSH 目标，取消 `TSDO_S39_WORKER`，设 `TSDO_S39_BIN` 为 B 本次目录中的 `s39.test`，启动 `"$work/local.test" -test.run '^TestS39$' -test.v -test.timeout=900s -s39-mode direct-relay`。核实初始条件，按提示确认。脚本禁用端口转发，在临时命名空间启动实际程序，先核验用户和网络命名空间都与外部不同。初验使用临时脚本，复验增加非特权启动、与系统网络命名空间比对以及计数检查。
3. 等第一阶段核对通过且提示切换，在 B 的独立控制通道进入本次目录。仅当 `stage` 为 `private` 时创建空文件 `block`。脚本仅在该命名空间阻断 IPv4 和 IPv6 双向 UDP，保留 TCP。两组规则均复查通过后写入 `blocked`。看到此状态才在 A 确认 `relay`。不在宿主网络运行过滤命令。两端继续通过真实外部网络通信，SSH 不转发同步流量。
4. 须同时看到主测试成功、`stage` 为 `complete` 和 `drops` 为正数。退出后临时网络销毁。核实本次目录，仅清理 `s39.test`、`s39.worker`、`block`、`stage`、`drops`、`xtables.lock`，用 `rmdir` 移除空目录并确认不存在。三轮均已核对清理。没有修改两台宿主机的路由、过滤规则或接入点。

#### 反例与剩余分支

- 临时覆盖层先在恢复计时前让两端完成同步，再单独将写入期间 450 毫秒的路径样本改成中继并恢复。原测试两个反例都通过。现在恢复前重新核对双方状态与离线历史，重启以来有过成功通信也拒绝。另在写入与等待同步期间持续采样，出现异常后即使恢复也不计通过。反例分别报 `unexpected contact during outage` 和 `sync path interrupted during writes`。`TestS39OutageContact`、`TestS39WatchPath`、`TestS39ControlPathExcluded` 保留对应回归。
- [S30 异网回退](07-nearby-pairing.md#fedora-异网回退)证实当前两端不能相互发现窗口。未执行要求组播互通的 `outage`。上述跨网切换保留 DERP 且不重启，不能代替该分支。S39 保持部分通过。

#### 2026-12-31 指定路径与切换复验

基于 `f1159d9` 加本地改动，macOS arm64、Go 1.27.5、Tailcat v0.8.0。保留原回环模式。增加两种指定路径前均报 `unknown S39 mode`，配置回归对两个新模式均报 `valid setup refused`。实现后在两端分别检查配置，另用隔离进程验证了 11 种错误输入、缺少环境确认或调试设置冲突。均在尝试 SSH 前拒绝。

| 本机模式 | 正式依赖下的实测结果 |
| --- | --- |
| `loopback-direct` | full 竞态 3 轮。恢复后双方核对完成分别用时 1.100、2.177、1.203 秒。随后两个同步监听端均观测到直连及双向计数增长。 |
| `loopback-relay` | full 竞态 3 轮。恢复耗时 1.090、1.111、1.196 秒。随后两个同步监听端均观测到中继及双向计数增长。写入与收敛期间测试 DERP 分别发出 24、20、24 个包。 |
| 两种模式的 lite 对照 | 将上方命令的 `-race -tags s39 -count=3` 换为 `-tags 'lite s39' -count=1`。恢复耗时分别为 1.127、1.031 秒，中继组另观察到 20 个包。每次均核对最终 2 份清单、6 条待办、2 个来源各 6 条操作。 |

独立的受控切换首次运行通过。另以 `-count=3 -timeout=720s` 复跑，三轮均依次观测到直连、中继、恢复直连，两端各 8 条待办和 16 条连续操作。开始丢包至两端在中继路径准备写入分别为 7.086、7.130、7.068 秒。停止丢包至直连准备写入分别为 4.635、4.649、4.778 秒。中继阶段写入与收敛期间分别发出 20、24、24 个包。临时覆盖层将专用 DERP 计数固定为 0 时，`loopback-relay` 按预期报 `test DERP did not forward packets during writes`。这些计时只描述本机样本。

此前用临时覆盖层在回环断网恢复后试验同一对后台的直连、中继、再直连，三阶段均完成双向写入。两种切换实验都使用临时依赖副本。未执行真机命令。

- 首轮联合竞态的 [S30 隔离扫描](07-nearby-pairing.md#回环扫描串扰)失败。隔离回环端口后，按下节联合命令复跑 full 竞态两轮、lite 普通一轮，分别通过 58、29 项。另执行 `go test -race -tags lite -count=12 -timeout=720s -run '^TestTailcatMigrationRecheck$' ./internal/netx`，84 项通过。前轮迁移失败仍未复现，原因未确认。
- 全仓按 full、lite、full 竞态、lite 竞态依次执行，耗时 160.1、169.6、196.8、194.7 秒，每套 13 包 428 项通过，另 9 包无测试。S30 的端口修正仅编入 `s30` 标签，由上述联合回归覆盖。
- `make check`、两组含 `s39switch` 的扩展标签 vet、模块校验、格式、JS、命令语法、本地链接及差异检查通过。Linux 和 Windows amd64 的 cmd、netx 两套扩展标签共八个测试程序交叉编译通过，未在目标平台执行。

#### 2026-12-31 本轮复验结果

macOS arm64，Go 1.27.5，Tailcat v0.8.0，`GOPROXY=off GOFLAGS=-mod=readonly`。所有实跑均为本机测试。双机命令未执行，未登录远端、修改系统网络或对实际接入点做切换。S39 保持部分通过。

- 最终 `s39` 竞态三轮共 42 项通过。两端各自发现另一进程的独立窗口，实际中继拒绝连接，原配对保持离线。确认离线新增和修改后恢复中继，原名单下的两份历史分别在 1.083、2.203、2.071 秒完成核对。随后再次双向写入，两端最终各 2 份清单、6 条待办、2 个来源各 6 条操作。回环连接采样为 `direct`，不能作为真机跨网直连证据。
- 路径分类另测中继候选、带中继备用的直连、无路径、非活跃、对等中继、无数据、单向计数、计数回退和连接身份更换。错误平台、缺少场景标签的测试程序均不能用于传输。缺少人工确认、网卡或模式不合法时在连接前终止。最初预检断言匹配了旧网卡提示，按共用校验函数修正后通过。
- S15、S30、S39 联合 full 竞态和 lite 普通各 28 项通过，含三种场景分别正常退出、程序失败、摘要不符及传输截断时的本机清理测试。两套扩展标签的 Linux amd64、Windows amd64 的 cmd 与 netx 测试程序交叉编译通过。没有在这两个平台运行。
- 全仓 full、lite、full 竞态首次分别通过 428 项。首次 lite 竞态有 12 包、426 项通过，`FAIL tsdo/internal/netx`，失败测试为 `TestTailcatMigrationRecheck` 及其中一个子用例。当次过滤器只保留了父测试名，无法确认具体分支和原始断言。未修改迁移实现、测试或超时。用相同标签单独复跑六个子用例各 10 次全通过，随后整套 lite 竞态通过 13 个测试包、428 项，另 9 包无测试。**首次失败原因未确认**，不能据复跑结果断言已修复。后续应保留失败的子用例名、文件行号和脱敏错误类别。
- `make check`、单独及组合标签 vet、模块校验、格式、Web 语法、文档链接和差异检查通过。以下为本轮额外命令，全仓命令见下一节。

```sh
export GOPROXY=off GOFLAGS=-mod=readonly
go test -race -tags s39 -count=3 -timeout=420s -run '^TestS39' ./cmd ./internal/netx
go test -race -tags 's15 s30 s39 s49' -count=1 -timeout=420s -run '^Test(S15|S30|S39)' ./cmd ./internal/netx
go test -tags 'lite s15 s30 s39 s49' -count=1 -timeout=420s -run '^Test(S15|S30|S39)' ./cmd ./internal/netx
go test -race -tags lite -count=10 -timeout=600s -run '^TestTailcatMigrationRecheck$' ./internal/netx
go test -race -tags lite -count=1 -timeout=600s ./...
go vet -tags 's15 s30 s39 s49' ./...
go vet -tags 'lite s15 s30 s39 s49' ./...
```

### 复现命令

从仓库根目录串行执行。S49 单独使用构建标签，避免普通回归默认启动十副本全互联。S15、S30 不指定远程模式，只在回环执行双进程测试。

```sh
export GOPROXY=off GOFLAGS=-mod=readonly
go test -race -count=20 -timeout=60s -run '^Test(OfflineBackoff|BoundedFanout)$' ./test
go test -race -count=3 -timeout=210s -run '^TestTailcat(ReconnectOneWay|RestoreRelay)$' ./internal/netx ./cmd
go test -count=1 -timeout=480s ./...
go test -tags lite -count=1 -timeout=480s ./...
go test -race -count=1 -timeout=600s ./...
go test -race -tags lite -count=1 -timeout=600s ./...
go test -v -race -tags s49 -count=5 -timeout=560s -run '^TestS49' ./cmd ./internal/netx
go test -v -tags 'lite s49' -count=2 -timeout=300s -run '^TestS49' ./cmd ./internal/netx
go test -race -tags 's15 s30' -count=1 -timeout=300s -run '^Test(S15(WorkerLifecycle)?|S30)$' ./cmd
go test -tags 'lite s15 s30' -count=1 -timeout=300s -run '^Test(S15(WorkerLifecycle)?|S30)$' ./cmd
make check
go vet -tags 's15 s30 s49' ./cmd ./internal/netx ./internal/discovery ./internal/sync ./test
go vet -tags 'lite s15 s30 s49' ./cmd ./internal/netx ./internal/discovery ./internal/sync ./test
go mod verify
go mod tidy -diff
gofmt -l .
node --check internal/api/web/app.js
git diff --check
```

本地构建使用临时 `DIST` 运行 `make release-local` 和 `sha256sum -c checksums.txt`。macOS arm64、Linux amd64、Windows amd64 各两个产物均通过校验。另以 `CGO_ENABLED=0` 和上述两套附加标签，对 Linux amd64、Windows amd64 的 `./cmd` 和 `./internal/netx` 运行 `go test -c`。仅在 macOS 执行测试，未部署，未发布。

### 前轮 T10 回归

- 全仓 full、lite、full 竞态、lite 竞态串行通过，每轮 13 个有测试的包和 9 个无测试包，分别耗时 159、162、178、189 秒。
- 最后仅调整了 `s49` 标签下的验收夹具。两项 S49 回归按上面命令通过 5 轮 full 竞态和 2 轮 lite 普通测试。每轮连接复用成立，观测到的并发峰值均为 4。原三轮批次保留失败记录。
- S15、S30 本机双进程的 full 竞态、lite 普通测试均通过。`make check`、两套附加标签 vet、模块校验、格式、JS、文档链接和差异检查通过。S30 的 `isolated` 真机模式没有运行。
