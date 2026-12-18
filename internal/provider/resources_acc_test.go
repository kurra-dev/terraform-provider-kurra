package provider

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Lifecycle tests for the remaining resources, against fakeKurra. See
// lifecycle_acc_test.go for what these cover and why.

func importIDFrom(addr string, parts ...string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs := s.RootModule().Resources[addr]
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if p == "id" {
				out = append(out, rs.Primary.ID)
			} else if v, ok := rs.Primary.Attributes[p]; ok {
				out = append(out, v)
			} else {
				out = append(out, p) // literal
			}
		}
		return strings.Join(out, "/"), nil
	}
}

func noneLeft(f *fakeKurra, coll string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		if n := len(f.coll[coll]); n != 0 {
			return fmt.Errorf("%d %s left after destroy", n, coll)
		}
		return nil
	}
}

func TestAccOrganization_importOnly(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(name string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_organization" "this" {
  id   = "org_1"
  name = %q
}
`, name)
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg("acme"), ExpectError: regexpMust(`kurra_organization cannot be created`)},
			{
				Config:             cfg("acme"),
				ResourceName:       "kurra_organization.this",
				ImportState:        true,
				ImportStateId:      "org_1",
				ImportStatePersist: true,
			},
			{
				Config: cfg("renamed"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_organization.this", "name", "renamed"),
				),
			},
		},
		CheckDestroy: orgSurvivesDestroy(f),
	})
}

// orgSurvivesDestroy: kurra has no endpoint to delete an organization, so
// destroying the resource must leave it alone (and not call anything).
func orgSurvivesDestroy(f *fakeKurra) resource.TestCheckFunc {
	return func(*terraform.State) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		if _, ok := f.coll["orgs"]["org_1"]; !ok {
			return fmt.Errorf("the organization disappeared on destroy")
		}
		for _, r := range f.requests {
			if r == "DELETE /api/v1/organizations/org_1" {
				return fmt.Errorf("destroy called a delete endpoint kurra does not have")
			}
		}
		return nil
	}
}

func TestAccTenant_lifecycle(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(name string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_tenant" "t" {
  organization_id = "org_1"
  name            = %q
  slug            = "staging"
}
`, name)
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg("Staging"), Check: resource.TestCheckResourceAttr("kurra_tenant.t", "name", "Staging")},
			{Config: cfg("Staging 2"), Check: resource.TestCheckResourceAttr("kurra_tenant.t", "name", "Staging 2")},
			{Config: cfg("Staging 2"), PlanOnly: true},
			{
				ResourceName:      "kurra_tenant.t",
				ImportState:       true,
				ImportStateIdFunc: importIDFrom("kurra_tenant.t", "organization_id", "id"),
				ImportStateVerify: true,
			},
		},
		CheckDestroy: noneLeft(f, "tenants"),
	})
}

