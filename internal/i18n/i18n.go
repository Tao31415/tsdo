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
		"tui.devices.help":     "r refresh · esc back",
		"tui.devices.confirm":  "y confirm · n cancel",
		"group.title":          "Add device",
		"group.independent":    "Independent · local edits only",
		"group.previous":       "Previous group ended. Use a separate directory to join another group.",
		"group.create":         "Create group and add a device",
		"group.join":           "Join an existing group",
		"group.end":            "End group",
		"group.confirm":        "End group {0}? Local todos and history will be kept. [y/N] ",
		"group.cancelled":      "Cancelled. Group unchanged.",
		"group.created":        "Group created.",
		"group.ended":          "Group ended. Local todos and history kept.",
		"group.roster":         "Group {0} · roster v{1}",
		"group.admin":          "This device · Administrator · {0} member · {1}",
		"group.pairing":        "Pairing and sync are unavailable in this build.",
		"group.usage":          "Use tsdo devices [create|join|end]. Do not pass invitations as arguments.",
		"api.group_request":    "Invalid group request. Reopen device management.",
		"api.group_save":       "Could not confirm the change. Check storage and refresh the group.",
		"api.group_exists":     "This replica already belongs to a group.",
		"api.group_changed":    "No matching single-device group. Refresh and retry.",
		"api.group_confirm":    "Confirm before ending the group.",
		"api.sync_unavailable": "Sync is unavailable in this build. You can edit locally.",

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
		"cli.err.group":            "Group state cannot be verified. Data kept. Check the group records with a compatible version.",
		"cli.err.removing":         "Removal already started. Check the directory before retrying.",
		"cli.uninstall.keepPrompt": "Stop tsdo at {0} and keep its data? [y/N] ",

		"cli.stateDir":     "state dir",
		"cli.stateMissing": "state.json: missing (server has not started yet)",
		"cli.opsSummary":   "total: {0} ops across {1} node(s)",
		"cli.seqGaps":      "SEQ GAPS:",
		"cli.warningsN":    "WARNINGS ({0}):",
		"cli.logOk":        "log ok",

		// CLI - sync / web / uninstall / update
		"cli.syncTriggered":         "sync triggered",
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
		"tui.help.browse":            "v devices · j/k move · space done · a add · A new list · e edit · d del · 0-3 prio · h/l list · / filter · n nodes · ctrl+r sync · q quit",
		"tui.prompt.add":             "new todo> ",
		"tui.prompt.addList":         "new list> ",
		"tui.prompt.edit":            "edit> ",
		"tui.prompt.filter":          "filter> ",
		"tui.prompt.delete":          "delete {0}? y/n",
		"tui.field.state":            "state:{0} host:{1}",
		"tui.empty.hint":             "press a to add a todo",
		"tui.nodes.title":            "Operation origins",
		"tui.nodes.subtitle":         "from the local operation history",
		"tui.nodes.empty":            "(no ops yet)",
	},
	LangZH: {
		"tui.devices.help":     "r 刷新 · esc 返回",
		"tui.devices.confirm":  "y 确认 · n 取消",
		"group.title":          "添加设备",
		"group.independent":    "独立使用 · 仅本地编辑",
		"group.previous":       "原组已结束。加入其他组请使用独立目录。",
		"group.create":         "创建组并添加设备",
		"group.join":           "加入已有组",
		"group.end":            "结束组",
		"group.confirm":        "确认结束组 {0}？将保留本地待办和历史。[y/N] ",
		"group.cancelled":      "已取消，组未变更。",
		"group.created":        "已创建组。",
		"group.ended":          "组已结束，已保留本地待办和历史。",
		"group.roster":         "组 {0} · 名单第 {1} 版",
		"group.admin":          "本机 · 管理设备 · {0} 名成员 · {1}",
		"group.pairing":        "当前版本尚未开放配对和同步。",
		"group.usage":          "请使用 tsdo devices [create|join|end]，勿把邀请放入命令行参数。",
		"api.group_request":    "组请求无效，请重新打开设备管理。",
		"api.group_save":       "无法确认变更结果，请检查存储并刷新组状态。",
		"api.group_exists":     "此副本已在组内。",
		"api.group_changed":    "没有匹配的单设备组，请刷新并核对名单。",
		"api.group_confirm":    "请先确认结束该组。",
		"api.sync_unavailable": "当前版本尚未开放同步，可以继续本地编辑。",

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
		"cli.err.group":            "无法核实组状态，已保留数据。请用兼容版本检查组记录。",
		"cli.err.removing":         "删除已开始，请检查目录状态后再试。",
		"cli.uninstall.keepPrompt": "停止 {0} 的 tsdo 服务并保留数据？[y/N] ",

		"cli.stateDir":     "状态目录",
		"cli.stateMissing": "state.json：缺失（服务尚未启动）",
		"cli.opsSummary":   "总计：{1} 个节点共 {0} 条操作",
		"cli.seqGaps":      "序号缺口：",
		"cli.warningsN":    "警告（{0}）：",
		"cli.logOk":        "日志正常",

		"cli.syncTriggered":         "已触发同步",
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
		"tui.help.browse":            "v 添加设备 · j/k 移动 · space 完成 · a 添加 · A 新建列表 · e 编辑 · d 删除 · 0-3 优先级 · h/l 列表 · / 过滤 · n 节点 · ctrl+r 同步 · q 退出",
		"tui.prompt.add":             "新待办> ",
		"tui.prompt.addList":         "新列表> ",
		"tui.prompt.edit":            "编辑> ",
		"tui.prompt.filter":          "过滤> ",
		"tui.prompt.delete":          "删除 {0}？y/n",
		"tui.field.state":            "状态:{0} 主机:{1}",
		"tui.empty.hint":             "按 a 添加待办",
		"tui.nodes.title":            "操作来源",
		"tui.nodes.subtitle":         "来自本地操作历史的来源信息",
		"tui.nodes.empty":            "（暂无操作）",
	},
}
