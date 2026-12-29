# T08 · 按操作查看历史来源与两种隧道地址

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　`已完成（本机与合成数据范围）`

**直接前置**　[T05 让两个已配对副本通过独立入口同步](05-authorized-sync.md)

**设计依据**　[ADR 0001](../../../docs/adr/0001-use-tailcat-for-all-sync.md)、[ADR 0002](../../../docs/adr/0002-separate-device-discovery-from-pairing.md)、[ADR 0006](../../../docs/adr/0006-isolate-roster-verification-from-sync.md)

## 要交付的行为

用户能看到某次操作产生时的机器信息，并能辨别哪一个地址属于同步、哪一个属于名单验证。转交操作时，显示的仍是原始来源。

## 验收条件

- [x] 升级包含旧账号和未分类地址的样本，旧字段不重写。新操作保留来源节点、机器名、系统用户名、平台和可用的局域网地址，新登录账号为空。
- [x] 两个常驻实例各自有值、仅同步有值、仅名单验证有值、均无值四种情况分别写入。缺哪项留空哪项，临时配对与客户端临时地址不得进入历史。
- [x] 公网候选地址仅取已有本机网卡和本机候选端点中适用的 IPv4、IPv6，去端口去重，允许缓存值、多值和空值。界面明确称为候选地址，不用对端或 DERP 地址代填，不额外请求查 IP 服务。
- [x] 在线、断网各写入修改，再经另一成员转交并重开目录。核对原始来源、最后修改者和历史机器信息，断网不阻塞编辑，完整连接串不出现在普通展示、历史、发现或诊断中。

## 验证方式

采用合成机器信息和受控网络状态，用本机界面和日志回放比对四组样本。若 T06 或 T07 尚未合入，先验两端来源与公布字段约束，相关任务完成后再复查转交和广播。

## 场景与用户故事

