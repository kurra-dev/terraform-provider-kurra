package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// Role mirrors kurra's customroles.roleResponse wire type (enterprise;
// requires the custom_roles entitlement). Unlike every other enterprise
// resource, this one has a real single-item GET and a real PUT, the
// only resource in the whole provider with full CRUD against the raw API.
type Role struct {
	ID          string
	TenantID    string
	Name        string
	Description string
	IsSystem    bool
	Permissions []string
	CreatedAt   string
	UpdatedAt   string
	MemberCount int
	TokenCount  int
}

// RoleInput is Create/UpdateRole's input.
type RoleInput struct {
	Name        string
	Description string
	Permissions []string
}

func (c *Client) CreateRole(ctx context.Context, tenantID string, in RoleInput) (*Role, error) {
	resp, err := c.gen.PostApiV1TenantsTenantIdRolesWithResponse(ctx, tenantID, gen.CustomRoleRequest{
		Name:        in.Name,
		Description: &in.Description,
		Permissions: in.Permissions,
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusCreated || resp.JSON201 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return roleFromGen(resp.JSON201), nil
}

func (c *Client) GetRole(ctx context.Context, tenantID, roleID string) (*Role, error) {
	resp, err := c.gen.GetApiV1TenantsTenantIdRolesRoleIdWithResponse(ctx, tenantID, roleID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return roleFromGen(resp.JSON200), nil
}

// UpdateRole fully replaces roleID's permission set. kurra's PUT is a
// full replace, not a merge; omitted permissions are removed.
func (c *Client) UpdateRole(ctx context.Context, tenantID, roleID string, in RoleInput) (*Role, error) {
	resp, err := c.gen.PutApiV1TenantsTenantIdRolesRoleIdWithResponse(ctx, tenantID, roleID, gen.CustomRoleRequest{
		Name:        in.Name,
		Description: &in.Description,
		Permissions: in.Permissions,
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return roleFromGen(resp.JSON200), nil
}

func (c *Client) DeleteRole(ctx context.Context, tenantID, roleID string) error {
	resp, err := c.gen.DeleteApiV1TenantsTenantIdRolesRoleIdWithResponse(ctx, tenantID, roleID)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}

func roleFromGen(r *gen.CustomRole) *Role {
	return &Role{
		ID:          r.Id,
		TenantID:    deref(r.TenantId),
		Name:        r.Name,
		Description: deref(r.Description),
		IsSystem:    r.IsSystem,
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
		MemberCount: deref(r.MemberCount),
		TokenCount:  deref(r.TokenCount),
		Permissions: r.Permissions,
	}
}
