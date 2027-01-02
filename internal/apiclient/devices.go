package apiclient

import (
	"fmt"
	"strings"

	"tsdo/internal/group"
	"tsdo/internal/i18n"
)

// A machine name is a hint from history. A member without any operations
// still has a signed node and membership ID, even if its name is unknown.
func (n Nodes) Label(node string) string {
	host := ""
	if node == n.Self.Node {
		host = n.Self.Hostname
	}
	if host == "" {
		for _, origin := range n.Nodes {
			if origin.Node == node {
				host = origin.Hostname
				break
			}
		}
	}
	return NodeInfo{Node: node, Hostname: host}.Label()
}

func (n NodeInfo) Label() string {
	if n.Hostname == "" {
		return terminalText(n.Node)
	}
	return terminalText(n.Node + " · " + n.Hostname)
}

func (s SyncStatus) HasConflict() bool {
	for _, p := range s.Peers {
		if p.LastErr == "source_conflict" {
			return true
		}
	}
	return false
}

// DelayLines displays the last verified incomplete ranges separately from
// contact status. A remote vector alone cannot establish a clock problem.
func (p PeerStatus) DelayLines() []string {
	var lines []string
	for _, d := range p.Delays {
		label := i18n.T("sync." + d.Direction)
		if d.Source != "" {
			label += fmt.Sprintf(" %s %d–%d", terminalText(d.Source), d.From, d.To)
		}
		lines = append(lines, label+" · "+i18n.T("sync."+d.Reason))
	}
	return lines
}

// MemberLines is shared by the terminal clients. Never infer membership or
// connectivity from a matching machine name or a forwarded operation.
func (s SyncStatus) MemberLines(g group.Status, n Nodes) []string {
	peers := make(map[string]PeerStatus, len(s.Peers))
	for _, p := range s.Peers {
		peers[p.MemberID] = p
	}
	lines := make([]string, 0, len(g.Members))
	for _, m := range g.Members {
		p := peers[m.ID]
		state := "group.disconnected"
		switch {
		case m.ID == g.MemberID:
			state = "group.self"
		case g.SuccessionConflict:
			state = "group.handoffBlocked"
		case m.SuccessionPending:
			state = "group.missingHistory"
		case m.Paused:
			state = "group.paused"
		case g.PausedAll:
			state = "group.globalOnly"
		case p.LastErr == "source_conflict":
			state = "group.conflict"
		case p.Online:
			state = "cli.peer.online"
		case p.LastOK != "":
			state = "cli.peer.offline"
		}
		parts := []string{MemberLabel(g, m.ID)}
		if m.Unconfirmed {
			parts = append(parts, i18n.T("group.noAck", g.LastRemoval))
		}
		parts = append(parts, i18n.T("group.label."+m.Role), i18n.T(state))
		if (g.SuccessionConflict || m.SuccessionPending) && m.Paused {
			parts = append(parts, i18n.T("group.paused"))
		}
		parts = append(parts, n.Label(m.Node))
		// Keep exactly one selectable row per member in the TUI.
		if len(p.Delays) > 0 && (p.Online || p.Delays[0].Reason == "metadata") {
			parts = append(parts, i18n.T("sync.pending"))
			parts = append(parts, p.DelayLines()...)
		}
		lines = append(lines, strings.Join(parts, " · "))
	}
	return lines
}

// SetPause sends the selected member ID or "all", never a display name.
func (c *Client) SetPause(shown group.Status, target string, paused bool) (group.Status, error) {
	var g group.Status
	err := c.do("POST", "/group/pause", map[string]any{"id": shown.ID, "version": shown.Version, "target": target, "paused": paused}, &g)
	return g, err
}

// Extend a short ID if two members share its prefix.
func MemberLabel(g group.Status, id string) string {
	n := min(8, len(id))
	compare := func(other string) {
		for other != id && n < len(id) && strings.HasPrefix(other, id[:n]) {
			n++
		}
	}
	for _, m := range g.Members {
		compare(m.ID)
	}
	for _, event := range g.Removals {
		compare(event.MemberID)
	}
	return id[:n]
}

func PauseNotice(g group.Status, target string) string {
	if target != "all" && g.PausedAll {
		return i18n.T("group.pauseHeld")
	}
	return i18n.T("group.pauseSaved")
}

func AckNotice(g group.Status) string {
	if g.State == group.Removed {
		return i18n.T("group.removedAck")
	}
	return i18n.T("group.ackPending")
}

// RemovalLines keeps receipt state independent of live contact and origin labels.
func RemovalLines(g group.Status, event group.RemovalProgress) (string, []string) {
	title := i18n.T("ack.event", MemberLabel(g, event.MemberID), event.Version)
	lines := make([]string, 0, len(event.Confirmations))
	for _, c := range event.Confirmations {
		status := i18n.T("ack.waiting")
		if c.Version != 0 {
			status = i18n.T("ack.received", c.Version)
		}
		lines = append(lines, MemberLabel(g, c.MemberID)+" · "+status)
	}
	if len(lines) == 0 {
		lines = append(lines, i18n.T("ack.none"))
	}
	return title, lines
}

func JoinLabel(g group.Status) string {
	if g.Left || g.State == group.Removed {
		return i18n.T("group.rejoin")
	}
	return i18n.T("group.join")
}