// The slug is optional: kurra derives one, and an unset slug must not plan a
// replacement on the next run.
func TestAccTenant_derivedSlugAndGrantCreator(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(name string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_tenant" "t" {
  organization_id = "org_1"
  name            = %q
  grant_creator   = "admin"
}
`, name)
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg("Prod"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("kurra_tenant.t", "slug"),
					resource.TestCheckResourceAttr("kurra_tenant.t", "grant_creator", "admin"),
					func(*terraform.State) error {
						body := f.body("POST", "/api/v1/organizations/org_1/tenants")
						if _, sent := body["slug"]; sent {
							return fmt.Errorf("an unset slug must be omitted so kurra derives it: %v", body)
						}
						if body["grant_creator"] != "admin" {
							return fmt.Errorf("grant_creator not sent: %v", body)
						}
						return nil
					},
				),
			},
			{Config: cfg("Prod"), PlanOnly: true},
			{Config: cfg("Prod renamed"), Check: resource.TestCheckResourceAttr("kurra_tenant.t", "name", "Prod renamed")},
			{
				ResourceName:            "kurra_tenant.t",
				ImportState:             true,
				ImportStateIdFunc:       importIDFrom("kurra_tenant.t", "organization_id", "id"),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"grant_creator"}, // create-only; not recoverable
			},
		},
		CheckDestroy: noneLeft(f, "tenants"),
	})
}

func TestAccTenant_invalidGrantCreator(t *testing.T) {
	_, url := newFakeKurra(t)
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(url) + `
resource "kurra_tenant" "t" {
  organization_id = "org_1"
  name            = "x"
  grant_creator   = "owner"
}
`,
			ExpectError: regexpMust(`value must be one of`),
		}},
	})
}

func TestAccSettings_orgAndTenant(t *testing.T) {
	_, url := newFakeKurra(t)
	cfg := func(retention int) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_org_settings" "o" {
  organization_id = "org_1"
  settings        = jsonencode({ token_max_lifetime_days = %d })
}

resource "kurra_tenant_settings" "t" {
  tenant_id = "tenant_1"
  settings  = jsonencode({ delivery_mode = "proxy", nested = { a = 1 } })
}
`, retention)
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg(30)},
			{Config: cfg(30), PlanOnly: true}, // JSON round-trip is stable
			{Config: cfg(60), Check: resource.TestCheckResourceAttr("kurra_org_settings.o", "settings", `{"token_max_lifetime_days":60}`)},
			{ResourceName: "kurra_org_settings.o", ImportStateVerifyIdentifierAttribute: "organization_id", ImportState: true, ImportStateId: "org_1", ImportStateVerify: true},
			{ResourceName: "kurra_tenant_settings.t", ImportStateVerifyIdentifierAttribute: "tenant_id", ImportState: true, ImportStateId: "tenant_1", ImportStateVerify: true},
		},
	})
}

func TestAccRegistry_lifecycle(t *testing.T) {
	f, url := newFakeKurra(t)
	mirror := func(display, settings string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_registry" "npm" {
  tenant_id      = "tenant_1"
  ecosystem      = "npm"
  kind           = "mirror"
  slug           = "npmjs"
  display_name   = %q
  upstream_url   = "https://registry.npmjs.org"
  retention_days = 60
  %s
}

resource "kurra_registry" "pypi" {
  tenant_id = "tenant_1"
  ecosystem = "pypi"
  kind      = "hosted"
  slug      = "internal"
  settings  = jsonencode({ attestations = "require-valid" })
}
`, display, settings)
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: mirror("NPM", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_registry.npm", "state", "active"),
					resource.TestCheckResourceAttr("kurra_registry.npm", "addressing", "path"),
					resource.TestCheckResourceAttr("kurra_registry.npm", "retention_days", "60"),
					resource.TestCheckNoResourceAttr("kurra_registry.npm", "strict_mode"),
					resource.TestCheckResourceAttr("kurra_registry.pypi", "strict_mode", "true"),
					resource.TestCheckResourceAttr("kurra_registry.pypi", "display_name", "internal"),
					resource.TestCheckResourceAttr("kurra_registry.pypi", "settings", `{"attestations":"require-valid"}`),
				),
			},
			{Config: mirror("NPM", ""), PlanOnly: true},
			{
				// settings added in place, and display_name changed; no recreate.
				Config: mirror("NPM mirror", `settings = jsonencode({ delivery_mode = "redirect" })`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_registry.npm", "display_name", "NPM mirror"),
					resource.TestCheckResourceAttr("kurra_registry.npm", "settings", `{"delivery_mode":"redirect"}`),
					func(*terraform.State) error {
						f.mu.Lock()
						defer f.mu.Unlock()
						if n := len(f.coll["registries"]); n != 2 {
							return fmt.Errorf("update recreated a registry: %d registries", n)
						}
						return nil
					},
				),
			},
			{Config: mirror("NPM mirror", `settings = jsonencode({ delivery_mode = "redirect" })`), PlanOnly: true},
			{
				ResourceName:      "kurra_registry.npm",
				ImportState:       true,
				ImportStateIdFunc: importIDFrom("kurra_registry.npm", "tenant_id", "id"),
				ImportStateVerify: true,
			},
		},
	})
}

// A hostname-addressed registry can be created from a hostname alone (kurra
// derives the slug), and changing the hostname later makes the new host the
// primary in place, without recreating the registry.
func TestAccRegistry_hostname(t *testing.T) {
	_, url := newFakeKurra(t)
	cfg := func(hostname string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_registry" "docker" {
  tenant_id = "tenant_1"
  ecosystem = "docker"
  kind      = "hosted"
  hostname  = %q
}
`, hostname)
	}
	var id string
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg("docker.example.com"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_registry.docker", "slug", "docker-example-com"),
					resource.TestCheckResourceAttr("kurra_registry.docker", "addressing", "hostname"),
					resource.TestCheckResourceAttr("kurra_registry.docker", "hostname", "docker.example.com"),
					resource.TestCheckResourceAttr("kurra_registry.docker", "hostnames.#", "2"),
					resource.TestCheckResourceAttr("kurra_registry.docker", "hostnames.0", "docker.example.com"),
					resource.TestCheckResourceAttrWith("kurra_registry.docker", "id", func(v string) error { id = v; return nil }),
				),
			},
			{Config: cfg("docker.example.com"), PlanOnly: true},
			{
				Config: cfg("images.example.org"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_registry.docker", "hostname", "images.example.org"),
					resource.TestCheckResourceAttr("kurra_registry.docker", "hostnames.#", "3"),
					resource.TestCheckResourceAttr("kurra_registry.docker", "hostnames.0", "images.example.org"),
					resource.TestCheckResourceAttrWith("kurra_registry.docker", "id", func(v string) error {
						if v != id {
							return fmt.Errorf("changing the hostname recreated the registry: %s -> %s", id, v)
						}
						return nil
					}),
				),
			},
		},
	})
}

