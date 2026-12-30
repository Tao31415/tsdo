package apiclient

import (
	"net/http"

	"tsdo/internal/group"
	"tsdo/internal/i18n"
)

func (c *Client) BrowseNearby() ([]string, error) {
	var ids []string
	err := c.do(http.MethodPost, "/group/nearby/browse", struct{}{}, &ids)
	return ids, err
}

func (c *Client) nearby(path string, body any) (group.Status, error) {
	var g group.Status
	err := c.do(http.MethodPost, "/group/"+path, body, &g)
	return g, err
}

func (c *Client) OpenNearby(g group.Status) (group.Status, error) {
	return c.nearby("nearby/open", map[string]any{"id": g.ID, "version": g.Version})
}

func (c *Client) ApplyNearby(id string) (group.Status, error) {
	return c.nearby("nearby/apply", map[string]any{"id": id, "confirm": true})
}

func (c *Client) ApproveNearby(shown group.Nearby, code string) (group.Status, error) {
	return c.nearby("approve", map[string]any{"id": shown.ID, "request": shown.Request, "code": code, "confirm": true})
}

func (c *Client) ApproveReplacement(shown group.Nearby, code, target string) (group.Status, error) {
	return c.nearby("approve-replacement", map[string]any{
		"id": shown.ID, "request": shown.Request, "code": code, "target": target, "confirm": true,
	})
}

func (c *Client) CancelNearby(shown group.Nearby) (group.Status, error) {
	return c.nearby("nearby/cancel", map[string]string{"id": shown.ID, "request": shown.Request})
}

// NearbyFailure translates asynchronous errors reported after the
// application request returned. Never render network-provided details.
func NearbyFailure(g group.Status) string {
	if g.NearbyError == "" || g.PendingJoin != "" {
		return ""
	}
	if g.NearbyError == "group_unavailable" {
		return i18n.T("cli.err.group")
	}
	return i18n.T("api." + g.NearbyError)
}
