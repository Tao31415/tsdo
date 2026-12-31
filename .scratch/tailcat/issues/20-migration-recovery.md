# T20 · 续办、取消迁移并处理残留登记

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　已完成真实 Tailcat 回环及三端双语验收（2026-12-31）。S17、S18、S21 通过。

**直接前置**　[T14 指定旧成员身份并一次完成替换](14-replace-member.md)、[T19 异地核验并签发指定副本的迁移邀请](19-remote-migration.md)

**设计依据**　[ADR 0002](../../../docs/adr/0002-separate-device-discovery-from-pairing.md)、[ADR 0005](../../../docs/adr/0005-transfer-or-rebuild-device-group.md)、[ADR 0007](../../../docs/adr/0007-separate-replica-proof-from-membership.md)

## 要交付的行为

C 断开旧组后即使掉线也可继续编辑。用户能续办或立即取消。若新组已有登记且旧结果已到期，可重新核验并明确替换该登记。

## 验收条件

- [x] 分别在断旧组后兑换前和成功后丢失响应时重启 C。显示“迁移未完成”，可离线编辑，不自动回连旧组。仅丢响应时证明同一次申请取回已有结果，次数、成员数与名单版本不再增加。
- [x] 成功状态未知且新组离线时仍可取消，立即停止联系并独立使用，提示“新组可能仍列有本机”。本机取消不能撤销已生效的远端授权。管理设备可稍后核对、移除或安排重配。
- [x] 结果过期而登记仍在时，必须重走迁移核验窗口，核实同一副本，明确选定残留登记。签发同时绑定副本和登记的迁移邀请，兑换前复查，一次变更完成替换，不增加成员数。
- [x] 兑换前登记消失或变更则拒绝，不自动改为新增或覆盖新身份。旧证明和普通替换邀请均不能跳过迁移核验。已带入新组历史的原目录不得重新加入旧组。

## 验证方式

用可控时间和网络中断区分未兑换、已兑换未回执、已取消及结果过期四种状态。重启后对照两端登记、离线编辑和实际连接对象，检查不会回流历史。

## 场景与用户故事