func TestAccRegistry_invalidEcosystem(t *testing.T) {
	_, url := newFakeKurra(t)
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(url) + `
resource "kurra_registry" "x" {
  tenant_id = "tenant_1"
  ecosystem = "cobol"
  kind      = "hosted"
  slug      = "x"
}
`,
			ExpectError: regexpMust(`value must be one of`),
		}},
	})
}

func TestAccRegistry_removedRemotelyIsDropped(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := fakeProviderConfig(url) + `
resource "kurra_registry" "r" {
  tenant_id = "tenant_1"
  ecosystem = "npm"
  kind      = "hosted"
  slug      = "r"
}
`
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg},
			{
				// A registry removed outside Terraform is no longer active, so
				// the refresh drops it from state and the plan recreates it.
				PreConfig: func() {
					f.mu.Lock()
					defer f.mu.Unlock()
					for _, m := range f.coll["registries"] {
						m["state"] = "removed"
					}
				},
				Config:             cfg,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestAccRegistryAllowlistEntry_lifecycle(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := fakeProviderConfig(url) + `
resource "kurra_registry_allowlist_entry" "e" {
  tenant_id   = "tenant_1"
  registry_id = "reg_9"
  cidr        = "10.0.0.0/8"
}
`
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg},
			{Config: cfg, PlanOnly: true},
			{
				ResourceName:                         "kurra_registry_allowlist_entry.e",
				ImportStateVerifyIdentifierAttribute: "cidr",
				ImportState:                          true,
				ImportStateId:                        "tenant_1/reg_9/10.0.0.0/8",
				ImportStateVerify:                    true,
			},
		},
		CheckDestroy: noneLeft(f, "regallow"),
	})
}

