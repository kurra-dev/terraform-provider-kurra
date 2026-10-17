package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// OrgMembership mirrors kurra's orgrbac.Membership wire type (enterprise;
// requires an org owner. On a licensed org the check is real, on an
// unlicensed one any org member passes per kurra's requireOrgOwner).
// Keyed by (organization_id, user_id), with no synthetic id and no update
// endpoint (role change is remove + re-add).
type OrgMembership struct {
	OrganizationID string
	UserID         string
	Role           string
	CreatedAt      string
}

func (c *Client) CreateOrgMembership(ctx context.Context, orgID, userID, role string) (*OrgMembership, error) {
	resp, err := c.gen.PostApiV1OrganizationsOrgIdMembershipsWithResponse(ctx, orgID, gen.AddOrgMembershipRequest{
		UserId: userID,
		Role:   role,
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusCreated || resp.JSON201 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return orgMembershipFromGen(resp.JSON201), nil
}

// GetOrgMembership finds userID among orgID's memberships. kurra has no
// single-item GET for this resource (only POST/list-GET/DELETE), and the
// list is unpaginated (kurra's ListMemberships returns the whole set in
// one response, unlike upstreams/credentials/tokens/tenants elsewhere in
// this package), so this is a single call, not a cursor loop.
func (c *Client) GetOrgMembership(ctx context.Context, orgID, userID string) (*OrgMembership, error) {
	resp, err := c.gen.GetApiV1OrganizationsOrgIdMembershipsWithResponse(ctx, orgID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	for _, m := range deref(resp.JSON200.Data) {
		if m.UserId == userID {
			return orgMembershipFromGen(&m), nil
		}
	}
	return nil, &APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "org membership not found"}
}

func (c *Client) DeleteOrgMembership(ctx context.Context, orgID, userID string) error {
	resp, err := c.gen.DeleteApiV1OrganizationsOrgIdMembershipsUserIdWithResponse(ctx, orgID, userID)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}

func orgMembershipFromGen(m *gen.OrgMembership) *OrgMembership {
	return &OrgMembership{
		OrganizationID: m.OrganizationId,
		UserID:         m.UserId,
		Role:           string(m.Role),
		CreatedAt:      m.CreatedAt,
	}
}
