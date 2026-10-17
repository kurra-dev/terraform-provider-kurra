package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// WorkloadIdentityTrustPolicy mirrors kurra's workloadidentity trust
// policy wire type (enterprise: requires the workload_identity
// entitlement). A policy maps a CI workload's OIDC identity (provider +
// repository/ref/environment) to a service principal of one tenant plus the
// registry permissions and registry scope its minted tokens hold. Everything
// but the provider and tenant can be updated in place.
type WorkloadIdentityTrustPolicy struct {
	ID                 string
	OrganizationID     string
	Provider           string
	Repository         string
	Ref                string
	Environment        string
	RepositoryID       string
	RepositoryOwnerID  string
	TenantID           string
	ServicePrincipalID string
	Permissions        []string
	RegistryScope      string
	RegistryIDs        []string
	// ServicePrincipalDeleted is true once the principal is gone; the policy
	// then never matches and can only be deleted.
	ServicePrincipalDeleted bool
	CreatedBy               string
	CreatedAt               string
}

// WorkloadIdentityTrustPolicyInput is CreateWorkloadIdentityTrustPolicy's input.
type WorkloadIdentityTrustPolicyInput struct {
	Provider           string
	Repository         string
	Ref                string
	Environment        string
	RepositoryID       string
	RepositoryOwnerID  string
	TenantID           string
	ServicePrincipalID string
	Permissions        []string
	RegistryScope      string
	RegistryIDs        []string
}

func (c *Client) CreateWorkloadIdentityTrustPolicy(ctx context.Context, orgID string, in WorkloadIdentityTrustPolicyInput) (*WorkloadIdentityTrustPolicy, error) {
	scope := gen.GithubComKurraDevKurraInternalAuthRegistryScope(in.RegistryScope)
	req := gen.CreateWorkloadIdentityTrustPolicyRequest{
		Provider:           in.Provider,
		Repository:         in.Repository,
		Ref:                optString(in.Ref),
		Environment:        optString(in.Environment),
		TenantId:           in.TenantID,
		RepositoryId:       optString(in.RepositoryID),
		RepositoryOwnerId:  optString(in.RepositoryOwnerID),
		ServicePrincipalId: in.ServicePrincipalID,
		Permissions:        in.Permissions,
		RegistryScope:      scope,
	}
	if len(in.RegistryIDs) > 0 {
		req.RegistryIds = &in.RegistryIDs
	}
	resp, err := c.gen.PostApiV1OrganizationsOrgIdWorkloadIdentityTrustPoliciesWithResponse(ctx, orgID, req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusCreated || resp.JSON201 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return workloadIdentityTrustPolicyFromGen(resp.JSON201), nil
}

// GetWorkloadIdentityTrustPolicy finds policyID among orgID's trust
// policies. kurra has no single-item GET, so this pages through the list
// (newest first, keyset cursor) until it finds the policy.
func (c *Client) GetWorkloadIdentityTrustPolicy(ctx context.Context, orgID, policyID string) (*WorkloadIdentityTrustPolicy, error) {
	var cursor *string
	for {
		resp, err := c.gen.GetApiV1OrganizationsOrgIdWorkloadIdentityTrustPoliciesWithResponse(ctx, orgID,
			&gen.GetApiV1OrganizationsOrgIdWorkloadIdentityTrustPoliciesParams{Cursor: cursor, Limit: ptr(200)})
		if err != nil {
			return nil, err
		}
		if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
			return nil, parseError(resp.StatusCode(), resp.Body)
		}
		for _, p := range deref(resp.JSON200.Data) {
			if p.Id == policyID {
				return workloadIdentityTrustPolicyFromGen(&p), nil
			}
		}
		if resp.JSON200.Meta == nil || !resp.JSON200.Meta.HasMore || deref(resp.JSON200.Meta.NextCursor) == "" {
			break
		}
		cursor = resp.JSON200.Meta.NextCursor
	}
	return nil, &APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "workload identity trust policy not found"}
}

// WorkloadIdentityTrustPolicyUpdate is UpdateWorkloadIdentityTrustPolicy's
// input: everything but the provider and tenant, which cannot change. All
// fields are sent, so the policy ends up exactly as given. RepositoryID and
// RepositoryOwnerID are sent as-is: empty unbinds.
type WorkloadIdentityTrustPolicyUpdate struct {
	Repository         string
	Ref                string
	Environment        string
	RepositoryID       string
	RepositoryOwnerID  string
	ServicePrincipalID string
	Permissions        []string
	RegistryScope      string
	RegistryIDs        []string
}

// UpdateWorkloadIdentityTrustPolicy changes a policy in place. The caller's
// current tenant must be the policy's tenant (kurra checks
// service_principals:write there).
func (c *Client) UpdateWorkloadIdentityTrustPolicy(ctx context.Context, orgID, policyID string, in WorkloadIdentityTrustPolicyUpdate) (*WorkloadIdentityTrustPolicy, error) {
	scope := gen.GithubComKurraDevKurraInternalAuthRegistryScope(in.RegistryScope)
	ids := in.RegistryIDs
	if ids == nil {
		ids = []string{}
	}
	resp, err := c.gen.PatchApiV1OrganizationsOrgIdWorkloadIdentityTrustPoliciesPolicyIdWithResponse(ctx, orgID, policyID, gen.UpdateWorkloadIdentityTrustPolicyRequest{
		Repository:         ptr(in.Repository),
		Ref:                ptr(in.Ref),
		Environment:        ptr(in.Environment),
		RepositoryId:       ptr(in.RepositoryID),
		RepositoryOwnerId:  ptr(in.RepositoryOwnerID),
		ServicePrincipalId: ptr(in.ServicePrincipalID),
		Permissions:        &in.Permissions,
		RegistryScope:      &scope,
		RegistryIds:        &ids,
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return workloadIdentityTrustPolicyFromGen(resp.JSON200), nil
}

func (c *Client) DeleteWorkloadIdentityTrustPolicy(ctx context.Context, orgID, policyID string) error {
	resp, err := c.gen.DeleteApiV1OrganizationsOrgIdWorkloadIdentityTrustPoliciesPolicyIdWithResponse(ctx, orgID, policyID)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}

func workloadIdentityTrustPolicyFromGen(p *gen.WorkloadIdentityTrustPolicy) *WorkloadIdentityTrustPolicy {
	return &WorkloadIdentityTrustPolicy{
		ID:                      p.Id,
		OrganizationID:          p.OrganizationId,
		Provider:                p.Provider,
		Repository:              p.Repository,
		Ref:                     p.Ref,
		Environment:             p.Environment,
		TenantID:                p.TenantId,
		RepositoryID:            p.RepositoryId,
		RepositoryOwnerID:       p.RepositoryOwnerId,
		ServicePrincipalID:      p.ServicePrincipalId,
		Permissions:             p.Permissions,
		RegistryScope:           string(p.RegistryScope),
		RegistryIDs:             p.RegistryIds,
		ServicePrincipalDeleted: p.ServicePrincipalDeleted,
		CreatedBy:               p.CreatedBy,
		CreatedAt:               p.CreatedAt,
	}
}