func TestAccNetworkAllowlistEntry_lifecycle(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(desc string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_network_allowlist_entry" "e" {
  organization_id = "org_1"
  prefix          = "10.1.0.0/16"
  description     = %q
}
`, desc)
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg("corp"), Check: resource.TestCheckResourceAttrSet("kurra_network_allowlist_entry.e", "created_by")},
			{Config: cfg("corp"), PlanOnly: true},
			{Config: cfg("corp vpn")}, // replaced: kurra has no update endpoint
			{
				ResourceName:      "kurra_network_allowlist_entry.e",
				ImportState:       true,
				ImportStateIdFunc: importIDFrom("kurra_network_allowlist_entry.e", "organization_id", "id"),
				ImportStateVerify: true,
			},
		},
		CheckDestroy: noneLeft(f, "netallow"),
	})
}

func TestAccOrgMembership_lifecycle(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(role string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_org_membership" "m" {
  organization_id = "org_1"
  user_id         = "user_7"
  role            = %q
}
`, role)
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg("viewer"), Check: resource.TestCheckResourceAttr("kurra_org_membership.m", "role", "viewer")},
			{Config: cfg("owner"), Check: resource.TestCheckResourceAttr("kurra_org_membership.m", "role", "owner")},
			{
				ResourceName:                         "kurra_org_membership.m",
				ImportStateVerifyIdentifierAttribute: "user_id",
				ImportState:                          true,
				ImportStateId:                        "org_1/user_7",
				ImportStateVerify:                    true,
			},
		},
		CheckDestroy: noneLeft(f, "memberships"),
	})
}

func TestAccOrgMembership_rejectsUnknownRole(t *testing.T) {
	_, url := newFakeKurra(t)
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(url) + `
resource "kurra_org_membership" "m" {
  organization_id = "org_1"
  user_id         = "user_7"
  role            = "admin"
}
`,
			ExpectError: regexpMust(`value must be one of`),
		}},
	})
}

func TestAccRole_lifecycle(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(perms string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_role" "r" {
  tenant_id   = "tenant_1"
  name        = "ci-publisher"
  description = "CI"
  permissions = %s
}
`, perms)
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg(`["npm:pull"]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_role.r", "permissions.#", "1"),
					resource.TestCheckResourceAttr("kurra_role.r", "is_system", "false"),
				),
			},
			{Config: cfg(`["npm:pull"]`), PlanOnly: true},
			{Config: cfg(`["npm:pull", "oci:publish"]`), Check: resource.TestCheckResourceAttr("kurra_role.r", "permissions.#", "2")},
			{
				ResourceName:      "kurra_role.r",
				ImportState:       true,
				ImportStateIdFunc: importIDFrom("kurra_role.r", "tenant_id", "id"),
				ImportStateVerify: true,
			},
		},
		CheckDestroy: noneLeft(f, "roles"),
	})
}

func TestAccLicensePolicy_lifecycle(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(mode, exprs string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_license_policy" "p" {
  tenant_id   = "tenant_1"
  mode        = %q
  expressions = %s
}
`, mode, exprs)
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg("deny", `["GPL-3.0-only"]`), Check: resource.TestCheckResourceAttr("kurra_license_policy.p", "updated_by", "user_1")},
			{Config: cfg("deny", `["GPL-3.0-only"]`), PlanOnly: true},
			{Config: cfg("allow", `["MIT", "Apache-2.0"]`), Check: resource.TestCheckResourceAttr("kurra_license_policy.p", "expressions.#", "2")},
			{ResourceName: "kurra_license_policy.p", ImportStateVerifyIdentifierAttribute: "tenant_id", ImportState: true, ImportStateId: "tenant_1", ImportStateVerify: true},
		},
		CheckDestroy: noneLeft(f, "license"),
	})
}

func TestAccUpstreamCredential_writeOnlySecret(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(secret, version string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_upstream_credential" "c" {
  tenant_id      = "tenant_1"
  name           = "npm-token"
  scheme         = "bearer"
  secret         = %q
  secret_version = %q

  allowed_upstreams = ["https://registry.npmjs.org/"]
}
`, secret, version)
	}
	sentSecret := func(want string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			for _, s := range f.coll["credsecret"] {
				if s["secret"] != want {
					return fmt.Errorf("kurra holds secret %v, want %q", s["secret"], want)
				}
			}
			return nil
		}
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg("s3cret", "1"),
				Check: resource.ComposeAggregateTestCheckFunc(
					sentSecret("s3cret"),
					resource.TestCheckNoResourceAttr("kurra_upstream_credential.c", "secret"), // write-only: never in state
				),
			},
			{Config: cfg("s3cret", "1"), PlanOnly: true},
			// Changing only the write-only secret is invisible to Terraform...
			{Config: cfg("other", "1"), PlanOnly: true},
			// ...until secret_version changes, which rotates it in place.
			{Config: cfg("other", "2"), Check: sentSecret("other")},
			{
				ResourceName:            "kurra_upstream_credential.c",
				ImportState:             true,
				ImportStateIdFunc:       importIDFrom("kurra_upstream_credential.c", "tenant_id", "id"),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"secret", "secret_version"},
			},
		},
		CheckDestroy: noneLeft(f, "creds"),
	})
}

