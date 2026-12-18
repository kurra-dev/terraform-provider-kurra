package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
)

// A route-driven table over every client operation. For each one it checks
// three things the per-resource tests don't repeat:
//
//   - the request goes to the right method and path,
//   - a minimal ({}) success body decodes without panicking (every field of
//     kurra's responses is optional to the generated client), and
//   - any non-2xx response comes back as kurra's *APIError, and a 404 on a
//     read is recognised by IsNotFound.

type op struct {
	name   string
	method string
	path   string
	status int
	body   string // success body; "{}" when empty
	call   func(c *Client, ctx context.Context) error
}

func ignoreResult[T any](_ T, err error) error { return err }

func listOf(obj string) string { return `{"data":[` + obj + `],"meta":{"has_more":false}}` }

func operations() []op {
	const (
		org, ten, tok, reg, id = "org_1", "ten_1", "tok_1", "reg_1", "id_1"
		o                      = "/api/v1/organizations/" + org
		t                      = "/api/v1/tenants/" + ten
	)
	return []op{
		{"GetOrganization", "GET", o, 200, ``, func(c *Client, ctx context.Context) error { return ignoreResult(c.GetOrganization(ctx, org)) }},
		{"UpdateOrganization", "PUT", o, 200, ``, func(c *Client, ctx context.Context) error { return ignoreResult(c.UpdateOrganization(ctx, org, "n")) }},

		{"CreateTenant", "POST", o + "/tenants", 201, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.CreateTenant(ctx, org, "n", "s", "admin"))
		}},
		{"GetTenant", "GET", o + "/tenants", 200, listOf(`{"id":"` + ten + `"}`), func(c *Client, ctx context.Context) error { return ignoreResult(c.GetTenant(ctx, org, ten)) }},
		{"UpdateTenant", "PUT", o + "/tenants/" + ten, 200, ``, func(c *Client, ctx context.Context) error { return ignoreResult(c.UpdateTenant(ctx, org, ten, "n")) }},
		{"DeleteTenant", "DELETE", o + "/tenants/" + ten, 204, ``, func(c *Client, ctx context.Context) error { return c.DeleteTenant(ctx, org, ten) }},

		{"GetOrgSettings", "GET", o + "/settings", 200, ``, func(c *Client, ctx context.Context) error { return ignoreResult(c.GetOrgSettings(ctx, org)) }},
		{"PutOrgSettings", "PUT", o + "/settings", 204, ``, func(c *Client, ctx context.Context) error { return c.PutOrgSettings(ctx, org, map[string]any{"a": 1}) }},
		{"DeleteOrgSettings", "PUT", o + "/settings", 204, ``, func(c *Client, ctx context.Context) error { return c.DeleteOrgSettings(ctx, org) }},
		{"GetTenantSettings", "GET", t + "/settings", 200, ``, func(c *Client, ctx context.Context) error { return ignoreResult(c.GetTenantSettings(ctx, ten)) }},
		{"GetTenantOwnSettings", "GET", t + "/settings", 200, `{"effective":{},"own":{"a":1}}`, func(c *Client, ctx context.Context) error { return ignoreResult(c.GetTenantOwnSettings(ctx, ten)) }},
		{"PutTenantSettings", "PUT", t + "/settings", 204, ``, func(c *Client, ctx context.Context) error {
			return c.PutTenantSettings(ctx, ten, map[string]any{"a": 1})
		}},
		{"DeleteTenantSettings", "PUT", t + "/settings", 204, ``, func(c *Client, ctx context.Context) error { return c.DeleteTenantSettings(ctx, ten) }},

		{"CreateToken", "POST", "/api/v1/me/tokens", 201, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.CreateToken(ctx, CreateTokenInput{Name: "n", Permissions: []string{"p"}, NeverExpires: true}))
		}},
		{"GetToken", "GET", "/api/v1/me/tokens", 200, listOf(`{"id":"` + tok + `"}`), func(c *Client, ctx context.Context) error { return ignoreResult(c.GetToken(ctx, tok)) }},
		{"DeleteToken", "DELETE", "/api/v1/me/tokens/" + tok, 204, ``, func(c *Client, ctx context.Context) error { return c.DeleteToken(ctx, tok) }},

		{"CreateServicePrincipal", "POST", t + "/service-principals", 201, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.CreateServicePrincipal(ctx, ten, ServicePrincipalInput{Name: "n", Role: "reader"}))
		}},
		{"GetServicePrincipal", "GET", t + "/service-principals/" + id, 200, ``, func(c *Client, ctx context.Context) error { return ignoreResult(c.GetServicePrincipal(ctx, ten, id)) }},
		{"UpdateServicePrincipal", "PATCH", t + "/service-principals/" + id, 200, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.UpdateServicePrincipal(ctx, ten, id, ServicePrincipalInput{Name: "n"}))
		}},
		{"DeleteServicePrincipal", "DELETE", t + "/service-principals/" + id, 204, ``, func(c *Client, ctx context.Context) error { return c.DeleteServicePrincipal(ctx, ten, id) }},
		{"CreateServicePrincipalToken", "POST", t + "/service-principals/" + id + "/tokens", 201, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.CreateServicePrincipalToken(ctx, ten, id, ServicePrincipalTokenInput{Name: "n", RegistryScope: "selected", RegistryIDs: []string{"r"}, ExpiresInDays: 7}))
		}},
		{"GetServicePrincipalToken", "GET", t + "/service-principals/" + id + "/tokens", 200, listOf(`{"id":"` + tok + `"}`), func(c *Client, ctx context.Context) error {
			return ignoreResult(c.GetServicePrincipalToken(ctx, ten, id, tok))
		}},
		{"DeleteServicePrincipalToken", "DELETE", t + "/service-principals/" + id + "/tokens/" + tok, 204, ``, func(c *Client, ctx context.Context) error {
			return c.DeleteServicePrincipalToken(ctx, ten, id, tok)
		}},

		{"CreateRegistry", "POST", t + "/registries", 201, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.CreateRegistry(ctx, ten, CreateRegistryInput{Ecosystem: "npm", Kind: "mirror", Slug: "s", RetentionDays: 7, Settings: map[string]any{"a": 1}}))
		}},
		{"GetRegistry", "GET", t + "/registries/" + reg, 200, ``, func(c *Client, ctx context.Context) error { return ignoreResult(c.GetRegistry(ctx, ten, reg)) }},
		{"UpdateRegistry", "PATCH", t + "/registries/" + reg, 200, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.UpdateRegistry(ctx, ten, reg, UpdateRegistryInput{Settings: map[string]any{}}))
		}},
		{"DeleteRegistry", "DELETE", t + "/registries/" + reg, 204, ``, func(c *Client, ctx context.Context) error { return c.DeleteRegistry(ctx, ten, reg) }},

		{"CreateRegistryAllowlistEntry", "POST", t + "/registries/" + reg + "/access/allowlist", 201, `{"cidr":"10.0.0.0/8"}`, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.CreateRegistryAllowlistEntry(ctx, ten, reg, "10.0.0.0/8"))
		}},
		{"GetRegistryAllowlistEntry", "GET", t + "/registries/" + reg + "/access/allowlist", 200, listOf(`{"cidr":"10.0.0.0/8"}`), func(c *Client, ctx context.Context) error {
			return ignoreResult(c.GetRegistryAllowlistEntry(ctx, ten, reg, "10.0.0.0/8"))
		}},
		{"DeleteRegistryAllowlistEntry", "DELETE", t + "/registries/" + reg + "/access/allowlist", 204, ``, func(c *Client, ctx context.Context) error {
			return c.DeleteRegistryAllowlistEntry(ctx, ten, reg, "10.0.0.0/8")
		}},

		{"CreateUpstreamCredential", "POST", t + "/upstream-credentials", 201, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.CreateUpstreamCredential(ctx, ten, CreateUpstreamCredentialInput{Name: "n", Scheme: "basic", Username: "u", Secret: "s", Description: "d"}))
		}},
		{"GetUpstreamCredential", "GET", t + "/upstream-credentials/" + id, 200, ``, func(c *Client, ctx context.Context) error { return ignoreResult(c.GetUpstreamCredential(ctx, ten, id)) }},
		{"UpdateUpstreamCredential", "PATCH", t + "/upstream-credentials/" + id, 200, ``, func(c *Client, ctx context.Context) error {
			n := "n"
			return ignoreResult(c.UpdateUpstreamCredential(ctx, ten, id, UpdateUpstreamCredentialInput{Name: &n, Secret: &n}))
		}},
		{"DeleteUpstreamCredential", "DELETE", t + "/upstream-credentials/" + id, 204, ``, func(c *Client, ctx context.Context) error { return c.DeleteUpstreamCredential(ctx, ten, id) }},

		{"SetBucket", "PUT", t + "/bucket", 200, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.SetBucket(ctx, ten, SetBucketInput{Bucket: "b", AuthMode: "static", AccessKeyID: "k", SecretAccessKey: "s", Endpoint: "http://x", PublicEndpoint: "https://y"}))
		}},
		{"GetBucket", "GET", t + "/bucket", 200, ``, func(c *Client, ctx context.Context) error { return ignoreResult(c.GetBucket(ctx, ten)) }},
		{"DeleteBucket", "DELETE", t + "/bucket", 204, ``, func(c *Client, ctx context.Context) error { return c.DeleteBucket(ctx, ten) }},

		{"CreateRole", "POST", t + "/roles", 201, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.CreateRole(ctx, ten, RoleInput{Name: "n", Permissions: []string{"p"}}))
		}},
		{"GetRole", "GET", t + "/roles/" + id, 200, ``, func(c *Client, ctx context.Context) error { return ignoreResult(c.GetRole(ctx, ten, id)) }},
		{"UpdateRole", "PUT", t + "/roles/" + id, 200, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.UpdateRole(ctx, ten, id, RoleInput{Name: "n"}))
		}},
		{"DeleteRole", "DELETE", t + "/roles/" + id, 204, ``, func(c *Client, ctx context.Context) error { return c.DeleteRole(ctx, ten, id) }},

		{"SetLicensePolicy", "PUT", t + "/license-policy", 200, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.SetLicensePolicy(ctx, ten, "deny", "block", []string{"GPL-3.0-only"}))
		}},
		{"GetLicensePolicy", "GET", t + "/license-policy", 200, ``, func(c *Client, ctx context.Context) error { return ignoreResult(c.GetLicensePolicy(ctx, ten)) }},
		{"DeleteLicensePolicy", "DELETE", t + "/license-policy", 204, ``, func(c *Client, ctx context.Context) error { return c.DeleteLicensePolicy(ctx, ten) }},

		{"CreateOrgMembership", "POST", o + "/memberships", 201, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.CreateOrgMembership(ctx, org, "u", "viewer"))
		}},
		{"GetOrgMembership", "GET", o + "/memberships", 200, listOf(`{"user_id":"u"}`), func(c *Client, ctx context.Context) error { return ignoreResult(c.GetOrgMembership(ctx, org, "u")) }},
		{"DeleteOrgMembership", "DELETE", o + "/memberships/u", 204, ``, func(c *Client, ctx context.Context) error { return c.DeleteOrgMembership(ctx, org, "u") }},

		{"CreateSSOConnection", "POST", o + "/sso-connections", 201, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.CreateSSOConnection(ctx, org, "saml", "", SSOConnectionInput{Name: "n", SAMLIdPSSOURL: "u", SAMLIdPEntityID: "e", SAMLIdPCertPEM: "c", SAMLSPEntityID: "s", OIDCScopes: []string{"openid"}}))
		}},
		{"GetSSOConnection", "GET", o + "/sso-connections/" + id, 200, ``, func(c *Client, ctx context.Context) error { return ignoreResult(c.GetSSOConnection(ctx, org, id)) }},
		{"UpdateSSOConnection", "PATCH", o + "/sso-connections/" + id, 200, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.UpdateSSOConnection(ctx, org, id, SSOConnectionInput{Name: "n", SAMLIdPMetadataXML: "<x/>"}))
		}},
		{"RotateSSOClientSecret", "POST", o + "/sso-connections/" + id + "/rotate-secret", 204, ``, func(c *Client, ctx context.Context) error { return c.RotateSSOClientSecret(ctx, org, id, "s") }},
		{"CreateSSOBinding", "POST", o + "/sso-connections/" + id + "/bindings", 201, `{"data":[{"id":"b"}]}`, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.CreateSSOBinding(ctx, org, id, "groups", "v", ten, "reader"))
		}},
		{"GetSSOBinding", "GET", o + "/sso-connections/" + id + "/bindings", 200, listOf(`{"id":"` + id + `"}`), func(c *Client, ctx context.Context) error {
			return ignoreResult(c.GetSSOBinding(ctx, org, id, id))
		}},
		{"UpdateSSOBinding", "PATCH", o + "/sso-connections/" + id + "/bindings/" + id, 200, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.UpdateSSOBinding(ctx, org, id, id, nil, nil, ptr("reader")))
		}},
		{"DeleteSSOBinding", "DELETE", o + "/sso-connections/" + id + "/bindings/" + id, 204, ``, func(c *Client, ctx context.Context) error {
			return c.DeleteSSOBinding(ctx, org, id, id)
		}},
		{"ListSSOBindings", "GET", o + "/sso-connections/" + id + "/bindings", 200, listOf(`{"id":"b"}`), func(c *Client, ctx context.Context) error {
			return ignoreResult(c.ListSSOBindings(ctx, org, id))
		}},
		{"SetSSOBindingOrder", "PUT", o + "/sso-connections/" + id + "/tenants/" + ten + "/binding-order", 200, listOf(`{"id":"b"}`), func(c *Client, ctx context.Context) error {
			return ignoreResult(c.SetSSOBindingOrder(ctx, org, id, ten, []string{"b"}))
		}},
		{"ListSSOOrgRoleRules", "GET", o + "/sso-connections/" + id + "/org-role-rules", 200, listOf(`{"attribute":"groups"}`), func(c *Client, ctx context.Context) error {
			return ignoreResult(c.ListSSOOrgRoleRules(ctx, org, id))
		}},
		{"ListOrgRoles", "GET", o + "/roles", 200, listOf(`{"role":"owner"}`), func(c *Client, ctx context.Context) error { return ignoreResult(c.ListOrgRoles(ctx, org)) }},
		{"ListOrgTenantRoles", "GET", o + "/tenants/" + ten + "/roles", 200, listOf(`{"id":"a"}`), func(c *Client, ctx context.Context) error {
			return ignoreResult(c.ListOrgTenantRoles(ctx, org, ten))
		}},
		{"CreateImageAdvisoryException", "POST", t + "/image-advisories/exceptions", 201, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.CreateImageAdvisoryException(ctx, ten, ImageAdvisoryExceptionInput{VulnerabilityID: "CVE-1", Reason: "r", ExpiresAt: "2027-01-01T00:00:00Z"}))
		}},
		{"GetImageAdvisoryException", "GET", t + "/image-advisories/exceptions", 200, `{"exceptions":[{"id":"` + id + `"}]}`, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.GetImageAdvisoryException(ctx, ten, id))
		}},
		{"DeleteImageAdvisoryException", "DELETE", t + "/image-advisories/exceptions/" + id, 204, ``, func(c *Client, ctx context.Context) error {
			return c.DeleteImageAdvisoryException(ctx, ten, id)
		}},
		{"GetImageAdvisories", "GET", t + "/image-advisories", 200, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.GetImageAdvisories(ctx, ten, "n", "sha256:x"))
		}},
		{"GetOCIBuildInfo", "GET", t + "/oci-images/build-info", 200, listOf(`{"registry_id":"reg_1"}`), func(c *Client, ctx context.Context) error {
			return ignoreResult(c.GetOCIBuildInfo(ctx, ten, "n", "sha256:x", ""))
		}},
		{"ListSigningKeys", "GET", t + "/signing-keys", 200, listOf(`{"key_id":"k1"}`), func(c *Client, ctx context.Context) error { return ignoreResult(c.ListSigningKeys(ctx, ten)) }},
		{"DeleteSSOConnection", "DELETE", o + "/sso-connections/" + id, 204, ``, func(c *Client, ctx context.Context) error { return c.DeleteSSOConnection(ctx, org, id) }},

		{"CreateNetworkAllowlistEntry", "POST", o + "/network-allowlist", 201, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.CreateNetworkAllowlistEntry(ctx, org, "10.0.0.0/8", "d"))
		}},
		{"GetNetworkAllowlistEntry", "GET", o + "/network-allowlist", 200, listOf(`{"id":"` + id + `"}`), func(c *Client, ctx context.Context) error {
			return ignoreResult(c.GetNetworkAllowlistEntry(ctx, org, id))
		}},
		{"DeleteNetworkAllowlistEntry", "DELETE", o + "/network-allowlist/" + id, 204, ``, func(c *Client, ctx context.Context) error { return c.DeleteNetworkAllowlistEntry(ctx, org, id) }},

		{"CreateWorkloadIdentityTrustPolicy", "POST", t + "/workload-identity/trust-policies", 201, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.CreateWorkloadIdentityTrustPolicy(ctx, WorkloadIdentityTrustPolicyInput{TenantID: ten, Provider: "github_actions", RegistryScope: "selected", RegistryIDs: []string{"r"}, RepositoryID: "1", RepositoryOwnerID: "2"}))
		}},
		{"GetWorkloadIdentityTrustPolicy", "GET", t + "/workload-identity/trust-policies", 200, listOf(`{"id":"` + id + `"}`), func(c *Client, ctx context.Context) error {
			return ignoreResult(c.GetWorkloadIdentityTrustPolicy(ctx, ten, id))
		}},
		{"UpdateWorkloadIdentityTrustPolicy", "PATCH", t + "/workload-identity/trust-policies/" + id, 200, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult(c.UpdateWorkloadIdentityTrustPolicy(ctx, ten, id, WorkloadIdentityTrustPolicyUpdate{Repository: "r", RegistryScope: "all"}))
		}},
		{"DeleteWorkloadIdentityTrustPolicy", "DELETE", t + "/workload-identity/trust-policies/" + id, 204, ``, func(c *Client, ctx context.Context) error {
			return c.DeleteWorkloadIdentityTrustPolicy(ctx, ten, id)
		}},

		{"ListPermissions", "GET", "/api/v1/permissions", 200, listOf(`{"key":"k"}`), func(c *Client, ctx context.Context) error { return ignoreResult(c.ListPermissions(ctx)) }},
		{"GetEntitlements", "GET", o + "/entitlements", 200, ``, func(c *Client, ctx context.Context) error { return ignoreResult(c.GetEntitlements(ctx, org)) }},
		{"ListDeliveryCapabilities", "GET", "/api/v1/delivery-capabilities", 200, listOf(`{"ecosystem":"npm"}`), func(c *Client, ctx context.Context) error {
			return ignoreResult(c.ListDeliveryCapabilities(ctx))
		}},
		{"ListWorkloadIdentityProviders", "GET", t + "/workload-identity/providers", 200, listOf(`{"id":"github_actions"}`), func(c *Client, ctx context.Context) error {
			return ignoreResult(c.ListWorkloadIdentityProviders(ctx, ten))
		}},
		{"ListBlockedArtifacts", "GET", t + "/security/blocked-artifacts", 200, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult3(c.ListBlockedArtifacts(ctx, ten, BlockedArtifactFilter{}))
		}},
		{"GetUsage", "GET", t + "/usage", 200, listOf(`{"ecosystem":"npm"}`), func(c *Client, ctx context.Context) error { return ignoreResult(c.GetUsage(ctx, ten)) }},
		{"ListArtifacts", "GET", t + "/artifacts", 200, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult3(c.ListArtifacts(ctx, ten, ArtifactFilter{}))
		}},
		{"ListAuditEvents", "GET", t + "/audit-events", 200, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult3(c.ListAuditEvents(ctx, ten, AuditEventFilter{}))
		}},
		{"ListSecurityAdvisories", "GET", t + "/security/advisories", 200, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult3(c.ListSecurityAdvisories(ctx, ten, SecurityAdvisoryFilter{}))
		}},
		{"ListOCIImageTags", "GET", t + "/oci-images/tags", 200, ``, func(c *Client, ctx context.Context) error {
			return ignoreResult3(c.ListOCIImageTags(ctx, ten, "docker", "n", OCIImageTagFilter{}))
		}},
	}
}

