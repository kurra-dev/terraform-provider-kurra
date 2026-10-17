package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// SSOMappingRule maps one value of an identity-provider attribute (an OIDC
// claim or SAML attribute, such as groups) to a role in one tenant
// (enterprise, "sso" entitlement). A login that matches no rule gets the
// connection's default mapping, or is refused when it has none.
type SSOMappingRule struct {
	ID             string
	ConnectionID   string
	OrganizationID string
	Attribute      string
	Value          string
	Match          string
	TenantID       string
	Role           string
	CreatedAt      string
	CreatedBy      string
}

// CreateSSOMappingRule creates one rule. kurra's endpoint accepts several
// targets per request and stores a rule for each; this sends exactly one so
// that a rule is one Terraform resource.
func (c *Client) CreateSSOMappingRule(ctx context.Context, orgID, connectionID, attribute, value, match, tenantID, role string) (*SSOMappingRule, error) {
	resp, err := c.gen.PostApiV1OrganizationsOrgIdSsoConnectionsConnectionIdMappingRulesWithResponse(ctx, orgID, connectionID, gen.CreateSsoMappingRulesRequest{
		Attribute: attribute,
		Value:     value,
		Match:     optString(match),
		Targets:   []gen.SsoMappingTarget{{TenantId: tenantID, Role: role}},
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusCreated || resp.JSON201 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	if resp.JSON201.Data == nil || len(*resp.JSON201.Data) != 1 {
		return nil, &APIError{StatusCode: http.StatusCreated, Message: "kurra did not return exactly one rule for a one-target request"}
	}
	return ssoMappingRuleFromGen(&(*resp.JSON201.Data)[0]), nil
}

// GetSSOMappingRule finds ruleID among the connection's rules; kurra has no
// single-item GET and the list (at most 200) is unpaged.
func (c *Client) GetSSOMappingRule(ctx context.Context, orgID, connectionID, ruleID string) (*SSOMappingRule, error) {
	resp, err := c.gen.GetApiV1OrganizationsOrgIdSsoConnectionsConnectionIdMappingRulesWithResponse(ctx, orgID, connectionID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	if resp.JSON200.Data != nil {
		for _, r := range *resp.JSON200.Data {
			if r.Id == ruleID {
				return ssoMappingRuleFromGen(&r), nil
			}
		}
	}
	return nil, &APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "sso mapping rule not found"}
}

// DeleteSSOMappingRule removes a rule. Members it provisioned lose that access
// at their next sign-in.
func (c *Client) DeleteSSOMappingRule(ctx context.Context, orgID, connectionID, ruleID string) error {
	resp, err := c.gen.DeleteApiV1OrganizationsOrgIdSsoConnectionsConnectionIdMappingRulesRuleIdWithResponse(ctx, orgID, connectionID, ruleID)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}

func ssoMappingRuleFromGen(r *gen.SsoMappingRule) *SSOMappingRule {
	return &SSOMappingRule{
		ID:             r.Id,
		ConnectionID:   r.ConnectionId,
		OrganizationID: r.OrganizationId,
		Attribute:      r.Attribute,
		Value:          r.Value,
		Match:          r.Match,
		TenantID:       r.TenantId,
		Role:           r.Role,
		CreatedAt:      r.CreatedAt,
		CreatedBy:      deref(r.CreatedBy),
	}
}
