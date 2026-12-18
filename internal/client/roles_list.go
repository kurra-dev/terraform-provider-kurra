package client

import (
	"context"
	"net/http"
)

// OrgRoleDefinition is one built-in organization role and the permissions
// it grants.
type OrgRoleDefinition struct {
	Role        string
	Permissions []string
	// Licensed is false for a role that needs the advanced RBAC
	// entitlement this organization lacks.
	Licensed bool
}

// ListOrgRoles returns orgID's built-in organization roles. The list is
// unpaged.
func (c *Client) ListOrgRoles(ctx context.Context, orgID string) ([]OrgRoleDefinition, error) {
	resp, err := c.gen.GetApiV1OrganizationsOrgIdRolesWithResponse(ctx, orgID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	var out []OrgRoleDefinition
	for _, r := range deref(resp.JSON200.Data) {
		out = append(out, OrgRoleDefinition{Role: string(r.Role), Permissions: r.Permissions, Licensed: r.Licensed})
	}
	return out, nil
}

// ListOrgTenantRoles returns every system role plus tenantID's own custom
// roles, through the organization route: it works with an org-level token
// from any tenant of orgID, or none. The list is unpaged.
func (c *Client) ListOrgTenantRoles(ctx context.Context, orgID, tenantID string) ([]Role, error) {
	resp, err := c.gen.GetApiV1OrganizationsOrgIdTenantsTenantIdRolesWithResponse(ctx, orgID, tenantID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	var out []Role
	for _, r := range deref(resp.JSON200.Data) {
		out = append(out, *roleFromGen(&r))
	}
	return out, nil
}
