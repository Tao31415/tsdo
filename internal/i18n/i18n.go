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
		"list.inbox": "Inbox",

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
		"cli.field.login":         "login",
		"cli.field.warnings":      "warnings",
		"cli.field.tz":            "tz",
		"cli.field.stateDir":      "state dir",
		"cli.field.binary":        "binary",
		"cli.field.state":         "state",
		"cli.field.ops":           "ops",
		"cli.field.logs":          "logs",
		"cli.field.tsnet":         "tsnet",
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
		"cli.warn.stopFailed":     "warning: could not stop server: {0}",
		"cli.warn.stopTimeout":    "warning: server did not stop within {0}",
		"cli.err.stopTimeout":     "server did not stop within {0}",
		"cli.stateDir":            "state dir",
		"cli.stateMissing":        "state.json: missing (server has not started yet)",
		"cli.opsSummary":          "total: {0} ops across {1} node(s)",
		"cli.seqGaps":             "SEQ GAPS:",
		"cli.warningsN":           "WARNINGS ({0}):",
		"cli.logOk":               "log ok",

		// CLI - login / sync / web / uninstall / update
		"cli.syncTriggered":         "sync triggered",
		"cli.login.wait":            "waiting for tailscale login (ctrl+c to abort) …",
		"cli.login.state":           "tailscale state: {0}",
		"cli.login.open":            "\nTo log in, open this URL in a browser:\n  {0}\n",
		"cli.login.ok":              "logged in. node={0} hostname={1} ips={2}",
		"cli.login.aborted":         "login aborted",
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
		"tui.conn.live":              "● live",
		"tui.field.host":             "host:",
		"tui.field.peers":            "peers:",
		"tui.local":                  "local",
		"tui.help.browse":            "j/k move · space done · a add · A new list · e edit · d del · 0-3 prio · h/l list · / filter · n nodes · ctrl+r sync · q quit",
		"tui.prompt.add":             "new todo> ",
		"tui.prompt.addList":         "new list> ",
		"tui.prompt.edit":            "edit> ",
		"tui.prompt.filter":          "filter> ",
		"tui.prompt.delete":          "delete {0}? y/n",
		"tui.field.state":            "state:{0} host:{1}",
		"tui.empty.hint":             "press a to add a todo",
		"tui.nodes.title":            "known machines",
		"tui.nodes.subtitle":         "origin metadata from synced op log",
		"tui.nodes.empty":            "(no ops yet)",
	},
	LangZH: {
		"list.inbox": "收件箱",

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
		"cli.field.login":         "登录",
		"cli.field.warnings":      "警告",
		"cli.field.tz":            "时区",
		"cli.field.stateDir":      "状态目录",
		"cli.field.binary":        "二进制",
		"cli.field.state":         "状态",
		"cli.field.ops":           "操作日志",
		"cli.field.logs":          "日志",
		"cli.field.tsnet":         "tsnet",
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
		"cli.warn.stopFailed":     "警告：无法停止服务：{0}",
		"cli.warn.stopTimeout":    "警告：服务未在 {0} 内停止",
		"cli.err.stopTimeout":     "服务未在 {0} 内停止",
		"cli.stateDir":            "状态目录",
		"cli.stateMissing":        "state.json：缺失（服务尚未启动）",
		"cli.opsSummary":          "总计：{1} 个节点共 {0} 条操作",
		"cli.seqGaps":             "序号缺口：",
		"cli.warningsN":           "警告（{0}）：",
		"cli.logOk":               "日志正常",

		"cli.syncTriggered":         "已触发同步",
		"cli.login.wait":            "等待 Tailscale 登录（Ctrl+C 中止）…",
		"cli.login.state":           "Tailscale 状态：{0}",
		"cli.login.open":            "\n请在浏览器打开以下链接登录：\n  {0}\n",
		"cli.login.ok":              "已登录。节点={0} 主机名={1} IP={2}",
		"cli.login.aborted":         "登录已中止",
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
		"tui.conn.live":              "● 在线",
		"tui.field.host":             "主机:",
		"tui.field.peers":            "对端:",
		"tui.local":                  "本地",
		"tui.help.browse":            "j/k 移动 · space 完成 · a 添加 · A 新建列表 · e 编辑 · d 删除 · 0-3 优先级 · h/l 列表 · / 过滤 · n 节点 · ctrl+r 同步 · q 退出",
		"tui.prompt.add":             "新待办> ",
		"tui.prompt.addList":         "新列表> ",
		"tui.prompt.edit":            "编辑> ",
		"tui.prompt.filter":          "过滤> ",
		"tui.prompt.delete":          "删除 {0}？y/n",
		"tui.field.state":            "状态:{0} 主机:{1}",
		"tui.empty.hint":             "按 a 添加待办",
		"tui.nodes.title":            "已知机器",
		"tui.nodes.subtitle":         "来自同步操作日志的来源信息",
		"tui.nodes.empty":            "（暂无操作）",
	},
}
