package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// LicensePolicy mirrors kurra's licensecompliance.Policy wire type
// (enterprise: the "license_compliance" entitlement gates enforcement,
// not CRUD; fails open when unlicensed). One per tenant: a GET/PUT/DELETE
// singleton, same shape as kurra_tenant_settings/kurra_org_settings, but
// with a typed Mode/Expressions schema instead of a raw settings map.
type LicensePolicy struct {
	TenantID      string
	Mode          string
	Expressions   []string
	UnknownAction string // block or allow
	UpdatedBy     string
	UpdatedAt     string
}

// SetLicensePolicy upserts tenantID's license policy (kurra's PUT is
// idempotent, so this backs both Create and Update). unknownAction is what
// happens to a package whose license cannot be read: "block" or "allow".
func (c *Client) SetLicensePolicy(ctx context.Context, tenantID, mode, unknownAction string, expressions []string) (*LicensePolicy, error) {
	resp, err := c.gen.PutApiV1TenantsTenantIdLicensePolicyWithResponse(ctx, tenantID, gen.SetLicensePolicyRequest{
		Mode:          mode,
		Expressions:   expressions,
		UnknownAction: gen.SetLicensePolicyRequestUnknownAction(unknownAction),
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return licensePolicyFromGen(tenantID, resp.JSON200), nil
}

func (c *Client) GetLicensePolicy(ctx context.Context, tenantID string) (*LicensePolicy, error) {
	resp, err := c.gen.GetApiV1TenantsTenantIdLicensePolicyWithResponse(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return licensePolicyFromGen(tenantID, resp.JSON200), nil
}

func (c *Client) DeleteLicensePolicy(ctx context.Context, tenantID string) error {
	resp, err := c.gen.DeleteApiV1TenantsTenantIdLicensePolicyWithResponse(ctx, tenantID)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}

func licensePolicyFromGen(tenantID string, p *gen.LicensePolicy) *LicensePolicy {
	out := &LicensePolicy{
		TenantID:      tenantID,
		Mode:          p.Mode,
		UnknownAction: string(p.UnknownAction),
		UpdatedBy:     deref(p.UpdatedBy),
		UpdatedAt:     p.UpdatedAt,
	}
	out.Expressions = p.Expressions
	return out
}
