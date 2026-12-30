// Package i18n provides minimal Chinese/English localization for tsdo.
//
// Locale and timezone are process-local presentation concerns. They are never
// written into replicated data (Entity.Fields / Op.Fields), so a device's
// language or timezone can never cause a sync conflict or log churn.
package i18n

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// Lang is a supported output language.
type Lang string

const (
	LangEN Lang = "en"
	LangZH Lang = "zh"
)

var (
	mu      sync.RWMutex
	current = LangEN
)

// resolveLang picks the effective language. Precedence (highest first):
// explicit (--lang / config), TSDO_LANG, LC_ALL, LC_MESSAGES, LANG, default en.
func resolveLang(explicit string, getenv func(string) string) Lang {
	candidates := []string{
		explicit,
		getenv("TSDO_LANG"),
		getenv("LC_ALL"),
		getenv("LC_MESSAGES"),
		getenv("LANG"),
	}
	for _, raw := range candidates {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		v := strings.ToLower(raw)
		v = strings.ReplaceAll(v, "_", "-")
		// Strip encoding suffix, e.g. ".UTF-8" or "@euro".
		if i := strings.IndexAny(v, ".@"); i >= 0 {
			v = v[:i]
		}
		switch {
		case v == "zh" || strings.HasPrefix(v, "zh-"):
			return LangZH
		case v == "en" || strings.HasPrefix(v, "en-"):
			return LangEN
		}
		// Unknown locale (C, POSIX, fr, ...) falls through to the next candidate.
	}
	return LangEN
}

// Init sets the process language and returns the effective value. Idempotent.
func Init(lang string) Lang {
	l := resolveLang(lang, os.Getenv)
	mu.Lock()
	current = l
	mu.Unlock()
	return l
}

// Current returns the current process language.
func Current() Lang {
	mu.RLock()
	defer mu.RUnlock()
	return current
}

// T translates key into the current language, substituting {0}, {1}, ... with
// args. Fallback chain: current -> en -> key (missing keys stay visible).
func T(key string, args ...any) string {
	mu.RLock()
	lang := current
	mu.RUnlock()
	s, ok := catalog[lang][key]
	if !ok {
		s, ok = catalog[LangEN][key]
	}
	if !ok {
		s = key
	}
	for i, a := range args {
		s = strings.ReplaceAll(s, fmt.Sprintf("{%d}", i), fmt.Sprint(a))
	}
	return s
}

// DisplayTime formats a stored UTC RFC3339 timestamp in the local timezone.
// Legacy date-only values (or unparseable strings) are returned unchanged.
func DisplayTime(raw string) string {
	if raw == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return raw
	}
	return t.In(time.Local).Format("2006-01-02 15:04 MST")
}

// DisplayListName translates the canonical "Inbox" list name for display only.
func DisplayListName(name string) string {
	if name == "Inbox" {
		return T("list.inbox")
	}
	return name
}

