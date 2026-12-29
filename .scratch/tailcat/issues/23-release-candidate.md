# T23 · 验收单版本升级和三平台发布候选

[任务总表](../README.md) · [首版规格](../spec.md) · [共同验收要求](../README.md#共同验收要求) · [术语表](../../../GLOSSARY.md)

**状态**　`ready-for-agent`

**直接前置**　[T08 按操作查看历史来源与两种隧道地址](08-origin-info.md)、[T10 断网后自动重连并在十台设备间收敛](10-reconnect.md)、[T20 续办、取消迁移并处理残留登记](20-migration-recovery.md)、[T21 重建后转交管理权并继续办理迁移](21-migration-transfer.md)、[T22 按组角色与接任进度安全卸载](22-safe-uninstall.md)

**设计依据**　[ADR 0001](../../../docs/adr/0001-use-tailcat-for-all-sync.md)、[ADR 0002](../../../docs/adr/0002-separate-device-discovery-from-pairing.md)、[ADR 0003](../../../docs/adr/0003-single-device-group-administration.md)、[ADR 0004](../../../docs/adr/0004-eventual-revocation-with-retained-history.md)、[ADR 0005](../../../docs/adr/0005-transfer-or-rebuild-device-group.md)、[ADR 0006](../../../docs/adr/0006-isolate-roster-verification-from-sync.md)、[ADR 0007](../../../docs/adr/0007-separate-replica-proof-from-membership.md)

## 要交付的行为

旧版用户可以保留本地历史切换到唯一的 Tailcat 版本。维护者能用同一份候选程序、验收记录和升级说明判断首版是否达到发布条件。

## 验收条件

- [ ] 构建、持续集成、发布配置、安装器、自更新器、版本信息和帮助统一到每个平台一种程序。为 Linux x86_64、macOS arm64 和 Windows x86_64 核对产物名和校验清单，无 lite 变体或别名。
- [ ] 用旧 full 原地升级及旧 lite 手动重装各走一遍。旧 full 仍能找到原文件名的产物，旧 lite 无法自动找到同名新版，双语安装帮助和发布说明明确手动路径。重装沿用目录，不修改旧 tsnet 目录或读取登录材料。
- [ ] 核对原有来源节点号、操作序号、旧账号与地址、清单、待办、删除记录和未同步修改。升级后可先离线使用，不自动联系旧 tailnet 设备。两端升级后重新配对，验证历史合并与重启。
- [ ] 更新中英文使用说明、架构、协议和故障恢复指引，删除过时的登录与双版本操作入口。保留原始设计验证的适用范围，不把旧版实测当成新版通过记录。
- [ ] 逐一汇总 53 条场景的正反例、CLI/TUI/Web 中英文交互、错端口、暂停与移除、转交中所有邀请类型、真机网络和 10 台恢复证据。执行新版本构建、测试及并发回归。任一缺测、受阻或失败都单独列出。

## 验证方式

只生成并检查本地候选及验收报告。对比三平台构建清单和两条升级路径，附可复验的命令、环境、结果和遗留项。本任务不自动打标签、推送或发布。

## 场景与用户故事

- [S50 full 原地升级、lite 手动重装，各自沿用原目录](../../../docs/tailcat.md#s50) · [用户故事 50](../spec.md#story-s50) · [验收记录](../acceptance.md#record-s50)
