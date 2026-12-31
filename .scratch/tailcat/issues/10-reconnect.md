# T10 · 断网后自动重连并在十台设备间收敛

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　已实现，受控断网与十副本分批恢复通过。S39 部分通过，S49 通过。跨网直连、仅中继与路径切换待真机复验。

**直接前置**　[T07 通过附近设备和两屏核对码配对](07-nearby-pairing.md)、[T09 分别暂停指定设备与全部同步](09-pause.md)

**设计依据**　[ADR 0001](../../../docs/adr/0001-use-tailcat-for-all-sync.md)、[ADR 0006](../../../docs/adr/0006-isolate-roster-verification-from-sync.md)

## 要交付的行为

两台电脑在没有可用 DERP 的环境重启仍能编辑，恢复网络后自行补齐。多台设备陆续离线和归来时，在线设备不因重试积压而停摆。

## 验收条件

- [x] 重启并阻断 DERP（受控回环），能浏览附近设备也不宣称已建隧道。两端可独立新增修改。恢复后无需重新开窗、输入地址或配对，离线修改自动补齐。
- [ ] 真机验证跨网自动重连，分别记录允许 UDP 直连、仅能中继和路径变化的可观察结果。一次探测仅代表该次路径，不据此承诺始终直连。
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

本轮无可用的真机网络环境。S39 保留部分通过。[S30](07-nearby-pairing.md#s30-双机复验) 的 Wi-Fi 接入点隔离也保留待验。历史 S15 异网迁移、回环及进程级组播限制不能代替这些测试。

1. 准备两台可信真机、独立控制通道及已隔离的合成数据。两端正常配对一次，核对首次同步。另在允许发现、无法访问 DERP 的测试环境同时重启两端，验证离线编辑和发现结果，恢复 DERP 后检查自动补齐。
2. 分别在允许 UDP 直连、只允许中继的跨网环境，观察实际同步连接的路径。在路径改变前后各做双向写入，确认未重新配对也能自动补齐。按两端身份、签名名单、连续来源、清单及待办逐一核对。没有观察到目标路径时保持待验。
3. 只记录匿名设备、网络条件、探测时点、路径类别、结果及恢复耗时。单次 DiscoPing 的直接端点或中继区域仅说明该次探测。禁止记录原始端点、机器信息、地址、邀请、密钥或连接串。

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

### 最终回归

- 全仓 full、lite、full 竞态、lite 竞态串行通过，每轮 13 个有测试的包和 9 个无测试包，分别耗时 159、162、178、189 秒。
- 最后仅调整了 `s49` 标签下的验收夹具。两项 S49 回归按上面命令通过 5 轮 full 竞态和 2 轮 lite 普通测试。每轮连接复用成立，观测到的并发峰值均为 4。原三轮批次保留失败记录。
- S15、S30 本机双进程的 full 竞态、lite 普通测试均通过。`make check`、两套附加标签 vet、模块校验、格式、JS、文档链接和差异检查通过。S30 的 `isolated` 真机模式没有运行。
