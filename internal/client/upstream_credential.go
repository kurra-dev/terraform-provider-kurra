package client

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strconv"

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
	// UpstreamRateLimit caps the calls kurra makes with the credential, from
	// every mirror that uses it; nil is no cap of its own.
	UpstreamRateLimit *UpstreamRateLimit
	CreatedAt         string
	UpdatedAt         string
}

// UpstreamRateLimit is a token bucket: RequestsPerSecond sustained (fractions
// allowed, more than 0 and at most 10000) and Burst calls at once after a
// quiet spell (1 to 10000).
type UpstreamRateLimit struct {
	RequestsPerSecond float64
	Burst             int
}

// UpstreamRateLimitInput sets a rate limit. A nil Burst lets kurra default it
// to RequestsPerSecond rounded up.
type UpstreamRateLimitInput struct {
	RequestsPerSecond float64
	Burst             *int
}

func (in *UpstreamRateLimitInput) toGen() *gen.UpstreamRateLimitRequest {
	if in == nil {
		return nil
	}
	return &gen.UpstreamRateLimitRequest{RequestsPerSecond: float32(in.RequestsPerSecond), Burst: in.Burst}
}

// float32ToFloat64 widens kurra's float32 rate by its shortest decimal form,
// so 0.1 reads back as 0.1 rather than 0.10000000149011612.
func float32ToFloat64(f float32) float64 {
	v, _ := strconv.ParseFloat(strconv.FormatFloat(float64(f), 'g', -1, 32), 64)
	return v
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
	// UpstreamRateLimit is optional; nil sets no cap.
	UpstreamRateLimit *UpstreamRateLimitInput
}

// UpdateUpstreamCredentialInput is a PATCH: nil leaves a field unchanged.
type UpdateUpstreamCredentialInput struct {
	Name             *string
	Description      *string
	Scheme           *string
	Username         *string
	Secret           *string
	AllowedUpstreams *[]string
	// UpstreamRateLimit replaces the credential's rate limit. To remove it,
	// set ClearUpstreamRateLimit instead: kurra needs an explicit null.
	UpstreamRateLimit      *UpstreamRateLimitInput
	ClearUpstreamRateLimit bool
}

func (c *Client) CreateUpstreamCredential(ctx context.Context, tenantID string, in CreateUpstreamCredentialInput) (*UpstreamCredential, error) {
	resp, err := c.gen.PostApiV1TenantsTenantIdUpstreamCredentialsWithResponse(ctx, tenantID, gen.CreateUpstreamCredentialRequest{
		Name:        in.Name,
		Description: optString(in.Description),
		Scheme:      in.Scheme,
		Username:    optString(in.Username),
		Secret:      in.Secret,

		AllowedUpstreams:  in.AllowedUpstreams,
		UpstreamRateLimit: in.UpstreamRateLimit.toGen(),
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
	req := gen.UpdateUpstreamCredentialRequest{
		Name:        in.Name,
		Description: in.Description,
		Scheme:      in.Scheme,
		Username:    in.Username,
		Secret:      in.Secret,

		AllowedUpstreams:  in.AllowedUpstreams,
		UpstreamRateLimit: in.UpstreamRateLimit.toGen(),
	}
	// The generated request omits a nil rate limit, which kurra reads as
	// "unchanged"; removing it takes "upstream_rate_limit": null on the wire.
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	if in.ClearUpstreamRateLimit {
		var fields map[string]any
		if err := json.Unmarshal(body, &fields); err != nil {
			return nil, err
		}
		fields["upstream_rate_limit"] = nil
		if body, err = json.Marshal(fields); err != nil {
			return nil, err
		}
	}
	resp, err := c.gen.PatchApiV1TenantsTenantIdUpstreamCredentialsUpstreamCredentialIdWithBodyWithResponse(ctx, tenantID, credentialID,
		"application/json", bytes.NewReader(body))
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
	var limit *UpstreamRateLimit
	if cr.UpstreamRateLimit != nil {
		limit = &UpstreamRateLimit{
			RequestsPerSecond: float32ToFloat64(cr.UpstreamRateLimit.RequestsPerSecond),
			Burst:             cr.UpstreamRateLimit.Burst,
		}
	}
	return &UpstreamCredential{
		ID:          cr.Id,
		TenantID:    cr.TenantId,
		Name:        cr.Name,
		Description: deref(cr.Description),
		Scheme:      cr.Scheme,
		Username:    deref(cr.Username),

		AllowedUpstreams:  cr.AllowedUpstreams,
		UpstreamRateLimit: limit,
		CreatedAt:         cr.CreatedAt,
		UpdatedAt:         cr.UpdatedAt,
	}
}