func TestAccBucket_staticAndAssumeRole(t *testing.T) {
	f, url := newFakeKurra(t)
	static := func(public string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_bucket" "b" {
  tenant_id         = "tenant_1"
  bucket            = "artifacts"
  region            = "us-east-1"
  auth_mode         = "static"
  endpoint          = "http://rustfs:9000"
  force_path_style  = true
  access_key_id     = "AKIA"
  secret_access_key = "topsecret"
  %s
}
`, public)
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: static(""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_bucket.b", "can_presign", "true"),
					resource.TestCheckResourceAttr("kurra_bucket.b", "has_content", "false"),
					resource.TestCheckNoResourceAttr("kurra_bucket.b", "secret_access_key"),
					func(*terraform.State) error {
						f.mu.Lock()
						defer f.mu.Unlock()
						if got := f.coll["bucketsecret"]["tenant_1"]["secret"]; got != "topsecret" {
							return fmt.Errorf("kurra received secret %v", got)
						}
						return nil
					},
				),
			},
			{Config: static(""), PlanOnly: true},
			{
				Config: static(`public_endpoint = "https://storage.example.com"`),
				Check:  resource.TestCheckResourceAttr("kurra_bucket.b", "public_endpoint", "https://storage.example.com"),
			},
			{
				ResourceName:                         "kurra_bucket.b",
				ImportStateVerifyIdentifierAttribute: "tenant_id",
				ImportState:                          true,
				ImportStateId:                        "tenant_1",
				ImportStateVerify:                    true,
				ImportStateVerifyIgnore:              []string{"secret_access_key"},
			},
			{
				Config: fakeProviderConfig(url) + `
resource "kurra_bucket" "b" {
  tenant_id = "tenant_1"
  bucket    = "artifacts"
  region    = "us-east-1"
  auth_mode = "assume_role"
  role_arn  = "arn:aws:iam::123456789012:role/kurra"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_bucket.b", "external_id", "ext-123"),
					resource.TestCheckResourceAttr("kurra_bucket.b", "trust_policy", "{trust}"),
					resource.TestCheckResourceAttr("kurra_bucket.b", "can_presign", "false"),
				),
			},
		},
		CheckDestroy: noneLeft(f, "buckets"),
	})
}

