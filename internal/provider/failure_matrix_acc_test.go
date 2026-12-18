package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// failureCase describes where one resource talks to kurra, so the same set of
// failure behaviours can be asserted for every resource.
type failureCase struct {
	name string
	hcl  string
	// create/read/delete: the method and path fragment of the call that
	// creates, reads and deletes it.
	createM, createP string
	readP            string
	deleteM, deleteP string
	// readGoneRecreates: a 404 on read drops the resource from state (so it is
	// re-created). False for resources kurra always has one of (settings).
	readGoneRecreates bool
}

func failureCases() []failureCase {
	return []failureCase{
		{
			name: "tenant", createM: "POST", createP: "/organizations/org_1/tenants", readP: "/organizations/org_1/tenants",
			deleteM: "DELETE", deleteP: "/organizations/org_1/tenants/", readGoneRecreates: true,
			hcl: `resource "kurra_tenant" "x" {
  organization_id = "org_1"
  name            = "T"
  slug            = "t"
}`,
		},
		{
			name: "org_settings", createM: "PUT", createP: "/organizations/org_1/settings", readP: "/organizations/org_1/settings",
			deleteM: "PUT", deleteP: "/organizations/org_1/settings",
			hcl: `resource "kurra_org_settings" "x" {
  organization_id = "org_1"
  settings        = jsonencode({ a = 1 })
}`,
		},
		{
			name: "tenant_settings", createM: "PUT", createP: "/tenants/tenant_1/settings", readP: "/tenants/tenant_1/settings",
			deleteM: "PUT", deleteP: "/tenants/tenant_1/settings",
			hcl: `resource "kurra_tenant_settings" "x" {
  tenant_id = "tenant_1"
  settings  = jsonencode({ a = 1 })
}`,
		},
		{
			name: "registry", createM: "POST", createP: "/tenants/tenant_1/registries", readP: "/tenants/tenant_1/registries/",
			deleteM: "DELETE", deleteP: "/tenants/tenant_1/registries/", readGoneRecreates: true,
			hcl: `resource "kurra_registry" "x" {
  tenant_id = "tenant_1"
  ecosystem = "npm"
  kind      = "hosted"
  slug      = "x"
}`,
		},
		{
			name: "upstream_credential", createM: "POST", createP: "/upstream-credentials", readP: "/upstream-credentials/",
			deleteM: "DELETE", deleteP: "/upstream-credentials/", readGoneRecreates: true,
			hcl: `resource "kurra_upstream_credential" "x" {
  tenant_id = "tenant_1"
  name      = "c"
  scheme    = "bearer"
  secret    = "s"

  allowed_upstreams = ["https://registry.npmjs.org/"]
}`,
		},
		{
			name: "bucket", createM: "PUT", createP: "/tenants/tenant_1/bucket", readP: "/tenants/tenant_1/bucket",
			deleteM: "DELETE", deleteP: "/tenants/tenant_1/bucket", readGoneRecreates: true,
			hcl: `resource "kurra_bucket" "x" {
  tenant_id         = "tenant_1"
  bucket            = "b"
  region            = "us-east-1"
  auth_mode         = "static"
  access_key_id     = "k"
  secret_access_key = "s"
}`,
		},
		{
			name: "role", createM: "POST", createP: "/tenants/tenant_1/roles", readP: "/tenants/tenant_1/roles/",
			deleteM: "DELETE", deleteP: "/tenants/tenant_1/roles/", readGoneRecreates: true,
			hcl: `resource "kurra_role" "x" {
  tenant_id   = "tenant_1"
  name        = "r"
  permissions = ["npm:pull"]
}`,
		},
		{
			name: "org_membership", createM: "POST", createP: "/organizations/org_1/memberships", readP: "/organizations/org_1/memberships",
			deleteM: "DELETE", deleteP: "/organizations/org_1/memberships/", readGoneRecreates: true,
			hcl: `resource "kurra_org_membership" "x" {
  organization_id = "org_1"
  user_id         = "u1"
  role            = "viewer"
}`,
		},
		{
			name: "sso_connection", createM: "POST", createP: "/organizations/org_1/sso-connections", readP: "/organizations/org_1/sso-connections/",
			deleteM: "DELETE", deleteP: "/organizations/org_1/sso-connections/", readGoneRecreates: true,
			hcl: `resource "kurra_sso_connection" "x" {
  organization_id    = "org_1"
  name               = "Okta"
  protocol           = "oidc"
  oidc_issuer        = "https://idp.example.com"
  oidc_client_id     = "c"
  oidc_client_secret = "s"
}`,
		},
		{
			name: "sso_binding", createM: "POST", createP: "/bindings", readP: "/bindings",
			deleteM: "DELETE", deleteP: "/bindings/", readGoneRecreates: true,
			hcl: `resource "kurra_sso_connection" "c" {
  organization_id    = "org_1"
  name               = "Okta"
  protocol           = "oidc"
  oidc_issuer        = "https://idp.example.com"
  oidc_client_id     = "c"
  oidc_client_secret = "s"
}
resource "kurra_sso_binding" "x" {
  organization_id = "org_1"
  connection_id   = kurra_sso_connection.c.id
  attribute       = "groups"
  value           = "platform"
  tenant_id       = "tenant_1"
  role            = "publisher"
}`,
		},
		{
			name: "network_allowlist_entry", createM: "POST", createP: "/organizations/org_1/network-allowlist", readP: "/organizations/org_1/network-allowlist",
			deleteM: "DELETE", deleteP: "/organizations/org_1/network-allowlist/", readGoneRecreates: true,
			hcl: `resource "kurra_network_allowlist_entry" "x" {
  organization_id = "org_1"
  prefix          = "10.0.0.0/8"
}`,
		},
		{
			name: "registry_allowlist_entry", createM: "POST", createP: "/registries/reg_1/access/allowlist", readP: "/registries/reg_1/access/allowlist",
			deleteM: "DELETE", deleteP: "/registries/reg_1/access/allowlist", readGoneRecreates: true,
			hcl: `resource "kurra_registry_allowlist_entry" "x" {
  tenant_id   = "tenant_1"
  registry_id = "reg_1"
  cidr        = "10.0.0.0/8"
}`,
		},
		{
			name: "license_policy", createM: "PUT", createP: "/tenants/tenant_1/license-policy", readP: "/tenants/tenant_1/license-policy",
			deleteM: "DELETE", deleteP: "/tenants/tenant_1/license-policy", readGoneRecreates: true,
			hcl: `resource "kurra_license_policy" "x" {
  tenant_id   = "tenant_1"
  mode        = "deny"
  expressions = ["GPL-3.0-only"]
}`,
		},
		{
			name: "token", createM: "POST", createP: "/me/tokens", readP: "/me/tokens",
			deleteM: "DELETE", deleteP: "/me/tokens/", readGoneRecreates: true,
			hcl: `resource "kurra_token" "x" {
  name        = "t"
  permissions = ["npm:pull"]
}`,
		},
		{
			name: "service_principal_token", createM: "POST", createP: "/tokens", readP: "/tokens",
			deleteM: "DELETE", deleteP: "/tokens/", readGoneRecreates: true,
			hcl: `resource "kurra_service_principal" "sp" {
  tenant_id = "tenant_1"
  name      = "ci"
  role      = "publisher"
}
resource "kurra_service_principal_token" "x" {
  tenant_id            = "tenant_1"
  service_principal_id = kurra_service_principal.sp.id
  name                 = "t"
  permissions          = ["npm:pull"]
  registry_scope       = "all"
}`,
		},
		{
			name: "image_advisory_exception", createM: "POST", createP: "/image-advisories/exceptions", readP: "/image-advisories/exceptions",
			deleteM: "DELETE", deleteP: "/image-advisories/exceptions/", readGoneRecreates: true,
			hcl: `resource "kurra_image_advisory_exception" "x" {
  tenant_id        = "tenant_1"
  vulnerability_id = "CVE-2026-0001"
  reason           = "r"
  expires_at       = "2027-01-01T00:00:00Z"
}`,
		},
		{
			name: "workload_identity_trust_policy", createM: "POST", createP: "/workload-identity/trust-policies", readP: "/workload-identity/trust-policies",
			deleteM: "DELETE", deleteP: "/workload-identity/trust-policies/", readGoneRecreates: true,
			hcl: `resource "kurra_workload_identity_trust_policy" "x" {
  provider_name        = "github_actions"
  repository           = "a/*"
  ref                  = "refs/heads/main"
  tenant_id            = "tenant_1"
  service_principal_id = "sp_1"
  permissions          = ["npm:pull"]
  registry_scope       = "all"
}`,
		},
	}
}

