package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// Tenant mirrors kurra's tenancy.Tenant wire type.
type Tenant struct {
	ID             string
	OrganizationID string
	Name           string
	Slug           string
	MaxUpstreams   int
	CreatedAt      string
}

// CreateTenant creates a tenant under orgID. Create/Update/Delete all go
// through the organization-scoped /organizations/{org_id}/tenants/...
// path rather than kurra's tenant-scoped equivalents (a plain PUT
// /tenants/{tenant_id} exists for self-service rename, but is gated by a
// strict "token's own tenant == path tenant" check (see
// internal/api/rbac.go's SameAdminTenant in the kurra monorepo), so it
// can't be used by a provider token managing more than one tenant).
// Managing kurra_tenant resources therefore requires a token whose
// principal holds an organization role on orgID (sameOrg's check), not
// just tenant-admin on some other tenant.
//
// An empty slug lets kurra derive one from the name. grantCreator, when set,
// names a system role to add the caller to the new tenant with.
func (c *Client) CreateTenant(ctx context.Context, orgID, name, slug, grantCreator string) (*Tenant, error) {
	resp, err := c.gen.PostApiV1OrganizationsOrgIdTenantsWithResponse(ctx, orgID, gen.CreateTenantRequest{
		Name:         name,
		Slug:         optString(slug),
		GrantCreator: optString(grantCreator),
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusCreated || resp.JSON201 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	ct := resp.JSON201
	return &Tenant{
		ID: ct.Id, OrganizationID: ct.OrganizationId, Name: ct.Name, Slug: ct.Slug,
		MaxUpstreams: ct.MaxUpstreams, CreatedAt: ct.CreatedAt,
	}, nil
}

// GetTenant finds tenantID among orgID's tenants via the org-scoped list
// (kurra has no single-item GET /organizations/{org_id}/tenants/{tenant_id},
// only list, update, and delete are registered on that path), so this
// pages through the list and matches by id, same pattern as
// GetUpstream/GetCredential/GetToken elsewhere in this package).
//
// This deliberately does NOT use the tenant-scoped GET
// /tenants/{tenant_id}: that endpoint's SameAdminTenant check requires
// the caller's own token to belong to *that exact tenant*
// (internal/api/rbac.go, no org-level bypass), which fails for the most
// realistic caller of this resource: an org-admin token whose own
// tenant differs from the one it just created via CreateTenant's
// org-scoped path. Confirmed live: a bootstrap token scoped to tenant A
// creating tenant B via kurra_tenant, then refreshing, got a 403 "tenant
// mismatch" from the tenant-scoped GET before this fix.
func (c *Client) GetTenant(ctx context.Context, orgID, tenantID string) (*Tenant, error) {
	var cursor *string
	for {
		resp, err := c.gen.GetApiV1OrganizationsOrgIdTenantsWithResponse(ctx, orgID, &gen.GetApiV1OrganizationsOrgIdTenantsParams{Cursor: cursor})
		if err != nil {
			return nil, err
		}
		if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
			return nil, parseError(resp.StatusCode(), resp.Body)
		}
		if resp.JSON200.Data != nil {
			for _, t := range *resp.JSON200.Data {
				if t.Id == tenantID {
					return orgTenantFromGen(&t), nil
				}
			}
		}
		if resp.JSON200.Meta == nil || !resp.JSON200.Meta.HasMore || deref(resp.JSON200.Meta.NextCursor) == "" {
			break
		}
		cursor = resp.JSON200.Meta.NextCursor
	}
	return nil, &APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "tenant not found"}
}

// UpdateTenant renames tenantID within orgID. See CreateTenant's doc for
// why this goes through the org-scoped path.
func (c *Client) UpdateTenant(ctx context.Context, orgID, tenantID, name string) (*Tenant, error) {
	resp, err := c.gen.PutApiV1OrganizationsOrgIdTenantsTenantIdWithResponse(ctx, orgID, tenantID, gen.UpdateTenantRequest{
		Name: name,
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return tenantFromGen(resp.JSON200), nil
}

// DeleteTenant soft-deletes tenantID within orgID: kurra keeps its rows (it
// can be restored) and revokes its tokens and sessions at once. kurra refuses
// (409) to delete the tenant the caller is currently working in. See CreateTenant's doc for
// why this goes through the org-scoped path: there is no tenant-scoped
// delete at all (confirmed: kurra's router only registers
// orgs.DELETE("/tenants/:tenant_id"), nothing on tenants.DELETE("")).
func (c *Client) DeleteTenant(ctx context.Context, orgID, tenantID string) error {
	resp, err := c.gen.DeleteApiV1OrganizationsOrgIdTenantsTenantIdWithResponse(ctx, orgID, tenantID)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}

func orgTenantFromGen(t *gen.OrgTenant) *Tenant {
	return &Tenant{
		ID: t.Id, OrganizationID: t.OrganizationId, Name: t.Name, Slug: t.Slug,
		MaxUpstreams: t.MaxUpstreams, CreatedAt: t.CreatedAt,
	}
}

func tenantFromGen(t *gen.Tenant) *Tenant {
	return &Tenant{
		ID: t.Id, OrganizationID: t.OrganizationId, Name: t.Name, Slug: t.Slug,
		MaxUpstreams: t.MaxUpstreams, CreatedAt: t.CreatedAt,
	}
}