func ignoreResult3[T, M any](_ T, _ M, err error) error { return err }

func TestOperations_RouteAndMinimalBody(t *testing.T) {
	for _, o := range operations() {
		t.Run(o.name, func(t *testing.T) {
			var gotMethod, gotPath string
			c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath = r.Method, r.URL.Path
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(o.status)
				if o.status != http.StatusNoContent {
					body := o.body
					if body == "" {
						body = "{}"
					}
					_, _ = w.Write([]byte(body))
				}
			})
			if err := o.call(c, t.Context()); err != nil {
				t.Fatalf("%s: %v", o.name, err)
			}
			if gotMethod != o.method || gotPath != o.path {
				t.Errorf("%s sent %s %s, want %s %s", o.name, gotMethod, gotPath, o.method, o.path)
			}
		})
	}
}

func TestOperations_NonSuccessIsAPIError(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusNotImplemented, http.StatusInternalServerError} {
		for _, o := range operations() {
			t.Run(o.name, func(t *testing.T) {
				c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(status)
					_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "injected", "message": "m"}})
				})
				err := o.call(c, t.Context())
				var apiErr *APIError
				if !errors.As(err, &apiErr) || apiErr.StatusCode != status || apiErr.Code != "injected" {
					t.Fatalf("status %d: err = %v, want the APIError", status, err)
				}
				if got := IsNotFound(err); got != (status == http.StatusNotFound) {
					t.Errorf("status %d: IsNotFound = %v", status, got)
				}
			})
		}
	}
}

// A list endpoint answering 200 with a body that lacks the wanted id (or an
// empty list) is a synthesized not-found for every list-scanning Get.
func TestListScanningGets_ReportNotFoundWhenAbsent(t *testing.T) {
	scanners := map[string]bool{
		"GetTenant": true, "GetToken": true, "GetServicePrincipalToken": true, "GetRegistryAllowlistEntry": true,
		"GetOrgMembership": true, "GetSSOBinding": true, "GetNetworkAllowlistEntry": true, "GetWorkloadIdentityTrustPolicy": true,
		"GetImageAdvisoryException": true,
	}
	for _, o := range operations() {
		if !scanners[o.name] {
			continue
		}
		for body, label := range map[string]string{`{"data":[]}`: "empty list", `{"data":[{"id":"other","user_id":"other","cidr":"other"}]}`: "other items", `{}`: "no data key"} {
			t.Run(o.name+"/"+label, func(t *testing.T) {
				c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(body))
				})
				if err := o.call(c, t.Context()); !IsNotFound(err) {
					t.Errorf("err = %v, want not-found", err)
				}
			})
		}
	}
}
