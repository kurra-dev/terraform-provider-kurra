package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// SSOBinding grants a role in one tenant to the people whose identity-provider
// attribute (an OIDC claim or SAML attribute, such as groups) holds a given
// value (enterprise, "sso" entitlement). With Attribute and Value both empty it
// is the tenant's catch-all, applied when none of the tenant's explicit
// bindings match; a tenant with neither gives a non-matching sign-in no access.
type SSOBinding struct {
	ID           string
	ConnectionID string
	TenantID     string
	TenantName   string
	Attribute    string
	Value        string
	CatchAll     bool
	Role         string
	RoleID       string
	Position     int
	CreatedAt    string
	CreatedBy    string
	UpdatedAt    string
}

// CreateSSOBinding creates one binding. kurra's endpoint accepts several
// targets per request and stores a binding for each; this sends exactly one so
// that a binding is one Terraform resource. Empty attribute and value create
// the tenant's catch-all.
func (c *Client) CreateSSOBinding(ctx context.Context, orgID, connectionID, attribute, value, tenantID, role string) (*SSOBinding, error) {
	resp, err := c.gen.PostApiV1OrganizationsOrgIdSsoConnectionsConnectionIdBindingsWithResponse(ctx, orgID, connectionID, gen.CreateSsoBindingsRequest{
		Attribute: optString(attribute),
		Value:     optString(value),
		Targets:   []gen.SsoBindingTarget{{TenantId: tenantID, Role: role}},
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusCreated || resp.JSON201 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	if resp.JSON201.Data == nil || len(*resp.JSON201.Data) != 1 {
		return nil, &APIError{StatusCode: http.StatusCreated, Message: "kurra did not return exactly one binding for a one-target request"}
	}
	return ssoBindingFromGen(&(*resp.JSON201.Data)[0]), nil
}

// ListSSOBindings returns every binding of the connection (at most 200, so
// unpaged): by tenant name, then each tenant's explicit bindings by position,
// its catch-all last.
func (c *Client) ListSSOBindings(ctx context.Context, orgID, connectionID string) ([]SSOBinding, error) {
	resp, err := c.gen.GetApiV1OrganizationsOrgIdSsoConnectionsConnectionIdBindingsWithResponse(ctx, orgID, connectionID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	var out []SSOBinding
	for _, b := range deref(resp.JSON200.Data) {
		out = append(out, *ssoBindingFromGen(&b))
	}
	return out, nil
}

// GetSSOBinding finds bindingID among the connection's bindings; kurra has no
// single-item GET.
func (c *Client) GetSSOBinding(ctx context.Context, orgID, connectionID, bindingID string) (*SSOBinding, error) {
	all, err := c.ListSSOBindings(ctx, orgID, connectionID)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == bindingID {
			return &all[i], nil
		}
	}
	return nil, &APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "sso binding not found"}
}

// SetSSOBindingOrder orders tenantID's explicit bindings on the connection,
// first match first. bindingIDs must list each of them exactly once (kurra
// answers 422 otherwise); the catch-all always comes last and is not listed.
// It returns the tenant's bindings in their new order.
func (c *Client) SetSSOBindingOrder(ctx context.Context, orgID, connectionID, tenantID string, bindingIDs []string) ([]SSOBinding, error) {
	if bindingIDs == nil {
		bindingIDs = []string{}
	}
	resp, err := c.gen.PutApiV1OrganizationsOrgIdSsoConnectionsConnectionIdTenantsTenantIdBindingOrderWithResponse(ctx, orgID, connectionID, tenantID,
		gen.SsoBindingOrderRequest{BindingIds: bindingIDs})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	var out []SSOBinding
	for _, b := range deref(resp.JSON200.Data) {
		out = append(out, *ssoBindingFromGen(&b))
	}
	return out, nil
}

// UpdateSSOBinding changes a binding's attribute, value and/or role; a nil
// field keeps its value. The tenant cannot change. A new role moves the
// memberships the binding granted at once; a new attribute or value removes
// them until each person's next sign-in.
func (c *Client) UpdateSSOBinding(ctx context.Context, orgID, connectionID, bindingID string, attribute, value, role *string) (*SSOBinding, error) {
	resp, err := c.gen.PatchApiV1OrganizationsOrgIdSsoConnectionsConnectionIdBindingsBindingIdWithResponse(ctx, orgID, connectionID, bindingID, gen.UpdateSsoBindingRequest{
		Attribute: attribute,
		Value:     value,
		Role:      role,
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return ssoBindingFromGen(resp.JSON200), nil
}

// DeleteSSOBinding removes a binding. The memberships it granted are removed at
// once, except ones whose role was changed by hand or that another connection
// also grants.
func (c *Client) DeleteSSOBinding(ctx context.Context, orgID, connectionID, bindingID string) error {
	resp, err := c.gen.DeleteApiV1OrganizationsOrgIdSsoConnectionsConnectionIdBindingsBindingIdWithResponse(ctx, orgID, connectionID, bindingID)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}

func ssoBindingFromGen(b *gen.SsoBinding) *SSOBinding {
	return &SSOBinding{
		ID:           b.Id,
		ConnectionID: b.ConnectionId,
		TenantID:     b.Tenant.Id,
		TenantName:   b.Tenant.Name,
		Attribute:    b.Attribute,
		Value:        b.Value,
		CatchAll:     b.CatchAll,
		Role:         b.Role.Name,
		RoleID:       b.Role.Id,
		Position:     b.Position,
		CreatedAt:    b.CreatedAt,
		CreatedBy:    deref(b.CreatedBy),
		UpdatedAt:    b.UpdatedAt,
	}
}
