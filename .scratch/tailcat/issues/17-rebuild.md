# T17 · 管理设备遗失或交接无法续办时重建组

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　已通过本机真实 Tailcat 回环验收（2026-12-30，macOS arm64）。S07、S12 通过。

**直接前置**　[T16 凭接任记录完成交接并核验连续转交](16-succession.md)

**设计依据**　[ADR 0003](../../../docs/adr/0003-single-device-group-administration.md)、[ADR 0005](../../../docs/adr/0005-transfer-or-rebuild-device-group.md)、[ADR 0007](../../../docs/adr/0007-separate-replica-proof-from-membership.md)

## 要交付的行为

无法可靠继续管理时，用户从保留的本地副本另建组。新旧组彼此隔离，用户能看清尚未迁移设备的风险。

## 验收条件

- [x] 管理设备短暂离线时不自动选主，不允许其他成员在原组移除它。不可取消的交接暂时中断时提示续办，原设备不能恢复管理权。
- [x] 分别演示 A 遗失、交出后接任者永久损坏、可信冲突。用户显式选择重建前说明旧组仍存在，未离开的成员仍可能同步，迟到的交接仍可在原组生效。取消不得新建组。
- [x] 确认后先停止所有旧组联系，再以保留的本地副本创建新组并成为首任管理设备。保留待办和未同步操作，旧名单、旧连接与旧组成员不取得新组资格。
- [x] 重启不联系旧组。保留直接前一组必要的名单、交接和已知移除依据供迁移核验。新旧组没有共享管理权，旧组成员可另用空目录加入。

## 验证方式

用 A、B、C 及一次中断的交接验证。重建后分别编辑新旧组并观察操作不会跨组传递。让旧交接迟到完成，检查新组无变化。

## 场景与用户故事