// Every resource: a failing create is reported with kurra's error code; a
// failing refresh is an error (not "gone"); a 404 on refresh drops the
// resource from state; a failing delete is reported.
func TestAccFailureMatrix(t *testing.T) {
	for _, tc := range failureCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("create fails", func(t *testing.T) {
				f, url := newFakeKurra(t)
				f.inject(tc.createM, tc.createP, 500, "internal", -1)
				tfresource.ParallelTest(t, tfresource.TestCase{
					ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
					Steps: []tfresource.TestStep{{
						Config:      fakeProviderConfig(url) + tc.hcl,
						ExpectError: regexpMust(`500 internal`),
					}},
				})
			})

			t.Run("refresh fails and refresh finds it gone", func(t *testing.T) {
				f, url := newFakeKurra(t)
				cfg := fakeProviderConfig(url) + tc.hcl
				steps := []tfresource.TestStep{
					{Config: cfg},
					{
						PreConfig: func() { f.inject("GET", tc.readP, 503, "unavailable", -1) },
						Config:    cfg, PlanOnly: true,
						ExpectError: regexpMust(`503 unavailable`),
					},
				}
				if tc.readGoneRecreates {
					steps = append(steps, tfresource.TestStep{
						PreConfig: func() { f.clearFaults(); f.inject("GET", tc.readP, 404, "not_found", -1) },
						Config:    cfg, PlanOnly: true, ExpectNonEmptyPlan: true,
					})
				}
				steps = append(steps, tfresource.TestStep{PreConfig: f.clearFaults, Config: cfg, PlanOnly: true})
				tfresource.ParallelTest(t, tfresource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Steps: steps})
			})

			t.Run("delete fails", func(t *testing.T) {
				f, url := newFakeKurra(t)
				cfg := fakeProviderConfig(url) + tc.hcl
				tfresource.ParallelTest(t, tfresource.TestCase{
					ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
					Steps: []tfresource.TestStep{
						{Config: cfg},
						{
							PreConfig: func() { f.inject(tc.deleteM, tc.deleteP, 500, "internal", 1) },
							Config:    cfg, Destroy: true,
							ExpectError: regexpMust(`500 internal|Error (deleting|clearing)`),
						},
					},
				})
			})
		})
	}
}

// Resources whose every attribute forces replacement still implement Update
// (the framework requires it); it must refuse loudly if ever reached.
func TestReplaceOnlyResources_UpdateRefuses(t *testing.T) {
	ctors := map[string]func() resource.Resource{
		"image_advisory_exception": NewImageAdvisoryExceptionResource,
		"network_allowlist_entry":  NewNetworkAllowlistEntryResource,
		"org_membership":           NewOrgMembershipResource,
		"registry_allowlist_entry": NewRegistryAllowlistEntryResource,
		"service_principal_token":  NewServicePrincipalTokenResource,
		"token":                    NewTokenResource,
	}
	for name, newR := range ctors {
		t.Run(name, func(t *testing.T) {
			var resp resource.UpdateResponse
			newR().Update(context.Background(), resource.UpdateRequest{}, &resp)
			if !resp.Diagnostics.HasError() {
				t.Error("Update must report an error")
			}
		})
	}
}
