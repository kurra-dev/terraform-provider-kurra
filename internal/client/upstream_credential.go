package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// UpstreamCredential mirrors kurra's upstreamcred.Credential wire type: a
// named, tenant-wide credential that any number of mirror registries
// reference (via their upstream_credential_id) to authenticate upstream.
// There is no Secret field: kurra never returns a credential's secret on
// any read path, including immediately after creation.
type UpstreamCredential struct {
	ID          string
	TenantID    string
	Name        string
	Description string
	Scheme      string
	Username    string
	// AllowedUpstreams are the upstream URL prefixes the credential may be sent to.
	AllowedUpstreams []string
	CreatedAt        string
	UpdatedAt        string
}

// CreateUpstreamCredentialInput carries Secret, which UpstreamCredential
// deliberately never does.
type CreateUpstreamCredentialInput struct {
	Name        string
	Description string
	Scheme      string
	Username    string
	Secret      string
	// AllowedUpstreams is required by kurra: 1 to 25 upstream URL prefixes.
	AllowedUpstreams []string
}

// UpdateUpstreamCredentialInput is a PATCH: nil leaves a field unchanged.
type UpdateUpstreamCredentialInput struct {
	Name             *string
	Description      *string
	Scheme           *string
	Username         *string
	Secret           *string
	AllowedUpstreams *[]string
}

func (c *Client) CreateUpstreamCredential(ctx context.Context, tenantID string, in CreateUpstreamCredentialInput) (*UpstreamCredential, error) {
	resp, err := c.gen.PostApiV1TenantsTenantIdUpstreamCredentialsWithResponse(ctx, tenantID, gen.CreateUpstreamCredentialRequest{
		Name:        in.Name,
		Description: optString(in.Description),
		Scheme:      in.Scheme,
		Username:    optString(in.Username),
		Secret:      in.Secret,

		AllowedUpstreams: in.AllowedUpstreams,
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusCreated || resp.JSON201 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return upstreamCredentialFromGen(resp.JSON201), nil
}

func (c *Client) GetUpstreamCredential(ctx context.Context, tenantID, credentialID string) (*UpstreamCredential, error) {
	resp, err := c.gen.GetApiV1TenantsTenantIdUpstreamCredentialsUpstreamCredentialIdWithResponse(ctx, tenantID, credentialID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return upstreamCredentialFromGen(resp.JSON200), nil
}

func (c *Client) UpdateUpstreamCredential(ctx context.Context, tenantID, credentialID string, in UpdateUpstreamCredentialInput) (*UpstreamCredential, error) {
	resp, err := c.gen.PatchApiV1TenantsTenantIdUpstreamCredentialsUpstreamCredentialIdWithResponse(ctx, tenantID, credentialID, gen.UpdateUpstreamCredentialRequest{
		Name:        in.Name,
		Description: in.Description,
		Scheme:      in.Scheme,
		Username:    in.Username,
		Secret:      in.Secret,

		AllowedUpstreams: in.AllowedUpstreams,
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return upstreamCredentialFromGen(resp.JSON200), nil
}

// DeleteUpstreamCredential deletes credentialID; kurra answers 409 while a
// registry still references it.
func (c *Client) DeleteUpstreamCredential(ctx context.Context, tenantID, credentialID string) error {
	resp, err := c.gen.DeleteApiV1TenantsTenantIdUpstreamCredentialsUpstreamCredentialIdWithResponse(ctx, tenantID, credentialID)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}

func upstreamCredentialFromGen(cr *gen.UpstreamCredential) *UpstreamCredential {
	return &UpstreamCredential{
		ID:          cr.Id,
		TenantID:    cr.TenantId,
		Name:        cr.Name,
		Description: deref(cr.Description),
		Scheme:      cr.Scheme,
		Username:    deref(cr.Username),

		AllowedUpstreams: cr.AllowedUpstreams,
		CreatedAt:        cr.CreatedAt,
		UpdatedAt:        cr.UpdatedAt,
	}
}