func TestAccSSOConnection_oidcLifecycle(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(name, enabled, secret, version, extra string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_sso_connection" "s" {
  organization_id            = "org_1"
  protocol                   = "oidc"
  name                       = %q
  enabled                    = %s
  oidc_issuer                = "https://idp.example.com"
  oidc_client_id             = "client"
  oidc_client_secret         = %q
  oidc_client_secret_version = %q
  %s
}
`, name, enabled, secret, version, extra)
	}
	secretOnKurra := func(want string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			for _, s := range f.coll["ssosecret"] {
				if s["secret"] != want {
					return fmt.Errorf("kurra holds secret %v, want %q", s["secret"], want)
				}
			}
			return nil
		}
	}
	const noExtra = ""
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg("Okta", "true", "shh", "1", noExtra),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("kurra_sso_connection.s", "id"),
					resource.TestCheckResourceAttr("kurra_sso_connection.s", "status", "active"),
					resource.TestCheckResourceAttr("kurra_sso_connection.s", "has_client_secret", "true"),
					resource.TestCheckResourceAttrSet("kurra_sso_connection.s", "callback_url"),
					resource.TestCheckResourceAttr("kurra_sso_connection.s", "oidc_scopes.#", "2"), // kurra's defaults, read back
					resource.TestCheckNoResourceAttr("kurra_sso_connection.s", "oidc_client_secret"),
					secretOnKurra("shh"),
				),
			},
			{Config: cfg("Okta", "true", "shh", "1", noExtra), PlanOnly: true},
			{
				// name and enabled change in place.
				Config: cfg("Okta (disabled)", "false", "shh", "1", noExtra),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_sso_connection.s", "name", "Okta (disabled)"),
					resource.TestCheckResourceAttr("kurra_sso_connection.s", "status", "disabled"),
					func(*terraform.State) error {
						if n := len(f.requestsMatching("POST /api/v1/organizations/org_1/sso-connections")); n != 1 {
							return fmt.Errorf("update recreated the connection: %d creates", n)
						}
						return nil
					},
				),
			},
			{
				// A changed secret alone is invisible; bumping the version rotates it.
				Config: cfg("Okta (disabled)", "false", "rotated", "1", noExtra), PlanOnly: true,
			},
			{
				Config: cfg("Okta (disabled)", "false", "rotated", "2", noExtra),
				Check:  secretOnKurra("rotated"),
			},
			{Config: cfg("Okta (disabled)", "false", "rotated", "2", noExtra), PlanOnly: true},
			{
				ResourceName:            "kurra_sso_connection.s",
				ImportState:             true,
				ImportStateIdFunc:       importIDFrom("kurra_sso_connection.s", "organization_id", "id"),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"oidc_client_secret", "oidc_client_secret_version"},
			},
		},
		CheckDestroy: noneLeft(f, "sso"),
	})
}

func TestAccSSOConnection_samlFromMetadata(t *testing.T) {
	_, url := newFakeKurra(t)
	cfg := func(xml string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_sso_connection" "s" {
  organization_id       = "org_1"
  protocol              = "saml"
  name                  = "ADFS"
  saml_idp_metadata_xml = %q
}
`, xml)
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				// kurra reads the sign-in URL, entity id and certificate out of the
				// metadata, so those computed values must be accepted, not drift.
				Config: cfg("<EntityDescriptor/>"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_sso_connection.s", "saml_idp_sso_url", "https://idp.example.com/from-metadata"),
					resource.TestCheckResourceAttrSet("kurra_sso_connection.s", "saml_idp_cert_expires_at"),
					resource.TestCheckResourceAttrSet("kurra_sso_connection.s", "acs_url"),
					resource.TestCheckResourceAttrSet("kurra_sso_connection.s", "metadata_url"),
					resource.TestCheckResourceAttr("kurra_sso_connection.s", "has_client_secret", "false"),
				),
			},
			{Config: cfg("<EntityDescriptor/>"), PlanOnly: true},
			{Config: cfg("<EntityDescriptor><!-- new --></EntityDescriptor>")},
			{
				ResourceName:            "kurra_sso_connection.s",
				ImportState:             true,
				ImportStateIdFunc:       importIDFrom("kurra_sso_connection.s", "organization_id", "id"),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"saml_idp_metadata_xml"},
			},
		},
	})
}