- [S47 带旧账号和 IP 的副本升级，随后在线、离线各写一条操作](../../../docs/tailcat.md#s47) · [用户故事 47](../spec.md#story-s47) · [验收记录](../acceptance.md#record-s47)
- [S48 两个常驻实例均有地址、仅一个可用或均不可用（Q46）](../../../docs/tailcat.md#s48) · [用户故事 48](../spec.md#story-s48) · [验收记录](../acceptance.md#record-s48)

## 本次验证结果

2026-12-29，macOS arm64，Go 1.27.5，Tailcat v0.8.0。使用独立临时目录、合成机器资料、回环 mDNS、本机 DERP/STUN 和真实 Tailcat 隧道。没有向物理局域网公布测试窗口。

### T07 配对期间刷新地址

[新增回归 TestTailcatNearbyOriginRefresh](../../../cmd/nearby_test.go) 通过[测试后台](../../../cmd/group_test.go)注入两组本机地址，沿用正式后台的周期刷新、附近发现、核对和同步流程。

1. 加入端独立写入第一条操作，记录当时的局域网和公网候选地址，两种隧道地址都为空。提交附近申请后，两个常驻服务各有不同的隧道 IP。
2. 在待批期间切换合成地址。等本机 `/nodes` 返回新值后再编辑同一条待办。新操作使用刷新的地址，两个常驻 IP 不变。第一条来源逐字段保持原样。两屏的窗口、申请、核对码和截止时间均不变，管理端仍为第 1 版名单，操作向量为空。
3. 用原核对码批准，双方关窗，名单升至第 2 版。待办和操作向量收敛。重启管理端后，`/origins` 返回的两条历史与加入端批准前保存的结果完全一致。

### 五分钟到期和独立邀请

在竞态检测下用临时 Go 测试覆盖层实等 5 分钟。两端各在空目录中创建一条待办，后台每 300 毫秒运行同步周期，每次实际采样时返回不同的合成局域网地址。开窗前签发一份普通邀请，窗口剩余 60 秒时另签发一份。

- 在剩余 240、180、120、60 和 4 秒时复核。最后一次检查时，管理端和加入端在提交申请后分别刷新了 58、57 次。两屏核对码、申请、截止时间及常驻 IP 都未变，双方仍保留各自的历史。
- 到期后批准失败，双方关窗，重新浏览不再出现旧窗口。名单、操作向量、待办与历史来源不变。第一份普通邀请已到期，使用后仍未入组。第二份仍有效，成功加入并同步。开窗到回退完成共 301.39 秒。
- 初次演练误以为开窗前的邀请仍可用，实际返回 `This invitation has expired.`。第二次演练误将全量历史与单个待办的筛选结果比较。[首次创建待办](../../../internal/api/api.go#L274-L293)还会创建 Inbox，每端各有两条操作。将两端原始记录按操作 ID 合并后，重新跑完整的五分钟流程。两端四条快照和按目标单独查询的结果都与原始记录一致。

### 来源与入口

- [地址分类](../../../internal/netx/origin_test.go)覆盖两个常驻 IP 均有、仅同步、仅核验、均无，以及候选地址去端口、去重和筛选。[真实监听测试](../../../internal/netx/origin_integration_test.go)检查 `/nodes` 和新操作，禁止写入完整连接串。
- [旧数据回放](../../../internal/core/core_test.go)和[批量转交](../../../cmd/offline_member_test.go)验证旧账号与未分类地址。重开目录后，转交的 1,003 条旧操作按 JSON 序列化比对一致，历史作者没有因此成为成员。
- [本机只读接口](../../../internal/api/origins_test.go)按操作返回机器快照。[附近入口](../../../internal/netx/nearby_test.go)拒绝读取 `/origins`，[发现报文](../../../internal/discovery/mdns_test.go)不带机器信息。此前 CLI 的 `tsdo origins [id]`、TUI 的 `o` 面板、Web 待办后的来源按钮及 Chromium 真实窗口检查已通过。

### 三副本转交

另用临时 Go 测试覆盖层，在竞态检测下连续通过三轮。复验时先给 B 写入带旧账号和未分类地址的合成待办，随后按以下顺序操作。

1. B 经附近配对加入 A，在线编辑这条待办，待两端内容和向量一致后停止 A。
2. B 将本机网卡与候选端点的合成输入置空。等本机地址刷新后，再次修改同一条待办。此时没有在线对端。检查新操作的账号为空、旧公网候选已消失、常驻服务 IP 保持不变。
3. 重启 A，待数据补齐后停止 B。C 用独立邀请加入 A，只能从 A 收到 B 的三条操作。重启 C 后，`/origins` 三条快照与 B 逐字段一致。最后修改者仍为 B，待办保留离线修改，B 的操作序号为 3。

### 复现命令

```sh
export GOPROXY=off GOFLAGS=-mod=readonly
make check
go test -count=1 -timeout=240s ./...
go test -tags lite -count=1 -timeout=240s ./...
go test -race -count=1 -timeout=240s ./...
go test -race -tags lite -count=1 -timeout=240s ./...
go test -race -count=3 -timeout=330s \
  -run '^Test(TailcatNearby|TailcatEntranceIsolation|TailcatOfflineAdmin|TailcatUpgradeAndRelay|TailcatUnavailableLocalEditing|TailcatLostRelayOnRestart|TailcatRelayMultiPage|Nearby|Discovery|Origin|NodeInfo|ParseAddress|PublicCandidates)' \
  ./cmd ./internal/netx ./internal/group ./internal/discovery ./internal/core ./internal/api ./internal/tui
go mod tidy -diff
go mod verify
git diff --check
```

上述命令覆盖仓库内的常规回归。五分钟实等和三副本转交使用临时测试覆盖层，复验步骤见上文。

四轮全包测试各有 13 个包执行测试、9 个包无测试文件。每轮 87 个顶层测试和 68 个子测试通过，无用例跳过。另对 7 个包中的 26 个顶层测试执行 3 轮竞态检测，均通过。覆盖同名目标、拒绝与取消、私密邀请回退、入口隔离、回包丢失后的恢复、来源冲突和地址刷新。

### 跨平台编译

```sh
set -e
export GOPROXY=off GOFLAGS=-mod=readonly CGO_ENABLED=0
out=$(mktemp -d)
make release-local DIST="$out/dist"
(cd "$out/dist" && shasum -a 256 -c checksums.txt)
for target in darwin/arm64 linux/amd64 windows/amd64; do
  export GOOS="${target%/*}" GOARCH="${target#*/}"
  for variant in full lite; do
    tags=""
    if [ "$variant" = lite ]; then tags=lite; fi
    dir="$out/tests/$target/$variant"
    mkdir -p "$dir"
    go build -tags="$tags" ./...
    go test -c -tags="$tags" -o "$dir/" ./...
  done
done
```

6 个程序的 SHA-256 校验通过。每组编出 13 个测试程序，共 78 个，文件格式与架构均匹配。仅在 macOS 执行程序和测试。

回环覆盖本机地址变化与转交。S30 双机同名设备与 Wi-Fi 组播隔离仍待真机复验，实际跨网切换与重连由 T10 验收。
