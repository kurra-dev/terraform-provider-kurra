package provider

import (
	"fmt"
	"net"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Failure-path behaviour: how API errors reach the user, which errors are
// swallowed (a 404 on delete), and what a refresh does when the remote
// object is gone or the API is down.

// validToken0 is the token fakeProviderConfig configures.
var validToken0 = "kurra_" + strings.Repeat("0", 64)

const spConfig = `
resource "kurra_service_principal" "sp" {
  tenant_id = "tenant_1"
  name      = "ci"
  role      = "publisher"
}
`

func TestAccErrors_createSurfacesAPIErrorCodes(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		code    string
		pattern string
	}{
		{"forbidden", 403, "permission_escalation", `403 permission_escalation`},
		{"conflict", 409, "conflict", `409 conflict`},
		{"unauthorized", 401, "unauthorized", `401 unauthorized`},
		{"server error", 500, "internal", `500 internal`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, url := newFakeKurra(t)
			f.inject("POST", "/service-principals", tc.status, tc.code, -1)
			resource.ParallelTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{{
					Config:      fakeProviderConfig(url) + spConfig,
					ExpectError: regexpMust(`Error creating kurra_service_principal(?s:.*)` + tc.pattern),
				}},
			})
		})
	}
}

// A kurra validation_error with per-field details points Terraform at the
// offending argument instead of one opaque message.
func TestAccErrors_validationDetailsBecomeAttributeErrors(t *testing.T) {
	f, url := newFakeKurra(t)
	ft := f.inject("PUT", "/bucket", 422, "validation_error", -1)
	ft.details = []map[string]any{
		{"field": "role_arn", "message": "role_arn is required for assume_role"},
		{"field": "region", "message": "region is not a known AWS region"},
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(url) + `
resource "kurra_bucket" "b" {
  tenant_id = "tenant_1"
  bucket    = "artifacts"
  region    = "nowhere-1"
  auth_mode = "assume_role"
}
`,
			ExpectError: regexpMust(`(?s)role_arn is required for assume_role.*region is not a known AWS region|region is not a known AWS region.*role_arn is required for assume_role`),
		}},
	})
}

func TestAccErrors_registryFieldErrorIsAttributeScoped(t *testing.T) {
	f, url := newFakeKurra(t)
	ft := f.inject("POST", "/registries", 422, "validation_error", -1)
	ft.details = []map[string]any{{"field": "upstream_url", "message": "upstream_url resolves to a private address"}}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(url) + `
resource "kurra_registry" "r" {
  tenant_id    = "tenant_1"
  ecosystem    = "npm"
  kind         = "mirror"
  slug         = "internal"
  upstream_url = "http://10.0.0.5"
}
`,
			// Terraform prints "with kurra_registry.r, ... on ... line N" and the
			// attribute detail only for an attribute-scoped diagnostic.
			ExpectError: regexpMust(`(?s)upstream_url resolves to a private address`),
		}},
	})
}

// An object deleted outside Terraform disappears from state on refresh and
// is planned for re-creation, for every resource whose Read maps 404 to that.
func TestAccErrors_deletedRemotelyIsRecreated(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := fakeProviderConfig(url) + spConfig + `
resource "kurra_service_principal_token" "tok" {
  tenant_id            = "tenant_1"
  service_principal_id = kurra_service_principal.sp.id
  name                 = "deploy"
  permissions          = ["npm:pull"]
  registry_scope       = "all"
}

resource "kurra_token" "tok" {
  name        = "admin-ci"
  permissions = ["npm:pull"]
}

resource "kurra_workload_identity_trust_policy" "p" {
  organization_id      = "org_1"
  provider_name        = "github_actions"
  repository           = "acme/*"
  ref                  = "refs/heads/main"
  tenant_id            = "tenant_1"
  service_principal_id = kurra_service_principal.sp.id
  permissions          = ["npm:pull"]
  registry_scope       = "all"
}
`
	wipe := func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.sps = map[string]map[string]any{}
		f.tokens = map[string]map[string]any{}
		f.policies = map[string]map[string]any{}
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg},
			{PreConfig: wipe, Config: cfg, PlanOnly: true, ExpectNonEmptyPlan: true},
			{Config: cfg, Check: resource.TestCheckResourceAttrSet("kurra_service_principal.sp", "id")}, // re-created cleanly
		},
	})
}

// kurra is the source of truth for destroy: an object that is already gone
// must not fail the destroy.
func TestAccErrors_deleteOfAlreadyGoneObjectSucceeds(t *testing.T) {
	f, url := newFakeKurra(t)
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: fakeProviderConfig(url) + spConfig},
			{
				PreConfig: func() { f.inject("DELETE", "/service-principals/", 404, "not_found", -1) },
				Config:    fakeProviderConfig(url) + spConfig,
				Destroy:   true,
			},
		},
	})
}

func TestAccErrors_deleteFailureIsReported(t *testing.T) {
	f, url := newFakeKurra(t)
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: fakeProviderConfig(url) + spConfig},
			{
				PreConfig:   func() { f.inject("DELETE", "/service-principals/", 500, "internal", 1) },
				Config:      fakeProviderConfig(url) + spConfig,
				Destroy:     true,
				ExpectError: regexpMust(`Error deleting kurra_service_principal`),
			},
		},
		// The fault was single-use, so the framework's own final destroy succeeds.
	})
}

