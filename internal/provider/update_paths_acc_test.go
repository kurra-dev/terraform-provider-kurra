package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// In-place update behaviour for the resources that support it, including the
// attribute-removal cases (a removed optional attribute must be cleared on
// kurra, not left behind) and update failures (state stays at the old value so
// the next apply retries).

func TestAccUpdate_registryAttributes(t *testing.T) {
	f, url := newFakeKurra(t)
	hosted := func(body string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_registry" "h" {
  tenant_id = "tenant_1"
  ecosystem = "npm"
  kind      = "hosted"
  slug      = "internal"
  %s
}
`, body)
	}
	patched := func(key string, want any) resource.TestCheckFunc {
		return func(*terraform.State) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			for _, r := range f.coll["registries"] {
				if v, ok := r[key]; ok && v == want {
					return nil
				}
			}
			return fmt.Errorf("no registry has %s = %v", key, want)
		}
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: hosted(`retention_days = 10`), Check: resource.TestCheckResourceAttr("kurra_registry.h", "strict_mode", "true")},
			{
				Config: hosted(`retention_days = 90
  strict_mode    = false
  display_name   = "Internal"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_registry.h", "strict_mode", "false"),
					resource.TestCheckResourceAttr("kurra_registry.h", "retention_days", "90"),
					resource.TestCheckResourceAttr("kurra_registry.h", "display_name", "Internal"),
					patched("strict_mode", false),
				),
			},
			{
				// settings added then removed again: removal sends an empty object.
				Config: hosted(`retention_days = 90
  strict_mode    = false
  display_name   = "Internal"
  settings       = jsonencode({ attestations = "accept" })`),
				Check: resource.TestCheckResourceAttr("kurra_registry.h", "settings", `{"attestations":"accept"}`),
			},
			{
				Config: hosted(`retention_days = 90
  strict_mode    = false
  display_name   = "Internal"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("kurra_registry.h", "settings"),
					func(*terraform.State) error {
						f.mu.Lock()
						defer f.mu.Unlock()
						for _, r := range f.coll["registries"] {
							if s, _ := r["settings"].(map[string]any); len(s) != 0 {
								return fmt.Errorf("settings not cleared on kurra: %v", s)
							}
						}
						return nil
					},
				),
			},
		},
	})
}

func TestAccUpdate_registryCredentialAttachAndDetach(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(cred string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_upstream_credential" "c" {
  tenant_id = "tenant_1"
  name      = "hub"
  scheme    = "basic"
  username  = "bot"
  secret    = "pw"

  allowed_upstreams = ["https://registry-1.docker.io/"]
}

resource "kurra_registry" "m" {
  tenant_id    = "tenant_1"
  ecosystem    = "docker"
  kind         = "mirror"
  slug         = "hub"
  upstream_url = "https://registry-1.docker.io"
  %s
}
`, cred)
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg(""), Check: resource.TestCheckNoResourceAttr("kurra_registry.m", "upstream_credential_id")},
			{
				Config: cfg(`upstream_credential_id = kurra_upstream_credential.c.id`),
				Check:  resource.TestCheckResourceAttrPair("kurra_registry.m", "upstream_credential_id", "kurra_upstream_credential.c", "id"),
			},
			{
				// Unsetting it sends the explicit empty string that detaches it.
				Config: cfg(""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("kurra_registry.m", "upstream_credential_id"),
					func(*terraform.State) error {
						f.mu.Lock()
						defer f.mu.Unlock()
						for _, r := range f.coll["registries"] {
							if _, still := r["upstream_credential_id"]; still {
								return fmt.Errorf("credential still attached on kurra: %v", r["upstream_credential_id"])
							}
						}
						return nil
					},
				),
			},
			{Config: cfg(""), PlanOnly: true},
		},
	})
}

