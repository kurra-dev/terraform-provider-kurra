package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// ServicePrincipal mirrors kurra's tenant-owned machine identity. Its
// tokens belong to it rather than a person and are bounded by Role.
type ServicePrincipal struct {
	ID          string
	TenantID    string
	Name        string
	Description string
	Role        string
	Disabled    bool
	TokenCount  int
	CreatedBy   string
	CreatedAt   string
	UpdatedAt   string
}

// ServicePrincipalInput is Create/UpdateServicePrincipal's input. On update
// kurra only changes the fields sent, so the caller passes the full plan.
type ServicePrincipalInput struct {
	Name        string
	Description string
	Role        string
	Disabled    bool
}

// CreateServicePrincipal creates the principal. When in.Disabled is set and
// disabling it fails, it returns the (enabled) principal together with the
// error.
func (c *Client) CreateServicePrincipal(ctx context.Context, tenantID string, in ServicePrincipalInput) (*ServicePrincipal, error) {
	resp, err := c.gen.PostApiV1TenantsTenantIdServicePrincipalsWithResponse(ctx, tenantID, gen.CreateServicePrincipalRequest{
		Name:        in.Name,
		Description: &in.Description,
		Role:        in.Role,
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusCreated || resp.JSON201 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	sp := servicePrincipalFromGen(resp.JSON201)
	if in.Disabled {
		// kurra's create takes no `disabled`. If this follow-up fails the
		// principal already exists, so return it alongside the error and let
		// the caller record it rather than orphan it.
		disabled, err := c.UpdateServicePrincipal(ctx, tenantID, sp.ID, in)
		if err != nil {
			return sp, err
		}
		return disabled, nil
	}
	return sp, nil
}

func (c *Client) GetServicePrincipal(ctx context.Context, tenantID, id string) (*ServicePrincipal, error) {
	resp, err := c.gen.GetApiV1TenantsTenantIdServicePrincipalsServicePrincipalIdWithResponse(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return servicePrincipalFromGen(resp.JSON200), nil
}

func (c *Client) UpdateServicePrincipal(ctx context.Context, tenantID, id string, in ServicePrincipalInput) (*ServicePrincipal, error) {
	resp, err := c.gen.PatchApiV1TenantsTenantIdServicePrincipalsServicePrincipalIdWithResponse(ctx, tenantID, id, gen.UpdateServicePrincipalRequest{
		Name:        &in.Name,
		Description: &in.Description,
		Role:        &in.Role,
		Disabled:    &in.Disabled,
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return servicePrincipalFromGen(resp.JSON200), nil
}

// DeleteServicePrincipal removes the principal and revokes all its tokens.
func (c *Client) DeleteServicePrincipal(ctx context.Context, tenantID, id string) error {
	resp, err := c.gen.DeleteApiV1TenantsTenantIdServicePrincipalsServicePrincipalIdWithResponse(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}

// ServicePrincipalTokenInput is CreateServicePrincipalToken's input.
// RegistryScope is "all" or "selected" (with RegistryIDs); Permissions are
// registry permissions only.
type ServicePrincipalTokenInput struct {
	Name          string
	Permissions   []string
	RegistryScope string
	RegistryIDs   []string
	ExpiresInDays int
	NeverExpires  bool
}

func (c *Client) CreateServicePrincipalToken(ctx context.Context, tenantID, principalID string, in ServicePrincipalTokenInput) (*Token, error) {
	scope := gen.GithubComKurraDevKurraInternalAuthRegistryScope(in.RegistryScope)
	req := gen.CreateServicePrincipalTokenRequest{
		Name:          in.Name,
		Permissions:   in.Permissions,
		RegistryScope: scope,
	}
	if len(in.RegistryIDs) > 0 {
		req.RegistryIds = &in.RegistryIDs
	}
	if in.ExpiresInDays > 0 {
		req.ExpiresInDays = ptr(float32(in.ExpiresInDays))
	}
	if in.NeverExpires {
		req.NeverExpires = &in.NeverExpires
	}
	resp, err := c.gen.PostApiV1TenantsTenantIdServicePrincipalsServicePrincipalIdTokensWithResponse(ctx, tenantID, principalID, req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusCreated || resp.JSON201 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return tokenFromGen(resp.JSON201), nil
}

// GetServicePrincipalToken finds tokenID among the principal's tokens; kurra
// has no single-item GET. Plaintext is always empty.
func (c *Client) GetServicePrincipalToken(ctx context.Context, tenantID, principalID, tokenID string) (*Token, error) {
	var cursor *string
	for {
		resp, err := c.gen.GetApiV1TenantsTenantIdServicePrincipalsServicePrincipalIdTokensWithResponse(ctx, tenantID, principalID,
			&gen.GetApiV1TenantsTenantIdServicePrincipalsServicePrincipalIdTokensParams{Cursor: cursor})
		if err != nil {
			return nil, err
		}
		if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
			return nil, parseError(resp.StatusCode(), resp.Body)
		}
		if resp.JSON200.Data != nil {
			for _, t := range *resp.JSON200.Data {
				if t.Id == tokenID {
					return tokenFromGen(&t), nil
				}
			}
		}
		if resp.JSON200.Meta == nil || !resp.JSON200.Meta.HasMore || deref(resp.JSON200.Meta.NextCursor) == "" {
			break
		}
		cursor = resp.JSON200.Meta.NextCursor
	}
	return nil, &APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "service principal token not found"}
}

func (c *Client) DeleteServicePrincipalToken(ctx context.Context, tenantID, principalID, tokenID string) error {
	resp, err := c.gen.DeleteApiV1TenantsTenantIdServicePrincipalsServicePrincipalIdTokensTokenIdWithResponse(ctx, tenantID, principalID, tokenID)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}

func servicePrincipalFromGen(p *gen.ServicePrincipal) *ServicePrincipal {
	sp := &ServicePrincipal{
		ID:          p.Id,
		TenantID:    p.TenantId,
		Name:        p.Name,
		Description: p.Description,
		Role:        p.Role,
		Disabled:    p.Disabled,
		TokenCount:  p.TokenCount,
		CreatedBy:   deref(p.CreatedBy),
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
	}
	return sp
}
