# T14 · 指定旧成员身份并一次完成替换

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　已完成真实 Tailcat 回环验收（2026-12-30，macOS arm64）。S24、S25、S46 通过。T07 的 S30 真机条件另计。

**直接前置**　[T07 通过附近设备和两屏核对码配对](07-nearby-pairing.md)、[T09 分别暂停指定设备与全部同步](09-pause.md)、[T12 按移除事件核对名单确认](12-roster-ack.md)、[T13 本机退组后用原目录重新配对](13-leave-rejoin.md)

**设计依据**　[ADR 0002](../../../docs/adr/0002-separate-device-discovery-from-pairing.md)、[ADR 0004](../../../docs/adr/0004-eventual-revocation-with-retained-history.md)、[ADR 0007](../../../docs/adr/0007-separate-replica-proof-from-membership.md)

## 要交付的行为

A 仍列着 B₁ 时，B 使用原副本重新配对。A 能明确选择要替换的身份，在一份新名单中让 B₂ 接替 B₁。

## 验收条件

- [x] 远程在签发前选定 B₁ 并确认替换。局域网在两屏核对码一致后由管理设备批准替换。提示双方离组修改的合并影响。远程正确兑换不再审批，普通邀请不能新增第二个 B。
- [x] 分别让 C 误用、先移除 B₁、先把 B₁ 换成 B₂。三次均拒绝，操作前后的成员数、名单版本和当前身份不变。不得降级成普通邀请或自动重定向目标。
- [x] 匹配原副本证明且 B₁ 仍为指定目标时，以一次版本变化撤销 B₁ 并列入 B₂。新名单到达即拒绝旧身份，旧确认不计给新身份。来源节点和离组期间的序号连续。
- [x] 另一成员原先暂停 B。可核实同一副本时延续暂停并允许手动恢复，同名同 IP 的新目录不继承。两者都不能继承旧身份的名单确认。

## 验证方式

比较局域网和远程两条完整路径。对同一目标并发发起替换只允许一次变更。重启后核对暂停、成员数、版本和确认归属，丢响应按同一次申请重取。

## 场景与用户故事

