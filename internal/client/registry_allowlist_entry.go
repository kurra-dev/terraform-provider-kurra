package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// RegistryAllowlistEntry mirrors one entry of a mirror registry's IP
// allowlist (enterprise: the "advanced_rbac" entitlement gates
// enforcement, not CRUD). Keyed by (tenant_id, registry_id, cidr); kurra
// assigns no synthetic id, and delete takes the CIDR as a query parameter
// because a CIDR contains a literal "/".
type RegistryAllowlistEntry struct {
	TenantID   string
	RegistryID string
	CIDR       string
}

func (c *Client) CreateRegistryAllowlistEntry(ctx context.Context, tenantID, registryID, cidr string) (*RegistryAllowlistEntry, error) {
	resp, err := c.gen.PostApiV1TenantsTenantIdRegistriesRegistryIdAccessAllowlistWithResponse(ctx, tenantID, registryID, gen.AddUpstreamAllowlistEntryRequest{
		Cidr: cidr,
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusCreated || resp.JSON201 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return &RegistryAllowlistEntry{TenantID: tenantID, RegistryID: registryID, CIDR: resp.JSON201.Cidr}, nil
}

// GetRegistryAllowlistEntry finds cidr among the registry's allowlist
// entries; kurra has no single-item GET and the list is unpaginated.
func (c *Client) GetRegistryAllowlistEntry(ctx context.Context, tenantID, registryID, cidr string) (*RegistryAllowlistEntry, error) {
	resp, err := c.gen.GetApiV1TenantsTenantIdRegistriesRegistryIdAccessAllowlistWithResponse(ctx, tenantID, registryID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	for _, e := range deref(resp.JSON200.Data) {
		if e.Cidr == cidr {
			return &RegistryAllowlistEntry{TenantID: tenantID, RegistryID: registryID, CIDR: cidr}, nil
		}
	}
	return nil, &APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "registry allowlist entry not found"}
}

func (c *Client) DeleteRegistryAllowlistEntry(ctx context.Context, tenantID, registryID, cidr string) error {
	resp, err := c.gen.DeleteApiV1TenantsTenantIdRegistriesRegistryIdAccessAllowlistWithResponse(ctx, tenantID, registryID, &gen.DeleteApiV1TenantsTenantIdRegistriesRegistryIdAccessAllowlistParams{
		Cidr: cidr,
	})
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}
