package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// WorkloadIdentityProviderField describes what one trust-policy field means
// for a CI provider: the OIDC claim it is matched against, a human label and
// an example value. Empty for a provider that has no such field.
type WorkloadIdentityProviderField struct {
	Claim   string
	Label   string
	Example string
}

// WorkloadIdentityProvider is a CI provider this kurra server has registered,
// i.e. a value `provider_name` of a trust policy may take (enterprise: needs
// the workload_identity entitlement).
type WorkloadIdentityProvider struct {
	ID          string
	DisplayName string
	Issuer      string
	// IssuerIsPattern is true when Issuer is a pattern (for example one issuer
	// per tenant of the CI system) rather than a single URL.
	IssuerIsPattern bool
	// Audience is what every token must be requested with.
	Audience string
	// ImmutableIDs reports whether the provider's tokens carry immutable ids
	// a policy can bind to (repository_id / repository_owner_id).
	ImmutableIDs   bool
	ExampleSubject string
	Repository     WorkloadIdentityProviderField
	Ref            WorkloadIdentityProviderField
	Environment    WorkloadIdentityProviderField
}

// ListWorkloadIdentityProviders returns the CI providers tenantID's trust
// policies can name. The list is unpaged.
func (c *Client) ListWorkloadIdentityProviders(ctx context.Context, tenantID string) ([]WorkloadIdentityProvider, error) {
	resp, err := c.gen.GetApiV1TenantsTenantIdWorkloadIdentityProvidersWithResponse(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	var out []WorkloadIdentityProvider
	for _, p := range deref(resp.JSON200.Data) {
		out = append(out, WorkloadIdentityProvider{
			ID:              p.Id,
			DisplayName:     p.DisplayName,
			Issuer:          p.Issuer,
			IssuerIsPattern: p.IssuerIsPattern,
			Audience:        p.Audience,
			ImmutableIDs:    p.ImmutableIds,
			ExampleSubject:  p.ExampleSubject,
			Repository:      providerFieldFromGen(&p.Repository),
			Ref:             providerFieldFromGen(&p.Ref),
			Environment:     providerFieldFromGen(p.Environment),
		})
	}
	return out, nil
}

func providerFieldFromGen(f *gen.WorkloadIdentityProviderField) WorkloadIdentityProviderField {
	if f == nil {
		return WorkloadIdentityProviderField{}
	}
	return WorkloadIdentityProviderField{Claim: f.Claim, Label: f.Label, Example: f.Example}
}
