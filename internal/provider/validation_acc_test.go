package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Settings attributes take a JSON string; anything that isn't a JSON object
// is rejected before kurra is called.
func TestAccValidation_settingsMustBeJSONObject(t *testing.T) {
	_, url := newFakeKurra(t)
	for name, hcl := range map[string]string{
		"org_settings not json": `resource "kurra_org_settings" "x" {
  organization_id = "org_1"
  settings        = "{not json"
}`,
		"org_settings array": `resource "kurra_org_settings" "x" {
  organization_id = "org_1"
  settings        = "[1,2]"
}`,
		"tenant_settings not json": `resource "kurra_tenant_settings" "x" {
  tenant_id = "tenant_1"
  settings  = "nope"
}`,
		"registry settings string": `resource "kurra_registry" "x" {
  tenant_id = "tenant_1"
  ecosystem = "npm"
  kind      = "hosted"
  slug      = "x"
  settings  = "\"just a string\""
}`,
	} {
		t.Run(name, func(t *testing.T) {
			resource.ParallelTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{{
					Config:      fakeProviderConfig(url) + hcl,
					ExpectError: regexpMust(`(?i)json|settings`),
				}},
			})
		})
	}
}

func TestAccValidation_enumsAndRequiredAttributes(t *testing.T) {
	_, url := newFakeKurra(t)
	cases := map[string]struct{ hcl, pattern string }{
		"sso protocol": {`resource "kurra_sso_connection" "x" {
  organization_id   = "org_1"
  name              = "x"
  protocol          = "ldap"
}`, `value must be one of`},
		"bucket auth_mode": {`resource "kurra_bucket" "x" {
  tenant_id = "t"
  bucket    = "b"
  region    = "r"
  auth_mode = "magic"
}`, `value must be one of`},
		"license mode": {`resource "kurra_license_policy" "x" {
  tenant_id   = "t"
  mode        = "maybe"
  expressions = ["MIT"]
}`, `value must be one of`},
		"registry kind": {`resource "kurra_registry" "x" {
  tenant_id = "t"
  ecosystem = "npm"
  kind      = "proxy"
  slug      = "s"
}`, `value must be one of`},
		"credential scheme": {`resource "kurra_upstream_credential" "x" {
  tenant_id = "t"
  name      = "n"
  scheme    = "digest"
  secret    = "s"

  allowed_upstreams = ["https://registry.npmjs.org/"]
}`, `value must be one of`},
		"sso binding attribute without value": {`resource "kurra_sso_binding" "x" {
  organization_id = "org_1"
  connection_id   = "c"
  tenant_id       = "t"
  attribute       = "groups"
  role            = "reader"
}`, `(?s)value`},
		"tenant grant_creator": {`resource "kurra_tenant" "x" {
  organization_id = "o"
  name            = "n"
  grant_creator   = "read_only"
}`, `value must be one of`},
		"trust policy scope": {`resource "kurra_workload_identity_trust_policy" "x" {
  provider_name        = "github_actions"
  repository           = "a/b"
  ref                  = "main"
  tenant_id            = "t"
  service_principal_id = "sp"
  permissions          = ["npm:pull"]
  registry_scope       = "some"
}`, `value must be one of`},
		"sp token missing permissions": {`resource "kurra_service_principal_token" "x" {
  tenant_id            = "t"
  service_principal_id = "sp"
  name                 = "n"
  registry_scope       = "all"
}`, `permissions`},
		"token zero lifetime": {`resource "kurra_token" "x" {
  name            = "n"
  permissions     = ["npm:pull"]
  expires_in_days = 0
}`, `(?i)must be at least 1`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			resource.ParallelTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{{
					Config:      fakeProviderConfig(url) + tc.hcl,
					ExpectError: regexpMust(tc.pattern),
				}},
			})
		})
	}
}

