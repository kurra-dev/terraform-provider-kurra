package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// SSOConnection mirrors kurra's sso connection wire type (enterprise: the
// "sso" entitlement gates every operation on a connection). No client secret
// field: kurra never returns it on any read path (HasClientSecret says
// whether one is stored), same write-only posture as
// kurra_upstream_credential's secret.
type SSOConnection struct {
	ID              string
	OrganizationID  string
	Name            string
	Protocol        string
	Enabled         bool
	Status          string // active, or disabled
	DefaultTenantID string
	DefaultRole     string
	OIDCIssuer      string
	OIDCClientID    string
	OIDCScopes      []string
	HasClientSecret bool
	SAMLIdPSSOURL   string
	SAMLIdPEntityID string
	SAMLIdPCertPEM  string
	SAMLSPEntityID  string
	// SAMLIdPCertExpiresAt is the identity provider certificate's expiry.
	SAMLIdPCertExpiresAt string
	// LoginURL, CallbackURL (oidc), ACSURL and MetadataURL (saml) are the
	// values the administrator enters at the identity provider.
	LoginURL    string
	CallbackURL string
	ACSURL      string
	MetadataURL string
	CreatedAt   string
	UpdatedAt   string
}

// SSOConnectionInput is the writable part of a connection, shared by create
// and update. On update kurra only changes the fields sent, so the caller
// sends the full planned set; empty DefaultTenantID and DefaultRole together
// remove the default mapping. The client secret is separate: it is write-only
// (see CreateSSOConnection and RotateSSOClientSecret).
type SSOConnectionInput struct {
	Name               string
	Enabled            bool
	DefaultTenantID    string
	DefaultRole        string
	OIDCIssuer         string
	OIDCClientID       string
	OIDCScopes         []string
	SAMLIdPSSOURL      string
	SAMLIdPEntityID    string
	SAMLIdPCertPEM     string
	SAMLIdPMetadataXML string
	SAMLSPEntityID     string
}

