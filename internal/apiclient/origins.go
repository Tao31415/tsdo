package apiclient

import (
	"strings"
	"time"
	"unicode"

	"tsdo/internal/i18n"
	"tsdo/internal/model"
)

// Terminal displays must not interpret control sequences in relayed metadata.
// Keep the original values intact in the log and on the wire.
func terminalText(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, value)
}

// LastWriter uses the name at the time of the edit, even when the very
// same node has subsequently been renamed or upgraded.
func (n Nodes) LastWriter(target string) string {
	node := n.Targets[target]
	if node == "" {
		return ""
	}
	if host, ok := n.TargetHosts[target]; ok {
		return NodeInfo{Node: node, Hostname: host}.Label()
	}
	return n.Label(node)
}

func (n NodeInfo) Details() []string {
	var lines []string
	add := func(key, value string) {
		if value = terminalText(value); value != "" {
			lines = append(lines, i18n.T(key)+"  "+value)
		}
	}
	add("origin.platform", n.Platform)
	add("origin.user", n.Username)
	add("origin.account", n.Account)
	add("origin.addresses", strings.Join(n.IPs, ", "))
	add("tui.origin.sync", n.SyncIP)
	add("tui.origin.verify", n.VerifyIP)
	add("tui.origin.candidates", strings.Join(n.Candidates, ", "))
	return lines
}

// OriginLines is shared by the two terminal clients.
func OriginLines(e model.OriginEntry) []string {
	n := NodeInfo(e.NodeInfo)
	stamp := time.UnixMilli(e.Wall).Local().Format("2006-01-02 15:04:05 MST")
	action := i18n.T("origin." + string(e.Kind))
	return append([]string{
		stamp + " · " + terminalText(action),
		terminalText(e.ID) + " → " + terminalText(e.Target),
		n.Label(),
	}, n.Details()...)
}
