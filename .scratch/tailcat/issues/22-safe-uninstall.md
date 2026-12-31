# T22 · 按组角色与接任进度安全卸载

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　已完成隔离目录验收（2026-12-31，macOS arm64）。S51、S52 通过，复验 T01 的 S53、T16 的 S06。

**直接前置**　[T16 凭接任记录完成交接并核验连续转交](16-succession.md)

**设计依据**　[ADR 0003](../../../docs/adr/0003-single-device-group-administration.md)、[ADR 0005](../../../docs/adr/0005-transfer-or-rebuild-device-group.md)、[ADR 0007](../../../docs/adr/0007-separate-replica-proof-from-membership.md)

## 要交付的行为

用户可选择只停服务保留数据，或在确认能够安全退出后删除本地目录。无法核实副本、组状态、管理权或停服结果时，保留目录并说明下一步。

## 验收条件

- [x] 使用 `--keep-data` 只停对应服务。普通成员、管理设备和交接中副本均保留数据、身份及进度。重装沿用原目录，按可信名单复核资格，不能单凭旧目录恢复已撤销权限。
- [x] 删除普通成员目录前提示本地待办、未同步修改和原副本证明将丢失。按本机退组处理，远端名单不自动改变。多人组管理设备即使其他成员全离线也要先转交，唯一成员须先确认结束组。
- [x] 不可取消的交接中缺失可信接任记录时保留续办数据。第三方转交的正确接任记录可解除限制，单方交出、错误组别或其他交接的记录均不足。明确可续办或永久无法完成时显式重建。
- [x] 复用服务归属和停服检查。错误目录、停服超时、状态不可读分别保留目录，不误停无关服务。`--yes` 只跳过一般确认，不能越过角色、接任或停服检查。

## 验证方式

仅在测试创建的隔离临时目录内跑真实卸载命令，旁路副本放置独立的合成待办作为对照。每个拒绝路径复查数据和续办能力，每个允许路径复查远端名单。

## 场景与用户故事

