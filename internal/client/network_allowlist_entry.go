package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// NetworkAllowlistEntry mirrors kurra's netallowlist.entryResponse wire
// type (enterprise: the "private_network_allowlist" entitlement gates
// enforcement, not CRUD; entries can be managed on an unlicensed org, they
// just won't be honored). Prefix is a CIDR or hostname pattern that
// otherwise would be rejected as a private/loopback/link-local upstream
// target; see this resource's schema description.
type NetworkAllowlistEntry struct {
	ID             string
	OrganizationID string
	Prefix         string
	Description    string
	CreatedBy      string
	CreatedAt      string
}

func (c *Client) CreateNetworkAllowlistEntry(ctx context.Context, orgID, prefix, description string) (*NetworkAllowlistEntry, error) {
	resp, err := c.gen.PostApiV1OrganizationsOrgIdNetworkAllowlistWithResponse(ctx, orgID, gen.CreateNetworkAllowlistEntryRequest{
		Prefix:      prefix,
		Description: &description,
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusCreated || resp.JSON201 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return networkAllowlistEntryFromGen(resp.JSON201), nil
}

// GetNetworkAllowlistEntry finds entryID among orgID's allowlist entries.
// kurra has no single-item GET; the list is unpaginated.
func (c *Client) GetNetworkAllowlistEntry(ctx context.Context, orgID, entryID string) (*NetworkAllowlistEntry, error) {
	resp, err := c.gen.GetApiV1OrganizationsOrgIdNetworkAllowlistWithResponse(ctx, orgID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	for _, e := range resp.JSON200.Data {
		if e.Id == entryID {
			return networkAllowlistEntryFromGen(&e), nil
		}
	}
	return nil, &APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "network allowlist entry not found"}
}

func (c *Client) DeleteNetworkAllowlistEntry(ctx context.Context, orgID, entryID string) error {
	resp, err := c.gen.DeleteApiV1OrganizationsOrgIdNetworkAllowlistEntryIdWithResponse(ctx, orgID, entryID)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}

func networkAllowlistEntryFromGen(e *gen.NetworkAllowlistEntry) *NetworkAllowlistEntry {
	return &NetworkAllowlistEntry{
		ID:             e.Id,
		OrganizationID: e.OrganizationId,
		Prefix:         e.Prefix,
		Description:    e.Description,
		CreatedBy:      e.CreatedBy,
		CreatedAt:      e.CreatedAt,
	}
}