func TestAccErrors_refreshFailureIsNotTreatedAsGone(t *testing.T) {
	f, url := newFakeKurra(t)
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: fakeProviderConfig(url) + spConfig},
			{
				// A 5xx or 403 on refresh must fail the plan, not drop the
				// resource from state (which would plan a duplicate create).
				PreConfig:   func() { f.inject("GET", "/service-principals/", 503, "unavailable", -1) },
				Config:      fakeProviderConfig(url) + spConfig,
				PlanOnly:    true,
				ExpectError: regexpMust(`Error reading kurra_service_principal`),
			},
			{
				PreConfig: func() { f.clearFaults() },
				Config:    fakeProviderConfig(url) + spConfig,
				PlanOnly:  true,
			},
		},
	})
}

func TestAccErrors_updateFailureKeepsOldState(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(role string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_service_principal" "sp" {
  tenant_id = "tenant_1"
  name      = "ci"
  role      = %q
}
`, role)
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg("publisher")},
			{
				PreConfig:   func() { f.inject("PATCH", "/service-principals/", 422, "invalid_role", 1) },
				Config:      cfg("admin"),
				ExpectError: regexpMust(`Error updating kurra_service_principal(?s:.*)422 invalid_role`),
			},
			{
				// State still holds the old role, so the same change is retried.
				Config: cfg("admin"),
				Check:  resource.TestCheckResourceAttr("kurra_service_principal.sp", "role", "admin"),
			},
		},
	})
}

func TestAccErrors_importOfMissingObject(t *testing.T) {
	_, url := newFakeKurra(t)
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config:        fakeProviderConfig(url) + spConfig,
			ResourceName:  "kurra_service_principal.sp",
			ImportState:   true,
			ImportStateId: "tenant_1/sp_nope",
			ExpectError:   regexpMust(`Cannot import non-existent remote object`),
		}},
	})
}

func TestAccErrors_malformedImportIDs(t *testing.T) {
	_, url := newFakeKurra(t)
	for addr, id := range map[string]string{
		"kurra_service_principal.sp":  "just-one-part",
		"kurra_sso_mapping_rule.rule": "org_1/conn_only",
	} {
		t.Run(addr, func(t *testing.T) {
			resource.ParallelTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{{
					Config: fakeProviderConfig(url) + spConfig + `
resource "kurra_sso_connection" "conn" {
  organization_id    = "org_1"
  name               = "Okta"
  protocol           = "oidc"
  oidc_issuer        = "https://idp.example.com"
  oidc_client_id     = "c"
  oidc_client_secret = "s"
}

resource "kurra_sso_mapping_rule" "rule" {
  organization_id = "org_1"
  connection_id   = kurra_sso_connection.conn.id
  attribute       = "groups"
  value           = "platform"
  tenant_id       = "tenant_1"
  role            = "reader"
}
`,
					ResourceName:  addr,
					ImportState:   true,
					ImportStateId: id,
					ExpectError:   regexpMust(`Unexpected Import Identifier`),
				}},
			})
		})
	}
}

func TestAccErrors_unreachableEndpoint(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close() // nothing listens here any more
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      fakeProviderConfig("http://"+addr) + spConfig,
			ExpectError: regexpMust(`(?i)connection refused|connect:|dial`),
		}},
	})
}

// Serial on purpose: t.Setenv cannot be combined with t.Parallel, and the process
// environment is shared with the parallel tests.
func TestAccErrors_providerConfigMissing(t *testing.T) {
	t.Setenv("KURRA_ENDPOINT", "")
	t.Setenv("KURRA_TOKEN", "")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      "provider \"kurra\" {}\n" + spConfig,
			ExpectError: regexpMust(`Missing kurra API endpoint`),
		}},
	})
}

// Serial on purpose: t.Setenv cannot be combined with t.Parallel, and the process
// environment is shared with the parallel tests.
func TestAccErrors_providerConfigFromEnv(t *testing.T) {
	f, url := newFakeKurra(t)
	t.Setenv("KURRA_ENDPOINT", url)
	t.Setenv("KURRA_TOKEN", validToken)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: "provider \"kurra\" {}\n" + spConfig,
			Check: func(*terraform.State) error {
				if f.count(f.sps) != 1 {
					return fmt.Errorf("resource was not created through the env-configured provider")
				}
				return nil
			},
		}},
	})
}

func TestAccErrors_bearerTokenIsSent(t *testing.T) {
	f, url := newFakeKurra(t)
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(url) + spConfig,
			Check: func(*terraform.State) error {
				f.mu.Lock()
				defer f.mu.Unlock()
				if len(f.auth) == 0 {
					return fmt.Errorf("no requests recorded")
				}
				for _, a := range f.auth {
					if a != "Bearer "+validToken0 {
						return fmt.Errorf("Authorization = %q", a)
					}
				}
				return nil
			},
		}},
	})
}

// If disabling a new service principal fails after it was created, Terraform
// must still know about it (tainted), so a retry replaces it instead of
// failing on a name conflict with an orphan.
func TestAccErrors_partialCreateIsRecorded(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := fakeProviderConfig(url) + `
resource "kurra_service_principal" "sp" {
  tenant_id = "tenant_1"
  name      = "ci"
  role      = "publisher"
  disabled  = true
}
`
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				PreConfig:   func() { f.inject("PATCH", "/service-principals/", 500, "internal", 1) },
				Config:      cfg,
				ExpectError: regexpMust(`Error creating kurra_service_principal`),
			},
			{
				// The tainted principal is destroyed and re-created cleanly.
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_service_principal.sp", "disabled", "true"),
					func(*terraform.State) error {
						if n := f.count(f.sps); n != 1 {
							return fmt.Errorf("%d principals exist, want exactly 1 (no orphan)", n)
						}
						return nil
					},
				),
			},
		},
	})
}