- [S51 多人组管理设备、唯一成员和交接中设备分别尝试删除目录（Q60）](../../../docs/tailcat.md#s51) · [用户故事 51](../spec.md#story-s51) · [验收记录](../acceptance.md#record-s51)
- [S52 普通成员删除目录，管理设备保留数据卸载后重装（Q60）](../../../docs/tailcat.md#s52) · [用户故事 52](../spec.md#story-s52) · [验收记录](../acceptance.md#record-s52)
- [S53 错端口、停服结果不明和组状态不可读（Q63）](../../../docs/tailcat.md#s53) · [用户故事 53](../spec.md#story-s53) · [T01 复验记录](../acceptance.md#record-s53)

## 本次验证结果

2026-12-31，`feat/t17-rebuild` 分支，基于 `885fe41` 的本地工作树。环境为 macOS arm64、Go 1.27.5、Tailcat v0.8.0。只操作测试创建的临时目录、合成身份和合成待办。进程管理仅有 CLI 入口。中英文命令连接本机 API，配对、转交、撤销使用真实引擎、Tailcat 和本机 DERP/STUN。未改动日常安装和系统网络。

### S51 角色与交接

- [TestUninstallAdmin、TestUninstallKeepData](../../../cmd/uninstall_test.go) 验证唯一成员不能用 `--yes` 结束组。取消 `devices end` 仍拒绝，确认结束后可以删除。多人组即使只剩管理设备在线，也提示先 `devices transfer`。最初出现 `denied uninstall stopped or changed administrator`。增加停服前只读检查后，拒绝分支保留服务、待办和管理能力，另一成员重连后可直接办理转交。
- 首次重连转交连续三次报 `handoff phase not reached offered`。临时 Go overlay 仅观察阶段与成败，发现新连接核验成功，旧连接发起下一次挑战失败。仅关闭空闲 HTTP 连接的两次对照仍失败。[VerifyMember](../../../internal/netx/tailcat.go) 现仅在原对端连接仍有效且核验成功时采用新验证通道，保留原同步通道与身份，不复活已经移除的对端。相同用例连续三轮竞态通过，未延长等待期限。
- TestUninstallKeepTransfer 在双方准备和待同意时分别拒绝删除。双方用 `--keep-data` 停服，重开两份目录，原有提议、成员身份、待办与向量均一致。按原提议确认，只有接任者能签发邀请。
- [TestTailcatUninstallHandoff](../../../internal/netx/uninstall_test.go) 手动控制每次真实核验，避免后台提前送达回执。A 持久交出、B 已同意时分别拒绝删除。最初缺少恢复提示，报 `missing continuation and rebuild guidance`。修复后保留进度，提示重连续办或永久无法完成时显式重建。B 保存接任记录后中断回包，C 取得新名单，关闭 B。C 在真实挑战上分别提供异组、缺回执和同组同接任者另一提议的签名材料，均返回 403。每次运行卸载并重开 A，原交出状态、续办资格和本地历史仍在。最后 C 代转正确记录，A 采用第 4 版并按普通成员删除，B、C 名单均不变。
- [TestTailcatSuccessionRelay、TestTailcatSuccessionFork](../../../internal/netx/succession_test.go) 补测缺失历史与可信冲突时拒绝删除。原有的补齐与保留两层暂停、冲突后显式重建路径继续运行。

### S52 本机退组与重装

- [TestUninstallMember](../../../cmd/uninstall_test.go) 先复现 `missing deletion warning` 和 `ordinary member could not remove its own data`。修复后两端各有一条独立修改，普通成员暂停同步。中英文都先提示本地待办、未同步修改及原副本证明会丢失。取消不停止服务。使用 `--yes` 仍有警告。成功后仅该目录消失，另一端的成员、名单版本、待办和来源向量均不变。
- TestUninstallKeepData 先同步一条待办。管理设备和普通成员分别保留目录停服，核对另一端仍可使用。管理设备重开后用原身份移除离线成员，再新增一条待办。原成员重开后采用第 3 版移除证明，原记录仍在，不能同步新待办，仍可编辑。删除这个已移除副本不改变管理设备的名单或历史。

### S53 服务归属和停服

- TestUninstallSafety 将普通成员目录指向另一台正在编辑的管理设备。交互确认、`--yes` 和 `--keep-data --yes` 均拒绝，两端可继续读取不同的待办。再用真实目录租约和回环监听模拟返回 HTTP 200 但不退出的服务，实际等待 5 秒后拒绝删除。截断组记录也拒绝。恢复测试记录并重开，逐端比对名单、身份、来源向量及待办。
- TestUninstallReplacedDirectory 先复现 `confirmation for one directory deleted a different replica`。原目录和替换目录都具备独立删除资格。修复后两份数据均能重开。TestUninstallReplacedService 验证同目录、同端口的重启实例不会被旧确认停止。TestUninstallRoleChanged 验证用户读提示期间建组，命令拒绝后服务仍在线。
- [T01 回归](../../../cmd/replica_test.go) 另测停服拒绝、仅关闭监听、重定向、探测超时、启动中与删除中。[TestGroupRemoval](../../../cmd/group_test.go) 检查签名、节点、原副本证明缺失或损坏等反例。`--keep-data` 无需修复组记录即可停止归属明确的服务。

### 复现与全仓结果

在仓库根目录使用独立临时目录。四套全仓测试依次执行。

```sh
export GOPROXY=off GOFLAGS=-mod=readonly
go test -race -count=3 -timeout=280s \
  -run '^Test((Tailcat)?Uninstall|GroupRemoval|StopRequiresConfirmedExit|ReplicaPortReuse|(Tailcat)?Succession|TailcatHandoff|HandoffCLI)' \
  ./cmd ./internal/netx ./internal/group
go test -race -count=3 -timeout=160s \
  -run '^Test(UninstallRoleChanged|UninstallReplacedService|UninstallReplacedDirectory|TailcatSuccessionRelay|TailcatSuccessionFork)$' \
  ./cmd ./internal/netx
go test -count=1 -timeout=480s ./...
go test -tags lite -count=1 -timeout=480s ./...
go test -race -count=1 -timeout=600s ./...
go test -race -tags lite -count=1 -timeout=600s ./...
go test -race -tags 's15 s30' -count=1 -timeout=300s -run '^Test(S15(WorkerLifecycle)?|S30)$' ./cmd
go test -tags 'lite s15 s30' -count=1 -timeout=300s -run '^Test(S15(WorkerLifecycle)?|S30)$' ./cmd
make check
go vet -tags 's15 s30' ./cmd ./internal/netx ./internal/discovery
go vet -tags 'lite s15 s30' ./cmd ./internal/netx ./internal/discovery
go mod verify
go mod tidy -diff
gofmt -l .
node --check internal/api/web/app.js
git diff --check
out=$(mktemp -d)
make release-local DIST="$out"
(cd "$out" && sha256sum -c checksums.txt)
```

- 三包定向竞态连续三轮通过。随后补入确认期间建组、缺少交接历史和可信冲突时的卸载断言，这五个涉及确认与接任历史的用例再跑三轮竞态均通过。
- 三平台六个临时产物的 SHA-256 均通过。用临时 Go overlay 仅将卸载命令的测试驱动换为调用编译产物，仍由原测试创建合成副本并断言行为。macOS full 和 lite 分别运行 version、卸载帮助及 TestUninstallMember、TestUninstallAdmin、TestUninstallKeepData、TestUninstallKeepTransfer、TestUninstallSafety、TestTailcatUninstallHandoff，全部通过。Linux、Windows 仅交叉编译。未发布。
- 全仓 full、lite、full 竞态、lite 竞态分别用时 147、156、175、179 秒。每套 13 个测试包通过，9 个包无测试，退出码均为 0。S15、S30 两组本机标签分别用时 37、31 秒，均通过。
- `make check`、两组附加标签的 vet、模块校验、依赖整理差异、Go 格式、Web 语法、文档本地链接与 `git diff --check` 均通过。另用 `go test -c` 交叉编译了 Linux amd64、Windows amd64 的 cmd、internal/netx 测试程序。未进行真机接入点隔离、跨网切换或旧版本升级演练。