// CreateSSOConnection creates an SSO connection under orgID. protocol is oidc
// or saml and cannot change afterwards. oidcClientSecret is required for oidc.
func (c *Client) CreateSSOConnection(ctx context.Context, orgID, protocol, oidcClientSecret string, in SSOConnectionInput) (*SSOConnection, error) {
	req := gen.CreateSsoConnectionRequest{
		Protocol:           protocol,
		Name:               optString(in.Name),
		Enabled:            ptr(in.Enabled),
		DefaultTenantId:    optString(in.DefaultTenantID),
		DefaultRole:        optString(in.DefaultRole),
		OidcIssuer:         optString(in.OIDCIssuer),
		OidcClientId:       optString(in.OIDCClientID),
		OidcClientSecret:   optString(oidcClientSecret),
		SamlIdpSsoUrl:      optString(in.SAMLIdPSSOURL),
		SamlIdpEntityId:    optString(in.SAMLIdPEntityID),
		SamlIdpCertPem:     optString(in.SAMLIdPCertPEM),
		SamlIdpMetadataXml: optString(in.SAMLIdPMetadataXML),
		SamlSpEntityId:     optString(in.SAMLSPEntityID),
	}
	if len(in.OIDCScopes) > 0 {
		req.OidcScopes = &in.OIDCScopes
	}
	resp, err := c.gen.PostApiV1OrganizationsOrgIdSsoConnectionsWithResponse(ctx, orgID, req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusCreated || resp.JSON201 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return ssoConnectionFromGen(resp.JSON201), nil
}

func (c *Client) GetSSOConnection(ctx context.Context, orgID, connectionID string) (*SSOConnection, error) {
	resp, err := c.gen.GetApiV1OrganizationsOrgIdSsoConnectionsConnectionIdWithResponse(ctx, orgID, connectionID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return ssoConnectionFromGen(resp.JSON200), nil
}

// UpdateSSOConnection changes a connection in place. The protocol cannot
// change, and the OIDC client secret is rotated with RotateSSOClientSecret.
func (c *Client) UpdateSSOConnection(ctx context.Context, orgID, connectionID string, in SSOConnectionInput) (*SSOConnection, error) {
	// Fields are always sent, even when empty, so an attribute removed from
	// the configuration is cleared on kurra rather than left behind.
	req := gen.UpdateSsoConnectionRequest{
		Name:               ptr(in.Name),
		Enabled:            ptr(in.Enabled),
		DefaultTenantId:    ptr(in.DefaultTenantID),
		DefaultRole:        ptr(in.DefaultRole),
		OidcIssuer:         ptr(in.OIDCIssuer),
		OidcClientId:       ptr(in.OIDCClientID),
		SamlIdpSsoUrl:      ptr(in.SAMLIdPSSOURL),
		SamlIdpEntityId:    ptr(in.SAMLIdPEntityID),
		SamlIdpCertPem:     ptr(in.SAMLIdPCertPEM),
		SamlIdpMetadataXml: ptr(in.SAMLIdPMetadataXML),
		SamlSpEntityId:     ptr(in.SAMLSPEntityID),
	}
	scopes := in.OIDCScopes
	if scopes == nil {
		scopes = []string{}
	}
	req.OidcScopes = &scopes
	resp, err := c.gen.PatchApiV1OrganizationsOrgIdSsoConnectionsConnectionIdWithResponse(ctx, orgID, connectionID, req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return ssoConnectionFromGen(resp.JSON200), nil
}

// RotateSSOClientSecret replaces an OIDC connection's stored client secret.
func (c *Client) RotateSSOClientSecret(ctx context.Context, orgID, connectionID, secret string) error {
	resp, err := c.gen.PostApiV1OrganizationsOrgIdSsoConnectionsConnectionIdRotateSecretWithResponse(ctx, orgID, connectionID, gen.RotateSsoSecretRequest{
		OidcClientSecret: secret,
	})
	if err != nil {
		return err
	}
	if sc := resp.StatusCode(); sc < 200 || sc > 299 {
		return parseError(sc, resp.Body)
	}
	return nil
}

func (c *Client) DeleteSSOConnection(ctx context.Context, orgID, connectionID string) error {
	resp, err := c.gen.DeleteApiV1OrganizationsOrgIdSsoConnectionsConnectionIdWithResponse(ctx, orgID, connectionID)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}

func ssoConnectionFromGen(conn *gen.SsoConnection) *SSOConnection {
	out := &SSOConnection{
		ID:                   conn.Id,
		OrganizationID:       conn.OrganizationId,
		Name:                 conn.Name,
		Enabled:              conn.Enabled,
		DefaultTenantID:      deref(conn.DefaultTenantId),
		OIDCIssuer:           deref(conn.OidcIssuer),
		OIDCClientID:         deref(conn.OidcClientId),
		OIDCScopes:           deref(conn.OidcScopes),
		HasClientSecret:      conn.HasClientSecret,
		SAMLIdPSSOURL:        deref(conn.SamlIdpSsoUrl),
		SAMLIdPEntityID:      deref(conn.SamlIdpEntityId),
		SAMLIdPCertPEM:       deref(conn.SamlIdpCertPem),
		SAMLSPEntityID:       deref(conn.SamlSpEntityId),
		SAMLIdPCertExpiresAt: deref(conn.SamlIdpCertExpiresAt),
		LoginURL:             conn.LoginUrl,
		CallbackURL:          deref(conn.CallbackUrl),
		ACSURL:               deref(conn.AcsUrl),
		MetadataURL:          deref(conn.MetadataUrl),
		CreatedAt:            conn.CreatedAt,
		UpdatedAt:            conn.UpdatedAt,
		Protocol:             string(conn.Protocol),
		Status:               string(conn.Status),
	}
	if conn.DefaultRole != nil {
		out.DefaultRole = string(*conn.DefaultRole)
	}
	return out
}