func TestAccUpdate_upstreamCredentialAttributes(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(body string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_upstream_credential" "c" {
  tenant_id = "tenant_1"
  secret    = "pw"
  %s

  allowed_upstreams = ["https://registry-1.docker.io/"]
}
`, body)
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg(`name = "hub"
  scheme      = "basic"
  username    = "bot"
  description = "docker hub"`)},
			{
				Config: cfg(`name = "hub-2"
  scheme      = "basic"
  username    = "bot2"
  description = "renamed"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_upstream_credential.c", "name", "hub-2"),
					resource.TestCheckResourceAttr("kurra_upstream_credential.c", "username", "bot2"),
					resource.TestCheckResourceAttr("kurra_upstream_credential.c", "description", "renamed"),
				),
			},
			{
				// Removing description/username clears them on kurra rather than
				// leaving the old values behind.
				Config: cfg(`name = "hub-2"
  scheme = "bearer"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_upstream_credential.c", "scheme", "bearer"),
					func(*terraform.State) error {
						f.mu.Lock()
						defer f.mu.Unlock()
						for _, m := range f.coll["creds"] {
							if m["username"] != "" || m["description"] != "" {
								return fmt.Errorf("not cleared: username=%q description=%q", m["username"], m["description"])
							}
						}
						return nil
					},
				),
			},
			{Config: cfg(`name = "hub-2"
  scheme = "bearer"`), PlanOnly: true},
		},
	})
}

func TestAccUpdate_settingsResources(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(org, tenant string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_org_settings" "o" {
  organization_id = "org_1"
  settings        = jsonencode(%s)
}

resource "kurra_tenant_settings" "t" {
  tenant_id = "tenant_1"
  settings  = jsonencode(%s)
}
`, org, tenant)
	}
	stored := func(key string) map[string]any {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.coll["settings"][key]
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg(`{ a = 1, b = 2 }`, `{ delivery_mode = "proxy", keep = true }`)},
			{
				Config: cfg(`{ a = 5 }`, `{ delivery_mode = "redirect" }`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_tenant_settings.t", "settings", `{"delivery_mode":"redirect"}`),
					func(*terraform.State) error {
						// Update replaces the map wholesale: dropped keys are gone.
						if got := stored("tenant-settings/tenant_1"); len(got) != 1 || got["delivery_mode"] != "redirect" {
							return fmt.Errorf("tenant settings on kurra = %v", got)
						}
						if got := stored("org-settings/org_1"); len(got) != 1 || got["a"] != float64(5) {
							return fmt.Errorf("org settings on kurra = %v", got)
						}
						return nil
					},
				),
			},
			{Config: cfg(`{ a = 5 }`, `{ delivery_mode = "redirect" }`), PlanOnly: true},
			{
				// Drift: kurra's own override map changed out of band.
				PreConfig: func() {
					f.mu.Lock()
					defer f.mu.Unlock()
					f.coll["settings"]["tenant-settings/tenant_1"] = map[string]any{"delivery_mode": "proxy"}
				},
				Config: cfg(`{ a = 5 }`, `{ delivery_mode = "redirect" }`), PlanOnly: true, ExpectNonEmptyPlan: true,
			},
		},
		// Destroy resets both maps to empty (kurra has no DELETE for settings).
		CheckDestroy: func(*terraform.State) error {
			for _, k := range []string{"org-settings/org_1", "tenant-settings/tenant_1"} {
				if got := stored(k); len(got) != 0 {
					return fmt.Errorf("%s not cleared on destroy: %v", k, got)
				}
			}
			return nil
		},
	})
}

