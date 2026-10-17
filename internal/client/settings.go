package client

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// GetOrgSettings returns orgID's own settings map (not merged with
// anything, since organizations have no parent to inherit from).
func (c *Client) GetOrgSettings(ctx context.Context, orgID string) (map[string]any, error) {
	resp, err := c.gen.GetApiV1OrganizationsOrgIdSettingsWithResponse(ctx, orgID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return *resp.JSON200, nil
}

// PutOrgSettings replaces orgID's settings map wholesale.
func (c *Client) PutOrgSettings(ctx context.Context, orgID string, settings map[string]any) error {
	resp, err := c.gen.PutApiV1OrganizationsOrgIdSettingsWithResponse(ctx, orgID, gen.SettingsRequest{
		Settings: settings,
	})
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}

// DeleteOrgSettings clears every org-level setting override. There is no
// DELETE /organizations/{org_id}/settings endpoint (confirmed: kurra's
// router only registers GET/PUT there), so an empty PUT is the closest
// equivalent kurra exposes, and is what kurra_org_settings' Delete uses.
func (c *Client) DeleteOrgSettings(ctx context.Context, orgID string) error {
	return c.PutOrgSettings(ctx, orgID, map[string]any{})
}

// GetTenantSettings returns tenantID's *effective* settings: org
// defaults merged with any tenant-level override (kurra's
// getTenantSettingsHandler calls tenancy.EffectiveSettings). PutTenantSettings,
// by contrast, sets only the tenant's own override map; GET and PUT are
// not symmetric unless GetTenantOwnSettings is used instead.
func (c *Client) GetTenantSettings(ctx context.Context, tenantID string) (map[string]any, error) {
	resp, err := c.gen.GetApiV1TenantsTenantIdSettingsWithResponse(ctx, tenantID, nil)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return *resp.JSON200, nil
}

// tenantSettingsWithOwn mirrors kurra's own tenantSettingsWithOwn
// envelope, the body shape GetTenantOwnSettings' `include=own` request
// gets back instead of the flat effective map.
type tenantSettingsWithOwn struct {
	Effective map[string]any `json:"effective"`
	Own       map[string]any `json:"own"`
}

// GetTenantOwnSettings returns tenantID's own, unmerged settings override
// map — exactly what PutTenantSettings replaces — using
// `GET .../settings?include=own`. Unlike GetTenantSettings' effective
// view, this never contains values inherited from the organization, so
// kurra_tenant_settings' Read can reconcile state against it directly
// instead of only projecting the keys it already tracks.
func (c *Client) GetTenantOwnSettings(ctx context.Context, tenantID string) (map[string]any, error) {
	resp, err := c.gen.GetApiV1TenantsTenantIdSettingsWithResponse(ctx, tenantID, &gen.GetApiV1TenantsTenantIdSettingsParams{
		Include: ptr("own"),
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}

	// JSON200 is typed as a flat map[string]interface{} (the default
	// response shape); re-marshal/unmarshal it into the {effective, own}
	// envelope include=own actually returns.
	raw, err := json.Marshal(*resp.JSON200)
	if err != nil {
		return nil, err
	}
	var body tenantSettingsWithOwn
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}
	if body.Own == nil {
		body.Own = map[string]any{}
	}
	return body.Own, nil
}

// PutTenantSettings replaces tenantID's own settings override map
// wholesale (not the merged view GetTenantSettings returns).
func (c *Client) PutTenantSettings(ctx context.Context, tenantID string, settings map[string]any) error {
	resp, err := c.gen.PutApiV1TenantsTenantIdSettingsWithResponse(ctx, tenantID, gen.SettingsRequest{
		Settings: settings,
	})
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}

// DeleteTenantSettings clears every tenant-level override, reverting the
// tenant to its organization's defaults. Same "no DELETE endpoint, PUT an
// empty map" reasoning as DeleteOrgSettings.
func (c *Client) DeleteTenantSettings(ctx context.Context, tenantID string) error {
	return c.PutTenantSettings(ctx, tenantID, map[string]any{})
}
