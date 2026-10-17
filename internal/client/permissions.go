package client

import (
	"context"
	"net/http"
)

// Permission is one RBAC permission key kurra's registry knows about
// (GET /api/v1/permissions), the same catalog kurra_role.permissions
// values are validated against server-side.
type Permission struct {
	Key         string
	Description string
}

// ListPermissions returns every permission kurra's RBAC registry knows
// about. Unpaginated, and identical for every caller (not tenant- or
// org-scoped).
func (c *Client) ListPermissions(ctx context.Context) ([]Permission, error) {
	resp, err := c.gen.GetApiV1PermissionsWithResponse(ctx)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	var out []Permission
	for _, p := range deref(resp.JSON200.Data) {
		out = append(out, Permission{Key: p.Key, Description: p.Description})
	}
	return out, nil
}