// catalog holds all translated strings. Cobra help, protocol tokens, field
// names, RTT units (ms/µs) and third-party errors are intentionally absent.
var catalog = map[Lang]map[string]string{
	LangEN: {
		"transfer.start":                 "Transfer admin",
		"transfer.accept":                "Accept",
		"transfer.cancel":                "Cancel transfer",
		"transfer.decline":               "Decline",
		"transfer.preparing":             "Waiting for {0}. Membership changes are frozen.",
		"transfer.offered":               "{0} wants this device to manage the group.",
		"transfer.released":              "Released to {0}. Waiting for confirmation. Reconnect to finish. Keep this directory.",
		"transfer.accepted":              "Accepted. Reconnect to {0} to finish the transfer.",
		"transfer.declined":              "Declined. Waiting for {0} to reconnect.",
		"transfer.confirm.start":         "Transfer management to {0}? This closes pairing, voids unused invitations and freezes changes. Once handed over, this device cannot take control back. [y/N] ",
		"transfer.confirm.accept":        "Take over from {0}? Only this device will manage members. Both devices keep syncing. [y/N] ",
		"transfer.confirm.cancel":        "Cancel the transfer to {0}? Old invitations and requests will stay invalid. [y/N] ",
		"transfer.confirm.decline":       "Decline the transfer from {0}? [y/N] ",
		"transfer.usage":                 "Use tsdo devices transfer <member-id> to transfer management.",
		"api.group_transfer_offline":     "Could not verify the other device. Bring both devices online and retry.",
		"group.replace":                  "Replace",
		"group.replaceUsage":             "Use tsdo devices replace <member-id> for a private invitation.",
		"group.confirmReplace":           "Issue a replacement invitation for {0}? Redemption retires that identity without further approval. [y/N] ",
		"group.replacementIssued":        "Replacement invitation for {0}. Send privately.",
		"api.group_replace_target":       "The selected member is no longer current or this is a different replica. Check the roster and original directory.",
		"near.replaceUsage":              "Use tsdo devices approve-replacement <member-id> after comparing codes.",
		"near.chooseMember":              "↑/↓ select the old member · b replace",
		"near.confirmReplace":            "Codes match on both screens? Retire {0} and approve its replacement? [y/N] ",
		"group.removeUsage":              "Use tsdo devices remove <member-id>.",
		"group.unconfirmed":              "Cannot connect. Membership unconfirmed. You can edit offline.",
		"group.noAck":                    "Awaiting confirmation for v{0}",
		"ack.title":                      "Roster confirmations",
		"ack.event":                      "Removed {0} in v{1}",
		"ack.received":                   "Confirmed (v{0})",
		"ack.waiting":                    "No confirmation received",
		"ack.none":                       "No remaining peers to confirm",
		"ack.hint":                       "Members may have applied the removal before replying.",
		"tui.ack.help":                   "←/→ removal · ↑/↓ member · r refresh · esc back",
		"group.leave":                    "Leave on this device",
		"group.confirmLeave":             "Leave group {0} on this device? All contact stops. Local edits and history stay. The administrator’s roster is unchanged. [y/N] ",
		"group.left":                     "Left locally. History kept. The administrator’s roster is unchanged.",
		"group.leaveAdmin":               "Transfer administration before leaving a multi-device group. If alone, use tsdo devices end.",
		"group.removedAck":               "Removal verified. Receipt confirmation pending.",
		"group.rejoin":                   "Rejoin the original group",
		"api.group_replace_required":     "The old member is still listed. Ask the administrator to explicitly replace it or remove it before sending a new invitation.",
		"api.group_wrong_group":          "This directory can only rejoin its original group. Keep it and use an empty directory for another group.",
		"api.group_replica_proof":        "Cannot verify this replica’s original membership. Keep this directory and join from an empty one.",
		"group.leftHelp":                 "Left locally. Pair again for a new identity in the original group. Use an empty directory for another group.",
		"tui.devices.help":               "r refresh · esc back",
		"tui.devices.inviteHelp":         "↑/↓ scroll invitation · r refresh · esc back",
		"tui.devices.confirm":            "y confirm · n cancel",
		"group.title":                    "Add device",
		"group.independent":              "Independent · local edits only",
		"group.previous":                 "Previous group ended. Use a separate directory to join another group.",
		"group.create":                   "Create group and add a device",
		"group.join":                     "Join an existing group",
		"group.end":                      "End group",
		"group.remove":                   "Remove device",
		"group.confirmRemove":            "Remove member {0}? They keep received history. [y/N] ",
		"group.removed":                  "Device removed from this group.",
		"group.removedState":             "Removed from the group",
		"group.removedHelp":              "You can edit offline. Group sync has stopped.",
		"group.removeTarget":             "Choose a unique ID of another member (at least 8 characters).",
		"group.confirm":                  "End group {0}? Local todos and history will be kept. [y/N] ",
		"group.cancelled":                "Cancelled. Group unchanged.",
		"group.created":                  "Group created.",
		"group.ended":                    "Group ended. Local todos and history kept.",
		"group.roster":                   "Group {0} · roster v{1}",
		"group.admin":                    "This device · Administrator · Members {0} · {1}",
		"group.pairing":                  "Tailcat sync starts after membership checks.",
		"group.sync":                     "Tailcat · {0}/{1} peers online",
		"api.sync_paused":                "Sync is paused. Resume it in Devices.",
		"group.paused":                   "Paused",
		"group.pausedAll":                "All sync paused",
		"group.globalOnly":               "Global pause",
		"group.pause":                    "Pause device",
		"group.resume":                   "Resume device",
		"group.pauseAll":                 "Pause all",
		"group.resumeAll":                "Lift global pause",
		"group.pauseSaved":               "Sync preferences saved.",
		"group.pauseHeld":                "Saved. Global pause is still on.",
		"group.pauseHelp":                "Rosters still update. Other devices can relay edits. After re-pairing the same directory, resume paused devices manually.",
		"group.pauseTarget":              "Choose all or a unique ID of another member (at least 8 characters).",
		"group.pauseUsage":               "Use tsdo devices pause|resume <member-id|all>.",
		"tui.devices.pauseHelp":          "↑/↓ select peer · p pause/resume · r refresh · esc back",
		"group.members":                  "Current members",
		"group.label.admin":              "Admin",
		"group.label.member":             "Member",
		"group.self":                     "This device",
		"group.disconnected":             "Not connected",
		"group.conflict":                 "Conflict",
		"group.missingHistory":           "Awaiting records",
		"group.handoffBlocked":           "Handoff conflict",
		"group.conflictKeep":             "Source conflict. Keep this directory.",
		"group.conflictJoin":             "Join using a new, empty directory.",
		"tui.devices.scroll":             "↑/↓ scroll · r refresh · esc back",
		"group.waiting":                  "Waiting for a verified peer. Local edits are available.",
		"group.usage":                    "Use tsdo devices [create|nearby|approve|approve-replacement|cancel-nearby|invite|replace|join|recover|cancel-join|cancel-invite|pause|resume|remove|transfer|accept-transfer|decline-transfer|cancel-transfer|leave|end]. Paste invitations through standard input only.",
		"group.pending":                  "Join interrupted. Recover within 24 hours. If the issuer is unavailable, ask the administrator to check member {0} before pairing again.",
		"group.ackPending":               "Joined. Receipt confirmation is pending.",
		"group.recover":                  "Recover join result",
		"group.retryAck":                 "Retry receipt confirmation",
		"group.recovered":                "Join result recovered.",
		"group.ackDone":                  "Receipt confirmed or no longer retained.",
		"group.cancelJoin":               "Discard pending application",
		"group.confirmCancelJoin":        "Stop recovery? The issuer may still list this device. [y/N] ",
		"group.joinCancelled":            "Recovery stopped. Check registration with the administrator.",
		"api.group_join_pending":         "Join interrupted. Run tsdo devices recover.",
		"api.group_join_changed":         "No matching pending request. Refresh and retry.",
		"api.group_result_gone":          "No result available. After 24 hours, ask the administrator to check registration before pairing again.",
		"api.group_result_proof":         "Cannot verify the issuer or application. Check the original issuer and retry.",
		"tui.devices.input":              "{0} characters · enter submit · esc cancel",
		"group.invited":                  "Invitation created. Send it privately. Keep it out of logs.",
		"group.joined":                   "Joined. Sync starts after verification.",
		"group.inviteCancelled":          "Unused invitations cancelled.",
		"group.inviteAction":             "create invitation",
		"group.cancelInviteAction":       "cancel invitations",
		"group.mergeWarning":             "Sync includes edits made while apart. All lists, todos, deletions, machine information and relayed history merge both ways. Shared data cannot be recalled.",
		"group.invitePrompt":             "Paste the one-time invitation on standard input:\n",
		"group.inviteExpiry":             "expires {0}",
		"group.role.admin":               "This device · Administrator · Members {0} · {1}",
		"group.role.member":              "This device · Member · Members {0} · {1}",
		"api.group_request":              "Invalid group request. Reopen device management.",
		"api.group_save":                 "Could not confirm the change. Check storage and refresh the group.",
		"api.group_exists":               "This replica already belongs to a group.",
		"api.group_changed":              "Group or member changed. Refresh and retry.",
		"api.group_confirm":              "Confirm this group change first.",
		"api.sync_unavailable":           "No sync peer is ready. Check pairing and network access.",
		"api.source_conflict":            "Source conflict. Keep this directory. Join from an empty one.",
		"api.group_succession_pending":   "Missing handoff records. Checking other devices automatically. Your pauses stay in effect.",
		"api.group_succession_conflict":  "Trusted handoff records conflict. Sync stopped. Keep this directory and rebuild the group explicitly.",
		"api.group_invitation":           "This invitation is invalid or cannot be redeemed.",
		"api.group_invitation_used":      "This invitation was already redeemed.",
		"api.group_invitation_expired":   "This invitation has expired.",
		"api.group_invitation_cancelled": "This invitation was cancelled.",
		"api.group_invitation_offline":   "Cannot reach the issuer or relay. Check the network and retry.",
		"api.group_already_grouped":      "This replica already has group history. Use an empty directory to join.",
		"near.open":                      "Open nearby pairing (5 min)",
		"near.find":                      "Find nearby devices",
		"near.choose":                    "Select the ID shown on the administrator. Discovery alone does not grant access.",
		"near.empty":                     "No nearby devices. Open a window or use a private invitation.",
		"near.select":                    "Enter the matching number or press Enter to cancel. ",
		"near.window":                    "Window {0} · until {1}",
		"near.wait":                      "Choose this ID on the device you want to add.",
		"near.code":                      "Comparison code  {0}",
		"near.compare":                   "Compare both screens. Cancel if the codes differ.",
		"near.pending":                   "Waiting for approval on the administrator.",
		"near.approve":                   "Codes match · approve",
		"near.confirm":                   "Codes match on both screens? Approve pairing? [y/N] ",
		"near.approved":                  "Approved. Waiting for the device to join.",
		"near.cancel":                    "Cancel nearby pairing",
		"near.closed":                    "Nearby pairing closed.",
		"near.help":                      "↑/↓ select · enter request · esc cancel",
		"api.nearby_closed":              "Window closed or unreachable. Search again or use a private invitation.",
		"api.nearby_mismatch":            "Codes did not match. Window closed without pairing.",
		"api.nearby_busy":                "A request is already in progress. Refresh and check both devices.",
		"api.nearby_unavailable":         "Discovery unavailable. Try a private invitation.",
		"api.group_not_admin":            "Only the current administrator can invite, approve or remove devices.",

		"group.endFirst": "Data kept. Confirm ending this single-device group with tsdo devices end before removing data.",
		"list.inbox":     "Inbox",

		// CLI - generic
		"cli.err.priority":   "priority must be 0..3",
		"cli.err.titleEmpty": "title cannot be empty",
		"cli.err.nothing":    "nothing to update (use --title/--notes/--due/--priority/--list)",
		"cli.added":          "added {0}  {1}",
		"cli.updated":        "updated {0}  {1}",
		"cli.deleted":        "deleted {0}  {1}",
		"cli.restored":       "restored {0}  {1}",
		"cli.done":           "done",
		"cli.undone":         "undone",
		"cli.doneLine":       "{0} {1}  {2}",
		"cli.noTodos":        "(no todos)",
		"cli.noLists":        "(no lists)",
		"cli.createdList":    "created list {0}  {1}",
		"cli.renamed":        "renamed {0} -> {1}",
		"cli.deletedList":    "deleted list {0}",

		// CLI - status / info / doctor
		"cli.field.node":          "node",
		"cli.field.version":       "version",
		"cli.field.net":           "net",
		"cli.field.peers":         "peers",
		"cli.field.warnings":      "warnings",
		"cli.field.tz":            "tz",
		"cli.field.stateDir":      "state dir",
		"cli.field.binary":        "binary",
		"cli.field.state":         "state",
		"cli.field.ops":           "ops",
		"cli.field.logs":          "logs",
		"cli.field.hostname":      "hostname",
		"cli.field.local":         "local",
		"cli.field.sync":          "sync",
		"cli.peersOnline":         "{0} online / {1} known (interval {2})",
		"cli.peer.online":         "online",
		"cli.peer.offline":        "offline",
		"cli.server.running":      "running",
		"cli.server.notRunning":   "not running (starts automatically on first command)",
		"cli.server.stopped":      "server stopped",
		"cli.server.notRunningAt": "tsdo server is not running at {0}",

		// Local replica and lifecycle errors
		"cli.err.replica":          "Cannot verify the local replica. Check --state-dir and --local-port for a different server. Stop older servers with their original binary.",
		"cli.err.busy":             "State directory in use. Check the local port and wait for shutdown.",
		"cli.err.changed":          "Local server changed. Verify the directory and reopen the client.",
		"cli.err.start":            "Server did not start. Check the server log.",
		"cli.err.stopFailed":       "Shutdown failed. Check the server and retry.",
		"cli.err.stopTimeout":      "Server did not stop within {0}. Retry after it exits.",
		"cli.err.state":            "Cannot verify state.json. Data kept. Check the state directory and repair the file.",
		"cli.err.group":            "Cannot verify group records or replica proof. Keep this directory. Check the records or join from an empty directory.",
		"cli.err.removing":         "Removal already started. Check the directory before retrying.",
		"cli.uninstall.keepPrompt": "Stop tsdo at {0} and keep its data? [y/N] ",

		"cli.stateDir":     "state dir",
		"cli.stateMissing": "state.json: missing (server has not started yet)",
		"cli.opsSummary":   "total: {0} ops across {1} node(s)",
		"cli.seqGaps":      "SEQ GAPS:",
		"cli.warningsN":    "WARNINGS ({0}):",
		"cli.logOk":        "log ok",

		// CLI - sync / web / uninstall / update
		"cli.syncTriggered":         "sync requested",
		"cli.browser.fail":          "could not open browser: {0}",
		"cli.uninstall.prompt":      "Remove tsdo state at {0}? [y/N] ",
		"cli.uninstall.aborted":     "aborted",
		"cli.uninstall.removed":     "removed data: {0}",
		"cli.uninstall.kept":        "kept data: {0}",
		"cli.uninstall.binHint":     "delete the binary manually if you no longer need it: {0}",
		"cli.update.latest":         "latest:",
		"cli.update.asset":          "asset:",
		"cli.update.available":      "update available",
		"cli.update.upToDate":       "tsdo {0} is up to date",
		"cli.update.upToDateLatest": "tsdo {0} is up to date (latest {1})",
		"cli.update.updated":        "updated to {0}; the new version starts on your next command",

		// TUI
		"tui.status.loading":         "loading …",
		"tui.status.deleteCancelled": "delete cancelled",
		"tui.status.priority":        "priority P{0} …",
		"tui.status.sync":            "sync requested",
		"tui.conn.offline":           "○ offline",
		"tui.conn.live":              "● local",
		"tui.field.host":             "host:",
		"tui.field.peers":            "peers:",
		"tui.local":                  "local",
		"tui.help.browse":            "v devices · n origins · o history · j/k move · space done · a add · A new list · e edit · d del · 0-3 prio · h/l list · / filter · ctrl+r sync · q quit",
		"tui.prompt.add":             "new todo> ",
		"tui.prompt.addList":         "new list> ",
		"tui.prompt.edit":            "edit> ",
		"tui.prompt.filter":          "filter> ",
		"tui.prompt.delete":          "delete {0}? y/n",
		"tui.field.state":            "state:{0} host:{1}",
		"tui.empty.hint":             "press a to add a todo",
		"tui.nodes.title":            "Operation origins",
		"tui.nodes.subtitle":         "Latest operation per source",
		"tui.nodes.empty":            "(no ops yet)",
		"tui.origin.sync":            "Sync tunnel IP",
		"tui.origin.verify":          "Roster verification tunnel IP",
		"tui.origin.candidates":      "Public candidate addresses",
		"api.origin_request":         "Invalid history filter or page. Reopen operation origins.",
		"origin.platform":            "Platform",
		"origin.user":                "System user",
		"origin.account":             "Account",
		"origin.addresses":           "Addresses",
		"origin.hint":                "tsdo origins [id]  View each change and its source",
		"origin.older":               "For older changes, repeat with --before {0}",
		"origin.ambiguous":           "Several items match. Use a longer ID from tsdo origins.",
		"origin.missing":             "No history for that ID. Run tsdo origins to list changes.",
		"origin.list.create":         "Created list",
		"origin.list.update":         "Edited list",
		"origin.list.delete":         "Deleted list",
		"origin.todo.create":         "Created todo",
		"origin.todo.update":         "Edited todo",
		"origin.todo.delete":         "Deleted todo",
		"origin.todo.restore":        "Restored todo",
		"origin.all":                 "All changes",
		"origin.todo":                "Todo history",
		"origin.current":             "This device now",
		"origin.nodesHelp":           "↑↓ scroll · o all changes · Esc back",
		"origin.help":                "↑↓ scroll · ← newer · → older · r reload · Esc back",
		"origin.retry":               "Cannot read history. Press r to retry or Esc to return.",
	},
	LangZH: {
		"transfer.start":                 "转交管理权",
		"transfer.accept":                "接任",
		"transfer.cancel":                "取消转交",
		"transfer.decline":               "拒绝接任",
		"transfer.preparing":             "正在等待 {0} 接任。已暂停增删成员。",
		"transfer.offered":               "{0} 希望把管理权交给本机。",
		"transfer.released":              "已交出管理权，正在等待 {0} 的接任记录。请保留目录，重连后自动续办。",
		"transfer.accepted":              "已同意接任，重新连接 {0} 后自动续办。",
		"transfer.declined":              "已拒绝，正在等待 {0} 重连。",
		"transfer.confirm.start":         "确认把管理权转交给 {0}？将关闭配对、作废未用邀请并冻结增删。交出后本机不能自行收回管理权。 [y/N] ",
		"transfer.confirm.accept":        "确认接替 {0}？接任后只有本机可管理成员，双方继续同步。 [y/N] ",
		"transfer.confirm.cancel":        "确认取消向 {0} 转交管理权？旧邀请和请求仍然失效。 [y/N] ",
		"transfer.confirm.decline":       "确认拒绝 {0} 的转交请求？ [y/N] ",
		"transfer.usage":                 "使用 tsdo devices transfer <成员短号> 转交管理权。",
		"api.group_transfer_offline":     "未能核实对方在线。请让双方联网后重试。",
		"group.replace":                  "替换",
		"group.replaceUsage":             "签发私密替换邀请请用 tsdo devices replace <成员短号>。",
		"group.confirmReplace":           "确认签发替换 {0} 的邀请？兑换时旧身份失效，无需再次批准。[y/N] ",
		"group.replacementIssued":        "已签发替换 {0} 的邀请，请私下发送。",
		"api.group_replace_target":       "指定的旧身份已变化，或申请方并非原副本。请核对名单和原目录。",
		"near.replaceUsage":              "两屏核对码一致后，用 tsdo devices approve-replacement <成员短号> 批准替换。",
		"near.chooseMember":              "↑/↓ 选择旧成员 · b 替换",
		"near.confirmReplace":            "两屏核对码一致，确认批准替换并撤销旧身份 {0}？[y/N] ",
		"group.removeUsage":              "用法 tsdo devices remove <成员短号>。",
		"group.unconfirmed":              "无法连接，成员资格未确认。仍可离线编辑。",
		"group.noAck":                    "第 {0} 版移除尚未收到确认",
		"ack.title":                      "名单确认",
		"ack.event":                      "第 {1} 版移除 {0}",
		"ack.received":                   "已确认（第 {0} 版）",
		"ack.waiting":                    "尚未收到确认",
		"ack.none":                       "无需等待其他成员确认",
		"ack.hint":                       "尚未收到确认时，成员也可能已经执行了移除。",
		"tui.ack.help":                   "←/→ 切换移除记录 · ↑/↓ 选成员 · r 刷新 · esc 返回",
		"group.leave":                    "本机退组",
		"group.confirmLeave":             "确认在本机退出组 {0}？将停止全部联系，保留本地修改和历史。管理设备的名单不变。[y/N] ",
		"group.left":                     "已在本机退组，历史已保留。管理设备的名单不变。",
		"group.leaveAdmin":               "多人组须先转交管理权。若只剩本机，请用 tsdo devices end 结束组。",
		"group.removedAck":               "已核实移除，尚未确认收到历史回执。",
		"group.rejoin":                   "重新加入原组",
		"api.group_replace_required":     "旧身份仍在名单中。请管理设备明确替换，或先移除旧身份再发新邀请。",
		"api.group_wrong_group":          "此目录只能回到原组。请保留原目录，另用空目录加入其他组。",
		"api.group_replica_proof":        "无法核实原副本证明。请保留原目录，另用空目录加入。",
		"group.leftHelp":                 "已在本机退组。重新配对可用新身份回到原组。加入其他组请使用空目录。",
		"tui.devices.help":               "r 刷新 · esc 返回",
		"tui.devices.inviteHelp":         "↑/↓ 滚动邀请 · r 刷新 · esc 返回",
		"tui.devices.confirm":            "y 确认 · n 取消",
		"group.title":                    "添加设备",
		"group.independent":              "独立使用 · 仅本地编辑",
		"group.previous":                 "原组已结束。加入其他组请使用独立目录。",
		"group.create":                   "创建组并添加设备",
		"group.join":                     "加入已有组",
		"group.end":                      "结束组",
		"group.remove":                   "移除设备",
		"group.confirmRemove":            "移除成员 {0}？对方仍保留已收到的历史。[y/N] ",
		"group.removed":                  "设备已从本组移除。",
		"group.removedState":             "已被移除",
		"group.removedHelp":              "已停止组同步。仍可查看历史、离线编辑。",
		"group.removeTarget":             "请指定其他成员的唯一短号（至少 8 位）。",
		"group.confirm":                  "确认结束组 {0}？将保留本地待办和历史。[y/N] ",
		"group.cancelled":                "已取消，组未变更。",
		"group.created":                  "已创建组。",
		"group.ended":                    "组已结束，已保留本地待办和历史。",
		"group.roster":                   "组 {0} · 名单第 {1} 版",
		"group.admin":                    "本机 · 管理设备 · {0} 名成员 · {1}",
		"group.pairing":                  "核验双方成员身份后，Tailcat 会自动同步。",
		"group.sync":                     "Tailcat · {0}/{1} 台对端在线",
		"api.sync_paused":                "同步已暂停。可在设备页恢复。",
		"group.paused":                   "逐台暂停",
		"group.pausedAll":                "已全局暂停",
		"group.globalOnly":               "全局暂停",
		"group.pause":                    "暂停此设备",
		"group.resume":                   "恢复此设备",
		"group.pauseAll":                 "暂停全部",
		"group.resumeAll":                "解除全局暂停",
		"group.pauseSaved":               "已保存同步设置。",
		"group.pauseHeld":                "已保存。全局暂停仍生效。",
		"group.pauseHelp":                "暂停不影响名单更新，其他设备仍可转交修改。原目录重配后仍暂停，可手动恢复。",
		"group.pauseTarget":              "请指定 all 或其他成员的唯一短号（至少 8 位）。",
		"group.pauseUsage":               "用法 tsdo devices pause|resume <成员短号|all>。",
		"tui.devices.pauseHelp":          "↑/↓ 选设备 · p 暂停或恢复 · r 刷新 · esc 返回",
		"group.members":                  "当前成员",
		"group.label.admin":              "管理设备",
		"group.label.member":             "普通成员",
		"group.self":                     "本机",
		"group.disconnected":             "未连接",
		"group.conflict":                 "冲突",
		"group.missingHistory":           "待补齐交接记录",
		"group.handoffBlocked":           "交接冲突",
		"group.conflictKeep":             "来源冲突。请保留原目录。",
		"group.conflictJoin":             "另用空目录加入。",
		"tui.devices.scroll":             "↑/↓ 滚动 · r 刷新 · esc 返回",
		"group.waiting":                  "等待与对端核验身份，仍可本地编辑。",
		"group.usage":                    "请使用 tsdo devices [create|nearby|approve|approve-replacement|cancel-nearby|invite|replace|join|recover|cancel-join|cancel-invite|pause|resume|remove|transfer|accept-transfer|decline-transfer|cancel-transfer|leave|end]。邀请只能从标准输入粘贴，勿放入命令行参数。",
		"group.pending":                  "加入中断，请在兑换成功后 24 小时内取回结果。签发端不可达时，请管理设备核对成员 {0} 后再重配。",
		"group.ackPending":               "已加入，尚未确认收到结果。",
		"group.recover":                  "取回入组结果",
		"group.retryAck":                 "重试收件确认",
		"group.recovered":                "已取回入组结果。",
		"group.ackDone":                  "收件已确认或结果已清理。",
		"group.cancelJoin":               "放弃本次申请",
		"group.confirmCancelJoin":        "停止取回？对方可能仍登记了本机。[y/N] ",
		"group.joinCancelled":            "已停止取回，请联系管理设备核对登记。",
		"api.group_join_pending":         "加入中断，请执行 tsdo devices recover 取回结果。",
		"api.group_join_changed":         "没有匹配的待处理申请，请刷新后重试。",
		"api.group_result_gone":          "无可取回的结果。超过 24 小时请联系管理设备核对登记后再重配。",
		"api.group_result_proof":         "无法核实签发设备或本次申请，请核对原签发设备后重试。",
		"tui.devices.input":              "已输入 {0} 字符 · 回车提交 · esc 取消",
		"group.invited":                  "邀请已创建，请私下发送，不要写入日志。",
		"group.joined":                   "已入组，核验后自动同步。",
		"group.inviteCancelled":          "未使用的邀请已取消。",
		"group.inviteAction":             "创建邀请",
		"group.cancelInviteAction":       "取消邀请",
		"group.mergeWarning":             "双向合并全部清单、待办、删除记录、转交历史和机器信息，包括离组期间的修改。已交付的数据无法收回。",
		"group.invitePrompt":             "请从标准输入粘贴一次性邀请：\n",
		"group.inviteExpiry":             "过期时间 {0}",
		"group.role.admin":               "本机 · 管理设备 · {0} 名成员 · {1}",
		"group.role.member":              "本机 · 普通成员 · {0} 名成员 · {1}",
		"api.group_request":              "组请求无效，请重新打开设备管理。",
		"api.group_save":                 "无法确认变更结果，请检查存储并刷新组状态。",
		"api.group_exists":               "此副本已在组内。",
		"api.group_changed":              "组或成员已变更，请刷新并核对名单。",
		"api.group_confirm":              "请先确认本次组变更。",
		"api.sync_unavailable":           "暂无可同步的设备，请检查配对和网络。仍可本地编辑。",
		"api.source_conflict":            "来源冲突。请保留原目录，另用空目录加入。",
		"api.group_succession_pending":   "交接记录不完整，正在向组内设备补齐。核验通过后自动解除阻塞，保留原有暂停。",
		"api.group_succession_conflict":  "可信交接记录冲突，同步已停止。保留目录，手动重建组。",
		"api.group_invitation":           "邀请无效或无法兑换。",
		"api.group_invitation_used":      "邀请已经兑换过。",
		"api.group_invitation_expired":   "邀请已过期。",
		"api.group_invitation_cancelled": "邀请已取消。",
		"api.group_invitation_offline":   "无法连接签发设备或中继，请检查网络后重试。",
		"api.group_already_grouped":      "此副本已有组历史，请使用独立目录加入。",
		"near.open":                      "开启附近配对（5 分钟）",
		"near.find":                      "查找附近设备",
		"near.choose":                    "请选择管理设备上显示的临时编号。发现设备不代表已获授权。",
		"near.empty":                     "未发现附近设备。请先开窗，或改用私密邀请。",
		"near.select":                    "输入对应序号，直接回车取消。",
		"near.window":                    "窗口 {0} · 截至 {1}",
		"near.wait":                      "请在要加入的设备上选择这个编号。",
		"near.code":                      "核对码  {0}",
		"near.compare":                   "请对照两屏，核对码不一致请取消。",
		"near.pending":                   "等待管理设备批准。",
		"near.approve":                   "核对码一致，批准配对",
		"near.confirm":                   "两屏核对码一致，确认批准配对？[y/N] ",
		"near.approved":                  "已批准，等待对方完成加入。",
		"near.cancel":                    "取消附近配对",
		"near.closed":                    "附近配对已关闭。",
		"near.help":                      "↑/↓ 选择 · 回车申请 · esc 取消",
		"api.nearby_closed":              "窗口已关闭或无法连接。请重新查找，或改用私密邀请。",
		"api.nearby_mismatch":            "核对码不一致，已关窗，未配对。",
		"api.nearby_busy":                "已有申请正在办理。请刷新并核对两台设备。",
		"api.nearby_unavailable":         "附近发现不可用，请改用私密邀请。",
		"api.group_not_admin":            "只有现任管理设备可以签发邀请、批准配对或移除设备。",

		"group.endFirst": "已保留数据。请先运行 tsdo devices end，确认结束单设备组后再删除。",
		"list.inbox":     "收件箱",

		"cli.err.priority":   "优先级必须为 0..3",
		"cli.err.titleEmpty": "标题不能为空",
		"cli.err.nothing":    "没有可更新的内容（使用 --title/--notes/--due/--priority/--list）",
		"cli.added":          "已添加 {0}  {1}",
		"cli.updated":        "已更新 {0}  {1}",
		"cli.deleted":        "已删除 {0}  {1}",
		"cli.restored":       "已恢复 {0}  {1}",
		"cli.done":           "已完成",
		"cli.undone":         "已取消完成",
		"cli.doneLine":       "{0} {1}  {2}",
		"cli.noTodos":        "（暂无待办）",
		"cli.noLists":        "（暂无列表）",
		"cli.createdList":    "已创建列表 {0}  {1}",
		"cli.renamed":        "已重命名 {0} -> {1}",
		"cli.deletedList":    "已删除列表 {0}",

		"cli.field.node":          "节点",
		"cli.field.version":       "版本",
		"cli.field.net":           "网络",
		"cli.field.peers":         "对端",
		"cli.field.warnings":      "警告",
		"cli.field.tz":            "时区",
		"cli.field.stateDir":      "状态目录",
		"cli.field.binary":        "二进制",
		"cli.field.state":         "状态",
		"cli.field.ops":           "操作日志",
		"cli.field.logs":          "日志",
		"cli.field.hostname":      "主机名",
		"cli.field.local":         "本地",
		"cli.field.sync":          "同步",
		"cli.peersOnline":         "{0} 在线 / {1} 已知（间隔 {2}）",
		"cli.peer.online":         "在线",
		"cli.peer.offline":        "离线",
		"cli.server.running":      "运行中",
		"cli.server.notRunning":   "未运行（首次命令时自动启动）",
		"cli.server.stopped":      "服务已停止",
		"cli.server.notRunningAt": "tsdo 服务未在 {0} 运行",

		// Local replica and lifecycle errors
		"cli.err.replica":          "端口可能属于另一副本，无法核实本地副本。请检查 --state-dir 和 --local-port。旧版服务请用原程序停止。",
		"cli.err.busy":             "状态目录正在使用，请检查本机端口或等待服务停止。",
		"cli.err.changed":          "本机服务已更换，请核对目录并重新打开客户端。",
		"cli.err.start":            "服务未能启动，请检查服务日志。",
		"cli.err.stopFailed":       "停服失败，请检查服务状态并重试。",
		"cli.err.stopTimeout":      "服务未在 {0} 内停止，请等待退出后重试。",
		"cli.err.state":            "无法核实 state.json，已保留数据。请检查状态目录并修复文件。",
		"cli.err.group":            "无法核实组记录或原副本证明。请保留原目录，检查记录或另用空目录加入。",
		"cli.err.removing":         "删除已开始，请检查目录状态后再试。",
		"cli.uninstall.keepPrompt": "停止 {0} 的 tsdo 服务并保留数据？[y/N] ",

		"cli.stateDir":     "状态目录",
		"cli.stateMissing": "state.json：缺失（服务尚未启动）",
		"cli.opsSummary":   "总计：{1} 个节点共 {0} 条操作",
		"cli.seqGaps":      "序号缺口：",
		"cli.warningsN":    "警告（{0}）：",
		"cli.logOk":        "日志正常",

		"cli.syncTriggered":         "已请求同步",
		"cli.browser.fail":          "无法打开浏览器：{0}",
		"cli.uninstall.prompt":      "删除 {0} 的 tsdo 状态？[y/N] ",
		"cli.uninstall.aborted":     "已取消",
		"cli.uninstall.removed":     "已删除数据：{0}",
		"cli.uninstall.kept":        "已保留数据：{0}",
		"cli.uninstall.binHint":     "如不再需要，请手动删除二进制：{0}",
		"cli.update.latest":         "最新：",
		"cli.update.asset":          "资产：",
		"cli.update.available":      "有可用更新",
		"cli.update.upToDate":       "tsdo {0} 已是最新",
		"cli.update.upToDateLatest": "tsdo {0} 已是最新（最新 {1}）",
		"cli.update.updated":        "已更新到 {0}；新版本将在下次命令时生效",

		"tui.status.loading":         "加载中 …",
		"tui.status.deleteCancelled": "已取消删除",
		"tui.status.priority":        "优先级 P{0} …",
		"tui.status.sync":            "已请求同步",
		"tui.conn.offline":           "○ 离线",
		"tui.conn.live":              "● 本机已连接",
		"tui.field.host":             "主机:",
		"tui.field.peers":            "对端:",
		"tui.local":                  "本地",
		"tui.help.browse":            "v 添加设备 · n 来源 · o 历史 · j/k 移动 · space 完成 · a 添加 · A 新建列表 · e 编辑 · d 删除 · 0-3 优先级 · h/l 列表 · / 过滤 · ctrl+r 同步 · q 退出",
		"tui.prompt.add":             "新待办> ",
		"tui.prompt.addList":         "新列表> ",
		"tui.prompt.edit":            "编辑> ",
		"tui.prompt.filter":          "过滤> ",
		"tui.prompt.delete":          "删除 {0}？y/n",
		"tui.field.state":            "状态:{0} 主机:{1}",
		"tui.empty.hint":             "按 a 添加待办",
		"tui.nodes.title":            "操作来源",
		"tui.nodes.subtitle":         "每个来源最近的一条操作",
		"tui.nodes.empty":            "（暂无操作）",
		"tui.origin.sync":            "同步隧道 IP",
		"tui.origin.verify":          "名单验证隧道 IP",
		"tui.origin.candidates":      "公网候选地址",
		"api.origin_request":         "筛选条件或页码无效，请重新打开操作来源。",
		"origin.platform":            "平台",
		"origin.user":                "系统用户",
		"origin.account":             "旧账号",
		"origin.addresses":           "地址",
		"origin.hint":                "tsdo origins [id]  逐条查看操作来源",
		"origin.older":               "查看更早的操作，请在原命令后加 --before {0}",
		"origin.ambiguous":           "匹配到多项，请用 tsdo origins 查看更长的 ID。",
		"origin.missing":             "未找到该 ID 的历史，请用 tsdo origins 查看所有操作。",
		"origin.list.create":         "创建清单",
		"origin.list.update":         "修改清单",
		"origin.list.delete":         "删除清单",
		"origin.todo.create":         "创建待办",
		"origin.todo.update":         "修改待办",
		"origin.todo.delete":         "删除待办",
		"origin.todo.restore":        "恢复待办",
		"origin.all":                 "全部操作",
		"origin.todo":                "待办历史",
		"origin.current":             "本机当前信息",
		"origin.nodesHelp":           "↑↓ 滚动 · o 全部操作 · Esc 返回",
		"origin.help":                "↑↓ 滚动 · ← 较新 · → 更早 · r 刷新 · Esc 返回",
		"origin.retry":               "读取历史失败，按 r 重试或按 Esc 返回。",
	},
}
