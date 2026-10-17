package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// Token mirrors kurra's auth.Token wire type. Plaintext is populated only
// by CreateToken's response. No read path (including GetToken below)
// can ever return it again; kurra never persists it after minting.
type Token struct {
	ID                 string
	TenantID           string
	Name               string
	Role               string
	Plaintext          string
	CreatedAt          string
	CreatedBy          string
	ExpiresAt          string
	ServicePrincipalID string
	Permissions        []string
	RegistryScope      string
	RegistryIDs        []string
}

// CreateTokenInput is CreateToken's input. Permissions is required (at least
// one) and each must be held by the caller; RegistryIDs restricts the token
// to those registries (empty: every registry of the tenant). At most one of
// ExpiresInDays and NeverExpires may be set; with neither, kurra applies its
// default lifetime.
type CreateTokenInput struct {
	Name          string
	Permissions   []string
	RegistryIDs   []string
	ExpiresInDays int
	NeverExpires  bool
}

// CreateToken mints a personal token attributed to the caller, in the
// caller's current tenant (POST /me/tokens; kurra no longer has a
// tenant-scoped token endpoint). No update/rotate endpoint: kurra_token
// forces replacement on every attribute.
func (c *Client) CreateToken(ctx context.Context, in CreateTokenInput) (*Token, error) {
	req := gen.CreateMyTokenRequest{Name: in.Name, Permissions: in.Permissions}
	if len(in.RegistryIDs) > 0 {
		req.RegistryIds = &in.RegistryIDs
	}
	if in.ExpiresInDays > 0 {
		req.ExpiresInDays = ptr(float32(in.ExpiresInDays))
	}
	if in.NeverExpires {
		req.NeverExpires = &in.NeverExpires
	}
	resp, err := c.gen.PostApiV1MeTokensWithResponse(ctx, req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusCreated || resp.JSON201 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return tokenFromGen(resp.JSON201), nil
}

// GetToken finds tokenID among the caller's own tokens (GET /me/tokens, which
// is unpaged and spans the caller's tenants; there is no single-item GET).
// The returned Token's Plaintext is always empty; see Token's doc.
func (c *Client) GetToken(ctx context.Context, tokenID string) (*Token, error) {
	resp, err := c.gen.GetApiV1MeTokensWithResponse(ctx)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	for _, t := range deref(resp.JSON200.Data) {
		if t.Id == tokenID {
			return myTokenFromGen(&t), nil
		}
	}
	return nil, &APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "token not found"}
}

// DeleteToken revokes one of the caller's own tokens.
func (c *Client) DeleteToken(ctx context.Context, tokenID string) error {
	resp, err := c.gen.DeleteApiV1MeTokensTokenIdWithResponse(ctx, tokenID)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}

func myTokenFromGen(t *gen.MyToken) *Token {
	tok := &Token{
		ID:                 t.Id,
		TenantID:           t.TenantId,
		Name:               t.Name,
		Role:               t.Role,
		CreatedAt:          t.CreatedAt,
		CreatedBy:          deref(t.CreatedBy),
		ExpiresAt:          deref(t.ExpiresAt),
		ServicePrincipalID: deref(t.ServicePrincipalId),
		Permissions:        t.Scope.Permissions,
		RegistryIDs:        t.Scope.RegistryIds,
		RegistryScope:      string(t.Scope.RegistryScope),
	}
	return tok
}

func tokenFromGen(t *gen.ApiToken) *Token {
	tok := &Token{
		ID:                 t.Id,
		TenantID:           t.TenantId,
		Name:               t.Name,
		Role:               t.Role,
		CreatedAt:          t.CreatedAt,
		CreatedBy:          deref(t.CreatedBy),
		Plaintext:          deref(t.Plaintext),
		ExpiresAt:          deref(t.ExpiresAt),
		ServicePrincipalID: deref(t.ServicePrincipalId),
		Permissions:        t.Scope.Permissions,
		RegistryIDs:        t.Scope.RegistryIds,
		RegistryScope:      string(t.Scope.RegistryScope),
	}
	return tok
}
