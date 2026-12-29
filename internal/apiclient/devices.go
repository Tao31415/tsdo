package apiclient

import (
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
		lines = append(lines, strings.Join([]string{
			MemberLabel(g, m.ID), i18n.T("group.label." + m.Role), i18n.T(state), n.Label(m.Node),
		}, " · "))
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
	for _, m := range g.Members {
		if m.ID == id {
			continue
		}
		for n < len(id) && strings.HasPrefix(m.ID, id[:n]) {
			n++
		}
	}
	return id[:n]
}

func PauseNotice(g group.Status, target string) string {
	if target != "all" && g.PausedAll {
		return i18n.T("group.pauseHeld")
	}
	return i18n.T("group.pauseSaved")
}
