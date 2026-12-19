package client

import (
	"context"
	"net/http"
)

// RegistryHostnameChallenge is the TXT record that shows a custom registry
// hostname is claimed by the tenant
// (GET /tenants/{tenant_id}/registry-hostnames/challenge).
type RegistryHostnameChallenge struct {
	RecordLabel string
	RecordValue string
}

func (c *Client) GetRegistryHostnameChallenge(ctx context.Context, tenantID string) (*RegistryHostnameChallenge, error) {
	resp, err := c.gen.GetApiV1TenantsTenantIdRegistryHostnamesChallengeWithResponse(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return &RegistryHostnameChallenge{RecordLabel: resp.JSON200.RecordLabel, RecordValue: resp.JSON200.RecordValue}, nil
}
