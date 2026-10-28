package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// Entitlements mirrors kurra's per-organization enterprise feature-flag
// set (GET /organizations/{org_id}/entitlements), the license-gated
// capability catalog this provider's other enterprise resources depend
// on (e.g. kurra_role needs CustomRoles, kurra_sso_connection needs SSO).
type Entitlements struct {
	AdvancedRBAC         bool
	AdvisoryBlock        bool
	ArtifactGovernance   bool
	AuditExport          bool
	CustomRoles          bool
	DistributedRuntime   bool
	Edition              string // oss, enterprise or saas
	MaxHostedRegistries  int
	MaxMirrors           int
	MaxRegistryHostnames int
	MaxTenants           int
	MinimumAge           bool
	RegistrySignatures   bool
	SBOM                 bool
	SLSAProvenance       bool
	SSO                  bool
	TyposquatDetection   bool
	WorkloadIdentity     bool
}

func (c *Client) GetEntitlements(ctx context.Context, orgID string) (*Entitlements, error) {
	resp, err := c.gen.GetApiV1OrganizationsOrgIdEntitlementsWithResponse(ctx, orgID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return entitlementsFromGen(resp.JSON200), nil
}

func entitlementsFromGen(e *gen.Entitlements) *Entitlements {
	out := &Entitlements{
		AdvancedRBAC:         e.AdvancedRbac,
		AdvisoryBlock:        e.AdvisoryBlock,
		ArtifactGovernance:   e.ArtifactGovernance,
		AuditExport:          e.AuditExport,
		CustomRoles:          e.CustomRoles,
		DistributedRuntime:   e.DistributedRuntime,
		MaxHostedRegistries:  e.MaxHostedRegistries,
		MaxMirrors:           e.MaxMirrors,
		MaxRegistryHostnames: e.MaxRegistryHostnames,
		MaxTenants:           e.MaxTenants,
		MinimumAge:           e.MinimumAge,
		RegistrySignatures:   e.RegistrySignatures,
		SBOM:                 e.Sbom,
		SLSAProvenance:       e.SlsaProvenance,
		SSO:                  e.Sso,
		TyposquatDetection:   e.TyposquatDetection,
		WorkloadIdentity:     e.WorkloadIdentity,
		Edition:              string(e.Edition),
	}
	return out
}
