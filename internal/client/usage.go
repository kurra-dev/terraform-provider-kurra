package client

import (
	"context"
	"net/http"
)

// UsageCounters is one ecosystem's request/cache/bytes counters for a
// tenant (GET /tenants/{tenant_id}/usage), which powers the console's Usage
// page.
type UsageCounters struct {
	Ecosystem       string
	RequestCount    int
	CacheHitCount   int
	BytesServed     int
	BytesRedirected int
}

// GetUsage returns tenantID's per-ecosystem usage counters. Unpaginated:
// kurra returns one row per ecosystem the tenant has ever served traffic
// for, in a single response.
func (c *Client) GetUsage(ctx context.Context, tenantID string) ([]UsageCounters, error) {
	resp, err := c.gen.GetApiV1TenantsTenantIdUsageWithResponse(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	var out []UsageCounters
	for _, u := range deref(resp.JSON200.Data) {
		out = append(out, UsageCounters{
			Ecosystem:       u.Ecosystem,
			RequestCount:    u.RequestCount,
			CacheHitCount:   u.CacheHitCount,
			BytesServed:     u.BytesServed,
			BytesRedirected: u.BytesRedirected,
		})
	}
	return out, nil
}