- [S17 C 断开旧组后断网并重启（Q51）](../../../docs/tailcat.md#s17) · [用户故事 17](../spec.md#story-s17) · [验收记录](../acceptance.md#record-s17)
- [S18 已兑换但响应丢失，新组离线，C 取消迁移（Q57）](../../../docs/tailcat.md#s18) · [用户故事 18](../spec.md#story-s18) · [验收记录](../acceptance.md#record-s18)
- [S21 C 取消后旧结果到期，新组仍有该条登记（Q62）](../../../docs/tailcat.md#s21) · [用户故事 21](../spec.md#story-s21) · [验收记录](../acceptance.md#record-s21)

## 本次验证结果

2026-12-31，基线 `885fe41` 加本地 T17–T21 工作树。macOS arm64、Go 1.27.5、Tailcat v0.8.0。测试只使用临时目录、合成身份和待办、本机 DERP/STUN、真实 Tailcat 隧道与同步引擎。只推进组时钟，不改系统时钟或网络。操作见[中文指南](../../../docs/README.zh-CN.md#migrate-group)。

### S17 重启与续办

[真实回环用例](../../../internal/netx/migration_recovery_test.go)在 C 上断开旧组、重启、确认无同步对端并写入离线待办。只在用户执行续办后才取得新组权限。

| 中断点 | 实测 |
| --- | --- |
| 签名退组已持久化，地址尚未轮换 | `TestTailcatMigrationResumeBeforeSend` 修复前报 `could not finish the original application after restart`。修复后先换掉旧地址，再用原申请完成第 2 版登记。旧组无法重新核验，离线编辑到达 B。 |
| 地址已绑定，第一次请求没有到达登记处理器 | `TestTailcatMigrationRecovery/unsent` 中 B 仍为第 1 版。签发端签名确认没有结果后，C 使用相同的成员身份和地址再发一次。两次请求只有一次登记。 |
| 已登记但成功响应丢失 | `lost` 在原邀请仍有效时先查已有结果。整个过程只有一次兑换请求，恢复后第 2 版、两名成员。再次续办被拒绝。`unsigned` 另验未签名的结果缺失错误不会触发重发。 |
| 未送达且签发期限已到 | [TestMigrationRecoveryUnsentExpiry](../../../internal/group/migration_recovery_test.go) 中原批准失效，取消后无残留提示。别的新组不能借用授权。原目标重新核验并批准后才首次登记。 |

恢复成功后两端各自的待办合并到相同操作向量。C 退出新组再尝试原 A 指定旧身份的替换邀请，被拒绝。C 保留两条待办，A 仍为零。已登记结果的精确内容、成功时间及期限另由 [TestMigrationExpires](../../../internal/group/migration_test.go)、[TestTailcatMigrationDeadlines](../../../internal/netx/remote_migration_test.go) 和 [TestTailcatMigrationHandoffDelivery](../../../internal/netx/migration_handoff_test.go) 交叉验证。

### S18 离线取消

- 首轮 `cancel`、`replace`、`removed` 均报 `offline cancellation lost ability to verify again`。原处理只保留退组证明。现在断开前用原成员身份为同一目标签署重新核验的依据。放弃续办后清除申请密钥、回调与签发信息，保留本机签名的公开登记标识。改动其中的原身份授权、目标、登记或不确定状态均无法通过验证。
- B 第 2 版已登记，丢弃成功回包并关闭 B 的网络。C 可立即取消，看到「新组可能仍列有本机」及身份。重启仍可读离线修改，不能继续取回，不连接旧组。B 重启后仍需明确移除，移除后第 3 版只剩 B。
- `TestTailcatMigrationCancelDuringRecovery` 暂停签发端的结果查询，在另一条本机请求中取消。无需放行签发端，续办请求即中止。C 保持独立，B 仍为两人。取消不撤销任何已生效的远端授权。

### S21 到期后明确替换

1. [TestMigrationRecoveryRetention](../../../internal/group/migration_recovery_test.go) 在结果到期前一纳秒分别向 B 和接任者 D 发起核验。D 首轮报 `replacement offered while original result is retained`。现在交接时只把相关身份及替换截止时间加入有签名的前组核验依据。接任者没有原兑换结果。双方均在原期限内拒绝，到期时允许重新核验。
2. C 无法用普通替换邀请加入。缺少旧成员授权、当前副本签名或申请不匹配均被拒绝。替换必须在两端携带完整的同一登记。漏传返回 400，错选返回 409。去掉替换目标并重新签名的批准也无效。
3. 真实回环 `replace` 重新核验、明确批准、由 C 再确认。B 仅从第 2 版推进至第 3 版，两名成员，旧身份同版撤销。新组双向合并，旧组仍无待办。
4. 回环 `removed` 在签发后撤销目标。[TestMigrationRecoveryChangedTarget](../../../internal/group/migration_recovery_test.go) 另在 C 已签出兑换请求时分别移除目标、换成同一副本的另一身份。对照完整管理端状态，拒绝前后相同。C 保持独立，重新开窗也不追随其他身份。

### 三端双语

- [TUI 回归](../../../internal/tui/migration_test.go) 检查 60×18 的提示、取消、全长登记与两次确认字段。普通批准键无法批准替换。临时 Go 覆盖层让正式后台的配对监听只丢首次成功回包，重启 C 后推进组时钟 24 小时。中英文 CLI 实测过期续办、拒绝取消、确认取消、漏选、错选、撤回批准与完成替换。中英文伪终端实测取消、再次粘贴核验、管理端 `x`、申请端 `a` 和双方 `y`。后台最终均为第 3 版、两名成员。
- 初次伪终端演练在回收客户端时挂起。停止演练后中文客户端在隔离目录自动启动了空后台。核实目录、临时可执行文件、进程和端口后，使用对应的 `stop` 命令停服并检查进程已退出。保留服务锁。驱动改为先核对测试后台状态并限制退出等待时间，再以全新目录通过两种语言。
- Playwright 包装脚本在离线模式报 `ENOTCACHED`，使用本机已有 CLI 0.1.27。Chromium 双页面两种语言均完成过期查询、取消确认与退出确认、重载查看登记、重新核验、旧确认失效、再次核验和最终替换。320、375、720、1200 像素无横向溢出。入口仅在内存中传递。临时驱动未入库。

### 复现与全仓结果

在仓库根目录执行。S15、S30 使用本机双进程。全仓四套串行运行。

```sh
export GOPROXY=off GOFLAGS=-mod=readonly
go test -race -count=3 -timeout=300s \
  -run '^Test(MigrationRecovery|TailcatMigration(ResumeBeforeSend|Recovery|CancelDuringRecovery))' \
  ./internal/group ./internal/netx ./internal/tui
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

- 三轮定向竞态均通过。full、lite、full 竞态、lite 竞态分别用时 138、137、179、254 秒，退出码均为 0。每轮 13 个测试包通过，9 个包无测试。两套 S15、S30 标签分别用时 46、38 秒，均通过。
- `make check`、两组额外 vet、模块校验、依赖整理差异、格式、Web 语法及差异检查均通过。独立临时目录内构建 macOS arm64、Linux amd64、Windows amd64 的 full、lite 产物并逐个校验 SHA-256，六个均通过。macOS 两个产物已执行 `version`，Linux、Windows 仅交叉编译。
- 本轮没有做新一轮异网双机、接入点隔离或跨网切换实测。没有提交、推送、创建 PR、打标签或发布。