- [S07 交接不可取消后 B 永久损坏（Q44）](../../../docs/tailcat.md#s07) · [用户故事 7](../spec.md#story-s07) · [验收记录](../acceptance.md#record-s07)
- [S12 A 遗失，B 保留数据重建组](../../../docs/tailcat.md#s12) · [用户故事 12](../spec.md#story-s12) · [验收记录](../acceptance.md#record-s12)

## 本次验证结果

2026-12-30，在 `885fe41` 基线上验证，macOS arm64、Go 1.27.5、Tailcat v0.8.0、Node 26.15.0。使用隔离目录、合成身份和待办、本机 DERP/STUN。通过本机 API 驱动实际 Tailcat 核验、同步和配对。未对用户目录、系统网络或任何远端组进行操作。

### S07 交出后重建

1. [TestTailcatRebuildReleased](../../../internal/netx/rebuild_test.go) 让 A、B、C 完成配对。A 发起交接，B 接受。在 A 保存交出凭证、B 尚未保存接任记录时关闭 B，重启 A。A 仍显示等待接任，不能邀请、退组或取消交出。临时中断时保留目录、重连续办。
2. 假设 B 无法恢复，A 新增本地待办后确认重建。A 的新组只有自己，版本为 1。再次重启后待办和来源向量不变，原名单不再用于核验或同步。C 保留旧组标识。
3. [TestRebuildSelection](../../../internal/group/rebuild_test.go) 另在交出后保留一份已签发但未送达的消息。A 重建后，B 收到消息仍可在旧组接任。A 拒绝迟到的旧组回执，未取得旧组管理权。TestTailcatRebuildLateTransfer 让 C 在交接间隙重建，随后 A 与 B 通过真实隧道完成原组交接。C 重启后仍管理自己的新组。

### S12 遗失后重建

1. [TestTailcatRebuildLostAdmin](../../../internal/netx/rebuild_test.go) 中 A 离线。B 无法移除 A 或签发邀请，B、C 仍通过真实引擎同步一条待办。预先建立两个方向的连接。B 暂停全部并新增一条待办。发送否定确认返回 409，B、C 仍能核验，C 未收到暂停期间的修改。
2. B 确认后，旧授权和连接失效。保留两条待办、历史来源、向量和全局暂停。重启后没有旧对端。C 的旧目录不能用新邀请加入，另一个空目录可以使用同一邀请。新旧核验地址和同步地址不同，旧地址无法核验。C 退组后仍不能用普通邀请带旧目录跨组。
3. B 再新增一条待办并解除暂停。新组两端收敛到 3 条待办、2 个来源。重新启动 A 并新增旧组待办。A、C 收敛到 2 条，C 没有来自 B 的操作。新组的内容和向量不变。再次重启 B，仅与新成员核验。
4. TestTailcatRebuildOffline 先停止所有副本和测试中继，再重开 B，离线新增并重建。首次联网前，三个监听身份均已更换，原客户端密钥已清空。TestTailcatRebuildInterrupted 在连接断开后注入存储失败。未恢复旧授权，仍能编辑。重启后恢复新组并签发新邀请。

### 可信冲突与三端确认

- [TestTailcatSuccessionFork](../../../internal/netx/succession_test.go) 延续 T16 的两条真实签名分支。C 从阻塞状态显式重建，重启后保留两条本地待办。D 仍在旧组中阻塞。没有根据版本或票数消除原冲突。
- [CLI](../../../cmd/rebuild_test.go) 中英文使用独立服务、实际目录租约和命令解析。错误目录、当前管理端、空输入、否定回答、缺字段、重复确认和多余对象都不重建。确认后重启服务，保留新组和操作向量。另以同一版本的不同交接阶段验证旧确认失效。
- [TUI](../../../internal/tui/rebuild_test.go) 验证三种入口、取消、绑定原目标、双语警告和小窗口。初次断言将换行边框混入正文，报 `missing confirmation detail`。检查实际渲染后，断言忽略边框和颜色码。终端高度不足时禁止确认。另用本机生成的命令行程序连接真实后台，在 60×18 伪终端中英文各执行一次打开、取消、确认，核对新组身份。
- 临时 Go overlay 将浏览器接到真实回环副本。在管理端遗失、已交出和可信冲突三个停点，Chromium 的中英文在 320、375、720、1200 像素窗口均能阅读警告、取消或按 Escape 返回，确认框无横向溢出。确认后由原用例继续核对重启、权限和数据。初次回环夹具使用短实例名，页面无法绑定，改为与正式服务相同的 32 位实例格式后通过。另用实际后台确认普通管理端不显示入口。确认期间收到同版本的新交接请求时，网页撤销旧确认，直接提交旧请求返回 409。
- [组状态测试](../../../internal/group/rebuild_test.go) 验证在途请求取消与排空、断开后重启、旧记录损坏拒绝加载、已知移除与交接依据保留、两次重建只留直接前一组。旧组证据不授予待办访问。旧目录迁移和换管理端后继续办理迁移分别由 T18、T21 复验。

### 可复现验证

在仓库根目录执行以下命令。真实回环用例自动创建并回收独立目录和中继，包含离线重建、断开后恢复和 T16 冲突分支。

```sh
export GOPROXY=off GOFLAGS=-mod=readonly
cases='^Test(Rebuild|TailcatRebuild|TailcatSuccessionFork|TailcatEntranceIsolation)'
go test -race -count=5 -timeout=300s -run "$cases" ./internal/group ./internal/netx ./internal/tui ./cmd
go test -race -tags lite -count=5 -timeout=300s -run "$cases" ./internal/group ./internal/netx ./internal/tui ./cmd
go test -count=1 -timeout=360s ./...
go test -tags lite -count=1 -timeout=360s ./...
go test -race -count=1 -timeout=480s ./...
go test -race -tags lite -count=1 -timeout=480s ./...
make check
go mod verify
go mod tidy -diff
gofmt -l .
node --check internal/api/web/app.js
git diff --check
```

- 两种构建各 4 个包通过 5 轮定向竞态检测。将 `POST /group/rebuild` 加入 [TestTailcatEntranceIsolation](../../../internal/netx/tailcat_test.go) 的本机专用路由清单后，补跑 full 和 lite 普通入口隔离测试以及上述两组定向竞态检测，远端入口均不开放此操作。
- 全仓 4 组各 13 个测试包通过。格式、依赖、静态检查、Web 语法及构建均通过。使用独立临时输出目录执行 `make release-local`，macOS arm64、Linux amd64、Windows amd64 各 full、lite 共 6 份产物的 SHA-256 校验通过。本轮只在 macOS 执行测试，未运行 Linux 或 Windows 原生测试，未发布产物。
- 临时 overlay 和伪终端测试用于补充交互检查，未写入产品。重建入口见[中文用法](../../../docs/README.zh-CN.md#rebuild-group)。原目录迁移、远程迁移和旧组删除不属于本次验收。