// Enterprise-gated resources: when the org isn't entitled kurra answers 501 or
// 403, and that must reach the user verbatim rather than a generic failure.
func TestAccValidation_notLicensedIsReported(t *testing.T) {
	for _, status := range []struct {
		code int
		name string
	}{{501, "not_implemented"}, {403, "not_entitled"}} {
		for _, tc := range []struct{ method, path, hcl string }{
			{"POST", "/trust-policies", `resource "kurra_workload_identity_trust_policy" "x" {
  provider_name        = "github_actions"
  repository           = "a/b"
  ref                  = "main"
  tenant_id            = "t"
  service_principal_id = "sp"
  permissions          = ["npm:pull"]
  registry_scope       = "all"
}`},
			{"POST", "/service-principals", spConfig},
			{"POST", "/network-allowlist", `resource "kurra_network_allowlist_entry" "x" {
  organization_id = "org_1"
  prefix          = "10.0.0.0/8"
}`},
			{"PUT", "/license-policy", `resource "kurra_license_policy" "x" {
  tenant_id   = "t"
  mode        = "deny"
  expressions = ["GPL-3.0-only"]
}`},
			{"POST", "/sso-connections", `resource "kurra_sso_connection" "x" {
  organization_id   = "org_1"
  name              = "x"
  protocol          = "saml"
}`},
		} {
			t.Run(fmt.Sprintf("%d %s", status.code, tc.path), func(t *testing.T) {
				f, url := newFakeKurra(t)
				f.inject(tc.method, tc.path, status.code, status.name, -1)
				resource.ParallelTest(t, resource.TestCase{
					ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
					Steps: []resource.TestStep{{
						Config:      fakeProviderConfig(url) + tc.hcl,
						ExpectError: regexpMust(fmt.Sprintf(`%d %s`, status.code, status.name)),
					}},
				})
			})
		}
	}
}

// Every compound import ID must be rejected with a clear message when
// malformed, never half-applied.
func TestAccValidation_malformedImportIDs(t *testing.T) {
	_, url := newFakeKurra(t)
	cases := []struct{ addr, id, hcl string }{
		{"kurra_sso_binding_order.x", "org/conn", `resource "kurra_sso_binding_order" "x" {
  organization_id = "o"
  connection_id   = "c"
  tenant_id       = "t"
  binding_ids     = ["b"]
}`},
		{"kurra_image_advisory_exception.x", "tenant_only", `resource "kurra_image_advisory_exception" "x" {
  tenant_id        = "t"
  vulnerability_id = "CVE-1"
  reason           = "r"
  expires_at       = "2027-01-01T00:00:00Z"
}`},
		{"kurra_tenant.x", "only-org", `resource "kurra_tenant" "x" {
  organization_id = "o"
  name            = "n"
  slug            = "s"
}`},
		{"kurra_registry.x", "tenant_only", `resource "kurra_registry" "x" {
  tenant_id = "t"
  ecosystem = "npm"
  kind      = "hosted"
  slug      = "s"
}`},
		{"kurra_role.x", "tenant_only", `resource "kurra_role" "x" {
  tenant_id   = "t"
  name        = "n"
  permissions = ["npm:pull"]
}`},
		{"kurra_org_membership.x", "org_only", `resource "kurra_org_membership" "x" {
  organization_id = "o"
  user_id         = "u"
  role            = "viewer"
}`},
		{"kurra_sso_binding.x", "org/conn", `resource "kurra_sso_binding" "x" {
  organization_id = "o"
  connection_id   = "c"
  attribute       = "groups"
  value           = "v"
  tenant_id       = "t"
  role            = "reader"
}`},
		{"kurra_sso_connection.x", "org_only", `resource "kurra_sso_connection" "x" {
  organization_id   = "o"
  name              = "x"
  protocol          = "saml"
}`},
		{"kurra_network_allowlist_entry.x", "org_only", `resource "kurra_network_allowlist_entry" "x" {
  organization_id = "o"
  prefix          = "10.0.0.0/8"
}`},
		{"kurra_registry_allowlist_entry.x", "tenant/registry", `resource "kurra_registry_allowlist_entry" "x" {
  tenant_id   = "t"
  registry_id = "r"
  cidr        = "10.0.0.0/8"
}`},
		{"kurra_upstream_credential.x", "tenant_only", `resource "kurra_upstream_credential" "x" {
  tenant_id = "t"
  name      = "n"
  scheme    = "bearer"
  secret    = "s"

  allowed_upstreams = ["https://registry.npmjs.org/"]
}`},
		{"kurra_workload_identity_trust_policy.x", "tenant_only", `resource "kurra_workload_identity_trust_policy" "x" {
  provider_name        = "github_actions"
  repository           = "a/b"
  ref                  = "main"
  tenant_id            = "t"
  service_principal_id = "sp"
  permissions          = ["npm:pull"]
  registry_scope       = "all"
}`},
		{"kurra_service_principal_token.x", "tenant/sp", `resource "kurra_service_principal_token" "x" {
  tenant_id            = "t"
  service_principal_id = "sp"
  name                 = "n"
  permissions          = ["npm:pull"]
  registry_scope       = "all"
}`},
	}
	for _, tc := range cases {
		t.Run(tc.addr, func(t *testing.T) {
			resource.ParallelTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{{
					Config:        fakeProviderConfig(url) + tc.hcl,
					ResourceName:  tc.addr,
					ImportState:   true,
					ImportStateId: tc.id,
					ExpectError:   regexpMust(`Unexpected Import Identifier`),
				}},
			})
		})
	}
}
