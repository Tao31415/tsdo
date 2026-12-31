package apiclient

import (
	"net/http"

	"tsdo/internal/group"
	"tsdo/internal/i18n"
)

func (c *Client) OpenMigration(g group.Status) (group.Invitation, error) {
	var entry group.Invitation
	err := c.do(http.MethodPost, "/group/migration/open", map[string]any{"id": g.ID, "version": g.Version}, &entry)
	return entry, err
}

func (c *Client) ApplyMigration(g group.Status, input string) (group.Status, error) {
	var out group.Status
	err := c.do(http.MethodPost, "/group/migration/apply", map[string]any{
		"entry": input, "id": g.ID, "version": g.Version, "member_id": g.MemberID,
	}, &out)
	return out, err
}

func (c *Client) ChangeMigration(g group.Status, action string) (group.Status, error) {
	var out group.Status
	m := g.Migration
	if m == nil || action != "approve" && action != "confirm" && action != "cancel" {
		return out, group.ErrMigration
	}
	body := map[string]any{"id": m.ID, "request": m.Request}
	if action != "cancel" {
		body["confirm"] = true
		if m.Replace != "" {
			body["replace"] = m.Replace
		}
	}
	err := c.do(http.MethodPost, "/group/migration/"+action, body, &out)
	return out, err
}

func MigrationSelection(m *group.MigrationStatus) string {
	text := i18n.T("migration.selection", m.Source, m.Target, m.Member)
	if m.Replace != "" {
		text += "\n" + i18n.T("migration.target", m.Replace)
	}
	return text
}

func MigrationPrompt(m *group.MigrationStatus, approve bool) string {
	action := "confirm"
	if approve {
		action = "approve"
	}
	if m.Replace != "" {
		action = "retry"
		if approve {
			action = "replace"
		}
	}
	return MigrationSelection(m) + "\n" + i18n.T("migration.warning") + "\n" + i18n.T("migration.ask."+action)
}

func MigrationDeadline(m *group.MigrationStatus) string {
	key := "migration.verifyBy"
	if m.Approved {
		key = "migration.redeemBy"
	}
	return i18n.T(key, m.ExpiresAt.Local().Format("15:04:05"))
}