func TestAccUpdate_roleAndTenantAndOrgFailuresKeepState(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(role, tenant, org, tsettings, osettings string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_role" "r" {
  tenant_id   = "tenant_1"
  name        = %q
  permissions = ["npm:pull"]
}

resource "kurra_tenant" "t" {
  organization_id = "org_1"
  name            = %q
  slug            = "t"
}

resource "kurra_organization" "o" {
  id   = "org_1"
  name = %q
}

resource "kurra_tenant_settings" "ts" {
  tenant_id = "tenant_1"
  settings  = jsonencode({ v = %q })
}

resource "kurra_org_settings" "os" {
  organization_id = "org_1"
  settings        = jsonencode({ v = %q })
}
`, role, tenant, org, tsettings, osettings)
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// The organization is import-only, so seed it first.
			{Config: cfg("r1", "T1", "acme", "a", "a"), ExpectError: regexpMust(`kurra_organization cannot be created`)},
			{
				Config: cfg("r1", "T1", "acme", "a", "a"), ResourceName: "kurra_organization.o",
				ImportState: true, ImportStateId: "org_1", ImportStatePersist: true,
			},
			{Config: cfg("r1", "T1", "acme", "a", "a")},
			{
				PreConfig: func() {
					f.inject("PUT", "/roles/", 500, "internal", 1)
					f.inject("PUT", "/organizations/org_1/tenants/", 500, "internal", 1)
					f.inject("PUT", "/organizations/org_1", 500, "internal", 1) // organization rename; matches only the exact path below
					f.inject("PUT", "/tenants/tenant_1/settings", 500, "internal", 1)
					f.inject("PUT", "/organizations/org_1/settings", 500, "internal", 1)
				},
				Config:      cfg("r2", "T2", "acme2", "b", "b"),
				ExpectError: regexpMust(`500 internal`),
			},
			{
				PreConfig: f.clearFaults,
				Config:    cfg("r2", "T2", "acme2", "b", "b"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_role.r", "name", "r2"),
					resource.TestCheckResourceAttr("kurra_tenant.t", "name", "T2"),
					resource.TestCheckResourceAttr("kurra_organization.o", "name", "acme2"),
				),
			},
		},
	})
}

func TestAccUpdate_organizationGoneAndDestroyIsStateOnly(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := fakeProviderConfig(url) + `
resource "kurra_organization" "o" {
  id   = "org_1"
  name = "acme"
}
`
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg, ExpectError: regexpMust(`cannot be created`)},
			{Config: cfg, ResourceName: "kurra_organization.o", ImportState: true, ImportStateId: "org_1", ImportStatePersist: true},
			{
				PreConfig: func() { f.inject("GET", "/organizations/org_1", 404, "not_found", -1) },
				Config:    cfg, PlanOnly: true, ExpectNonEmptyPlan: true,
			},
			{
				PreConfig: f.clearFaults,
				Config:    cfg, PlanOnly: true,
			},
			{
				// kurra has no organization delete: destroy succeeds without
				// calling anything, even when every delete would fail.
				PreConfig: func() { f.inject("DELETE", "/api/v1/", 500, "internal", -1) },
				Config:    cfg, Destroy: true,
			},
			{
				PreConfig: f.clearFaults,
				Config:    cfg, PlanOnly: true, ExpectNonEmptyPlan: true, // gone from state: would need a re-import
			},
		},
		CheckDestroy: orgSurvivesDestroy(f),
	})
}

func TestAccImport_samlConnectionWithExplicitFields(t *testing.T) {
	_, url := newFakeKurra(t)
	cfg := fakeProviderConfig(url) + `
resource "kurra_sso_connection" "s" {
  organization_id    = "org_1"
  protocol           = "saml"
  name               = "ADFS"
  default_tenant_id  = "tenant_1"
  default_role       = "publisher"
  saml_idp_sso_url   = "https://idp.example.com/sso"
  saml_idp_entity_id = "https://idp.example.com"
  saml_idp_cert_pem  = "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----"
  saml_sp_entity_id  = "https://kurra.example.com"
}
`
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_sso_connection.s", "saml_idp_entity_id", "https://idp.example.com"),
					resource.TestCheckResourceAttr("kurra_sso_connection.s", "saml_sp_entity_id", "https://kurra.example.com"),
					resource.TestCheckResourceAttr("kurra_sso_connection.s", "default_role", "publisher"),
				),
			},
			{Config: cfg, PlanOnly: true},
			{
				ResourceName:      "kurra_sso_connection.s",
				ImportState:       true,
				ImportStateIdFunc: importIDFrom("kurra_sso_connection.s", "organization_id", "id"),
				ImportStateVerify: true,
			},
		},
	})
}
