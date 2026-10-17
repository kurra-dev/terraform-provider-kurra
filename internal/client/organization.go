package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// Organization mirrors kurra's org.Organization wire type. CreatedAt is
// kept as the raw RFC 3339 string kurra returns (contributing/api.md's
// timestamp convention) rather than parsed to time.Time, matching the
// generated client's own field type.
type Organization struct {
	ID         string
	Name       string
	MaxTenants int
	CreatedAt  string
}

// GetOrganization fetches org_id's own record. There is deliberately no
// CreateOrganization: kurra has no POST /organizations endpoint;
// organization creation is bootstrap-only (server startup) or via the
// separate self-signup onboarding-token flow, never a plain admin-API
// call (confirmed against kurra's internal/api/router.go, which only
// registers GET/PUT/DELETE on /organizations/{org_id}). The
// kurra_organization Terraform resource is import-only for that reason.
func (c *Client) GetOrganization(ctx context.Context, orgID string) (*Organization, error) {
	resp, err := c.gen.GetApiV1OrganizationsOrgIdWithResponse(ctx, orgID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return organizationFromGen(resp.JSON200), nil
}

// UpdateOrganization renames org_id.
func (c *Client) UpdateOrganization(ctx context.Context, orgID, name string) (*Organization, error) {
	resp, err := c.gen.PutApiV1OrganizationsOrgIdWithResponse(ctx, orgID, gen.UpdateOrganizationRequest{
		Name: name,
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return organizationFromGen(resp.JSON200), nil
}

func organizationFromGen(o *gen.Organization) *Organization {
	return &Organization{
		ID:         o.Id,
		Name:       o.Name,
		MaxTenants: o.MaxTenants,
		CreatedAt:  o.CreatedAt,
	}
}
