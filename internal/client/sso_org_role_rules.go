package client

import (
	"context"
	"net/http"
)

// SSOOrgRoleRule maps an identity provider attribute value to an
// organization role. Only a connection from a self-hosted instance's
// config file has them.
type SSOOrgRoleRule struct {
	Attribute string
	Value     string
	OrgRole   string
}

// ListSSOOrgRoleRules returns connectionID's organization role rules,
// ordered by attribute, value, then role. A connection not managed by a
// config file answers an empty list.
func (c *Client) ListSSOOrgRoleRules(ctx context.Context, orgID, connectionID string) ([]SSOOrgRoleRule, error) {
	resp, err := c.gen.GetApiV1OrganizationsOrgIdSsoConnectionsConnectionIdOrgRoleRulesWithResponse(ctx, orgID, connectionID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	var out []SSOOrgRoleRule
	for _, r := range deref(resp.JSON200.Data) {
		out = append(out, SSOOrgRoleRule{Attribute: r.Attribute, Value: r.Value, OrgRole: string(r.OrgRole)})
	}
	return out, nil
}