func TestAccSSOConnection_protocolCannotChange(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(protocol string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_sso_connection" "s" {
  organization_id    = "org_1"
  protocol           = %q
  name               = "x"
  oidc_issuer        = "https://idp.example.com"
  oidc_client_id     = "c"
  oidc_client_secret = "s"
}
`, protocol)
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg("oidc")},
			{
				// protocol is the one thing kurra can't PATCH, so it replaces.
				Config: cfg("saml"),
				Check: func(*terraform.State) error {
					if n := len(f.requestsMatching("POST /api/v1/organizations/org_1/sso-connections")); n != 2 {
						return fmt.Errorf("expected a replacement (2 creates), got %d", n)
					}
					return nil
				},
			},
		},
	})
}

func TestAccSSOBinding_lifecycle(t *testing.T) {
	f, url := newFakeKurra(t)
	// catchAll is the body of the tenant_1 catch-all binding's optional
	// attribute/value lines: empty for a catch-all.
	cfg := func(value, role, catchAll string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_sso_connection" "s" {
  organization_id    = "org_1"
  protocol           = "oidc"
  name               = "Okta"
  oidc_issuer        = "https://idp.example.com"
  oidc_client_id     = "c"
  oidc_client_secret = "s"
}

resource "kurra_sso_binding" "platform" {
  organization_id = "org_1"
  connection_id   = kurra_sso_connection.s.id
  attribute       = "groups"
  value           = %q
  tenant_id       = "tenant_1"
  role            = %q
}

resource "kurra_sso_binding" "platform_prod" {
  organization_id = "org_1"
  connection_id   = kurra_sso_connection.s.id
  attribute       = "groups"
  value           = %q
  tenant_id       = "tenant_2"
  role            = "reader"
}

resource "kurra_sso_binding" "everyone" {
  organization_id = "org_1"
  connection_id   = kurra_sso_connection.s.id
  tenant_id       = "tenant_1"
  role            = "reader"
  %s
}
`, value, role, value, catchAll)
	}
	bindings := func() int {
		f.mu.Lock()
		defer f.mu.Unlock()
		return len(f.coll["ssorules"])
	}
	created := func() int {
		return len(f.requestsMatching("POST /api/v1/organizations/org_1/sso-connections/sso_1/bindings"))
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg("platform", "publisher", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("kurra_sso_binding.platform", "connection_id", "kurra_sso_connection.s", "id"),
					resource.TestCheckResourceAttr("kurra_sso_binding.platform", "catch_all", "false"),
					resource.TestCheckResourceAttr("kurra_sso_binding.platform", "position", "1"),
					resource.TestCheckResourceAttrSet("kurra_sso_binding.platform_prod", "id"),
					resource.TestCheckResourceAttr("kurra_sso_binding.everyone", "catch_all", "true"),
					resource.TestCheckResourceAttr("kurra_sso_binding.everyone", "position", "0"),
					resource.TestCheckNoResourceAttr("kurra_sso_binding.everyone", "attribute"),
					func(*terraform.State) error {
						if n := bindings(); n != 3 {
							return fmt.Errorf("%d bindings, want 3: one per tenant and the catch-all", n)
						}
						return nil
					},
				),
			},
			{Config: cfg("platform", "publisher", ""), PlanOnly: true},
			{
				// Role and value change in place.
				Config: cfg("platform-eng", "reader", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_sso_binding.platform", "role", "reader"),
					resource.TestCheckResourceAttr("kurra_sso_binding.platform", "value", "platform-eng"),
					func(*terraform.State) error {
						if n := created(); n != 3 {
							return fmt.Errorf("an in-place change recreated a binding: %d creates", n)
						}
						return nil
					},
				),
			},
			{
				// A catch-all that gains an attribute and value is a different binding: replaced.
				Config: cfg("platform-eng", "reader", `attribute = "groups"
  value     = "everyone"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_sso_binding.everyone", "catch_all", "false"),
					resource.TestCheckResourceAttr("kurra_sso_binding.everyone", "position", "2"),
					func(*terraform.State) error {
						if n := created(); n != 4 {
							return fmt.Errorf("the catch-all was not replaced: %d creates", n)
						}
						return nil
					},
				),
			},
			{
				ResourceName:      "kurra_sso_binding.platform",
				ImportState:       true,
				ImportStateIdFunc: importIDFrom("kurra_sso_binding.platform", "organization_id", "connection_id", "id"),
				ImportStateVerify: true,
				// position moves as other bindings come and go; it is read back, not compared.
				ImportStateVerifyIgnore: []string{"position"},
			},
		},
		CheckDestroy: noneLeft(f, "ssorules"),
	})
}