- [S24 A 仍列有 B₁，B 用原副本重配（Q42、Q49）](../../../docs/tailcat.md#s24) · [用户故事 24](../spec.md#story-s24) · [验收记录](../acceptance.md#record-s24)
- [S25 C 误用 B₁ 的替换邀请，或兑换前 B₁ 被移除、已换成 B₂（Q42）](../../../docs/tailcat.md#s25) · [用户故事 25](../spec.md#story-s25) · [验收记录](../acceptance.md#record-s25)
- [S46 B 暂停 C 后 C 换身份重新入组（Q47）](../../../docs/tailcat.md#s46) · [用户故事 46](../spec.md#story-s46) · [验收记录](../acceptance.md#record-s46)

## 本次验证结果

2026-12-30，基线 `61d5f71` 加 T14 工作区，macOS arm64、Go 1.27.5、Tailcat v0.8.0。使用隔离目录、合成身份与待办、本机 DERP/STUN、回环 mDNS 和真实 Tailcat 隧道。操作步骤见[中文指南](../../../docs/README.zh-CN.md#replace-device)。本次未做双机同名、Wi-Fi 隔离、跨网或发布验收。

### S24 指定替换

1. [TestTailcatReplacement](../../../cmd/replace_test.go) 分别跑远程和附近路径。B 在第 2 版本机退组，A、B 各新增一条待办。旧身份仍在时普通邀请被拒绝。远程先选 B₁ 并确认签发，B 在原目录兑换后直接完成。附近先核对两屏，核对码不符时关闭窗口，选择管理设备自己时拒绝，重新指定 B₁ 才能批准。第 3 版仍为两人，B₂ 与 B₁ 的成员身份不同。最终共三条待办，两端向量相同，两个来源序号各增加 1。
2. [TestReplacementAdmission 与 TestReplacementCompetingApplications](../../../internal/group/replace_test.go) 在两种入口各并发 8 次兑换。每条路径只变更一次，回调执行前已取消旧传输，旧身份不能再开传输，只能收到本人的移除证明。另让两个各有新密钥、均经原副本签署的申请竞争，两张邀请只成功一张，重启后也只有一个新身份与对应的新回执。
3. [TestTailcatNearbyIsolationAndRecovery](../../../internal/netx/nearby_test.go) 在真实私有隧道丢弃首次成功回包。两端重启后，仅原申请取回原成员身份，随后同步。[TestReplacementRecovery](../../../internal/api/delivery_test.go) 在本机 HTTP 截断远程兑换与首次取回的回包，推进 6 分钟后按原申请重试。已被移除者不能复活。取消后回到原离组状态，残留登记只能再次明确指定。
4. [TestReplacementHistory](../../../internal/group/replace_test.go) 连续三次替换后移除后继身份，再加一人。留组成员从第 4 版直接到第 8 版。第 4 版确认仍有效，后续事件按实际采用的第 8 版计入。重新签名但节点、证明、同版标记或加入版本矛盾的历史均被拒绝。

### S25 错人或过期目标

- C 误用 B₁ 的邀请、拿到指向 B₁ 的附近批准均无资格，也未看见待办。B₁ 先被移除时，原申请不能改作新增。先被换成 B₂ 时，旧邀请不能追到 B₂。对照操作前后双方状态、名单版本、成员身份和成员数。已撤销或到期的邀请、已知来源冲突、只有公钥、申请号或目标不符时均未登记。见[隧道用例](../../../cmd/replace_test.go)、[本机 HTTP](../../../internal/api/delivery_test.go)与[签发端用例](../../../internal/group/replace_test.go)。
- [本机归属和请求校验](../../../cmd/revoke_test.go)覆盖无实例前缀、旧实例、普通成员、本人、短号代替完整身份、名单过期、拒绝确认及重复字段。[错误目录 CLI](../../../cmd/pause_test.go)拒绝操作。[附近窗口](../../../internal/netx/nearby_test.go)和[私有配对、核验、同步服务](../../../internal/netx/tailcat_test.go)都未暴露本机替换操作。

### S46 暂停和确认归属

[TestTailcatReplacementPause](../../../cmd/replace_test.go) 中，A 移除 D 后，B、C₁ 均确认第 5 版。A 暂停全部待办转交，B 单独暂停 C。第 6 版用 C₂ 替换 C₁。B 对第 5、6 版的确认均保留，C₂ 不在两次事件的确认名单中。A、B、C 重启前后各主动同步三轮，B 和 C 仍各自只有一条待办。B 手动恢复后双方补齐为两条。B 再次暂停 C₂，A 移除它，同名、同 IP、同端口的新目录在第 8 版以新来源入组，无暂停、无旧确认，直接补齐两条待办。

### 交互和兼容性

- 用临时 Go overlay 启动三个隔离后台。真实中英文 CLI 验证私密签发、取消、错误目录误用、标准输入兑换、附近批准与取消。60×18 伪终端验证两种语言下选成员、替换提示、签发与撤销、粘贴加入，以及核对两屏后取消和批准。[TUI 回归](../../../internal/tui/nearby_test.go)另验短号前缀碰撞、事件刷新和实际请求字段。
- Chromium 中英文分别完成远程和附近两条路径。检查拒绝错人、确认时可见旧短号和合并提示、改选目标后必须重新勾选、第二窗口中的过期确认失效。320、375、720、1200 像素无横向溢出。浏览器测试仅在内存传递临时邀请。
- 另用临时 overlay 从 `61d5f71` 的 group 实现生成旧目录。新版读入第 6 版并取回旧回执，在第 7 版替换原身份，保留暂停与留组对端第 5 版的确认。没有向后兼容旧客户端读取新替换记录的承诺。升级时请让所有副本使用支持替换的版本。
- 开发中 [TestRedemptionWriteFault](../../../internal/group/result_test.go) 曾报 `group_invitation`。修正为发布成功后才清理未用邀请，发布状态不确定时仍中止旧传输。故障测试复跑通过。

### 复现命令与结果

```sh
export GOPROXY=off GOFLAGS=-mod=readonly
make check
go mod tidy -diff
go mod verify
node --check internal/api/web/app.js
go test -count=1 -timeout=300s ./...
go test -tags lite -count=1 -timeout=300s ./...
go test -race -count=1 -timeout=300s ./...
go test -race -tags lite -count=1 -timeout=300s ./...
go test -race -count=5 -timeout=300s \
  -run 'Replacement|Rejoin|TestRosterAckEvidence|TestTailcatDivergentPrefix' \
  ./cmd ./internal/group ./internal/netx ./internal/api ./internal/tui
git diff --check
```

以上检查全部通过。按 `go test -json` 统计，full、lite、full 竞态和 lite 竞态各有 13 个测试包、126 个顶层测试、118 个子测试通过。五轮重点竞态共 90 个顶层测试、210 个子测试通过。未跳过任何测试用例，另有 9 个包没有测试文件。临时演练脚本未入库。

[Makefile](../../../Makefile) 的 `release-local` 输出到独立临时目录。设置 `CGO_ENABLED=0`，分别用 darwin/arm64、linux/amd64、windows/amd64 执行 `go test -c -o "$out/" ./...` 及其 `-tags lite` 变体。6 个主程序校验和通过。`file` 和 `go version -m` 核对全部 84 个二进制的格式、架构、构建标签和 CGO 配置通过。macOS 两个主程序执行 `version` 和 `devices --help` 通过，Linux、Windows 只交叉编译。
