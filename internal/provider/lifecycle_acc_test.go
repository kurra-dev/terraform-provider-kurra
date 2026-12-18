package provider

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// These tests drive real `terraform` runs (so TF_ACC=1 and a terraform
// binary on PATH are required) against fakeKurra, an in-memory stand-in for
// kurra's API, so they need no live kurra instance. They pin the provider's
// schema/plan/state behaviour (computed sets, write-only echoes, replace vs.
// in-place update, import) that client-level tests can't see.

var testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"kurra": providerserver.NewProtocol6WithError(New("test")()),
}

func fakeProviderConfig(url string) string {
	return fmt.Sprintf(`
provider "kurra" {
  endpoint = %q
  token    = "kurra_%s"
}
`, url, strings.Repeat("0", 64))
}

func TestAccServicePrincipal_lifecycle(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(role, desc string, disabled bool) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_service_principal" "ci" {
  tenant_id   = "tenant_1"
  name        = "ci"
  description = %q
  role        = %q
  disabled    = %t
}
`, desc, role, disabled)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg("publisher", "builds", false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("kurra_service_principal.ci", "id"),
					resource.TestCheckResourceAttr("kurra_service_principal.ci", "role", "publisher"),
					resource.TestCheckResourceAttr("kurra_service_principal.ci", "disabled", "false"),
				),
			},
			{
				Config: cfg("reader", "builds", true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_service_principal.ci", "role", "reader"),
					resource.TestCheckResourceAttr("kurra_service_principal.ci", "disabled", "true"),
					func(*terraform.State) error {
						if n := f.count(f.sps); n != 1 {
							return fmt.Errorf("update must not recreate: %d principals", n)
						}
						return nil
					},
				),
			},
			{
				ResourceName: "kurra_service_principal.ci",
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return "tenant_1/" + s.RootModule().Resources["kurra_service_principal.ci"].Primary.ID, nil
				},
				ImportStateVerify: true,
			},
		},
		CheckDestroy: func(*terraform.State) error {
			if n := f.count(f.sps); n != 0 {
				return fmt.Errorf("%d service principals left after destroy", n)
			}
			return nil
		},
	})
}

func TestAccServicePrincipalToken_lifecycle(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := fakeProviderConfig(url) + `
resource "kurra_service_principal" "ci" {
  tenant_id = "tenant_1"
  name      = "ci"
  role      = "publisher"
}

resource "kurra_service_principal_token" "ci" {
  tenant_id            = "tenant_1"
  service_principal_id = kurra_service_principal.ci.id
  name                 = "deploy"
  permissions          = ["npm:pull", "oci:publish"]
  registry_scope       = "selected"
  registry_ids         = ["reg_1"]
  expires_in_days      = 30
}
`
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("kurra_service_principal_token.ci", "plaintext"),
					resource.TestCheckResourceAttr("kurra_service_principal_token.ci", "permissions.#", "2"),
					resource.TestCheckResourceAttr("kurra_service_principal_token.ci", "registry_ids.#", "1"),
					resource.TestCheckResourceAttr("kurra_service_principal_token.ci", "expires_in_days", "30"),
					resource.TestCheckResourceAttr("kurra_service_principal_token.ci", "expires_at", "2026-04-01T00:00:00Z"),
				),
			},
			// A second plan after refresh must be empty: plaintext survives
			// the list-based Read and the config-only lifetime inputs aren't
			// reported as drift.
			{Config: cfg, PlanOnly: true},
			{
				ResourceName: "kurra_service_principal_token.ci",
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return importID(s, "kurra_service_principal_token.ci", "tenant_1", "service_principal_id")
				},
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"plaintext", "expires_in_days", "never_expires"},
			},
		},
		CheckDestroy: func(*terraform.State) error {
			if n := f.count(f.tokens); n != 0 {
				return fmt.Errorf("%d tokens left after destroy", n)
			}
			return nil
		},
	})
}

func importID(s *terraform.State, addr, tenant, spAttr string) (string, error) {
	rs := s.RootModule().Resources[addr]
	return fmt.Sprintf("%s/%s/%s", tenant, rs.Primary.Attributes[spAttr], rs.Primary.ID), nil
}

func TestAccToken_personalToken(t *testing.T) {
	f, url := newFakeKurra(t)
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				// Minted through /me/tokens in the caller's own tenant: the
				// tenant and role are read back, and the computed registry set
				// must come back without a perpetual diff.
				Config: fakeProviderConfig(url) + `
resource "kurra_token" "ci" {
  name        = "ci"
  permissions = ["npm:pull", "oci:pull"]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("kurra_token.ci", "plaintext"),
					resource.TestCheckResourceAttr("kurra_token.ci", "tenant_id", "tenant_1"),
					resource.TestCheckResourceAttr("kurra_token.ci", "role", "admin"),
					resource.TestCheckResourceAttr("kurra_token.ci", "permissions.#", "2"),
					resource.TestCheckResourceAttr("kurra_token.ci", "registry_ids.#", "0"),
				),
			},
			{
				PlanOnly: true,
				Config: fakeProviderConfig(url) + `
resource "kurra_token" "ci" {
  name        = "ci"
  permissions = ["npm:pull", "oci:pull"]
}
`,
			},
			{
				Config: fakeProviderConfig(url) + `
resource "kurra_token" "ci" {
  name          = "ci"
  permissions   = ["npm:pull"]
  registry_ids  = ["reg_1", "reg_2"]
  never_expires = true
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_token.ci", "registry_ids.#", "2"),
					resource.TestCheckResourceAttr("kurra_token.ci", "expires_at", ""),
					func(*terraform.State) error {
						body := f.body("POST", "/api/v1/me/tokens")
						if body["never_expires"] != true {
							return fmt.Errorf("request body = %+v", body)
						}
						if _, sentRole := body["role"]; sentRole {
							return fmt.Errorf("a role must not be sent: %+v", body)
						}
						return nil
					},
				),
			},
			{
				ResourceName:            "kurra_token.ci",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"plaintext", "expires_in_days", "never_expires"},
			},
		},
		CheckDestroy: func(*terraform.State) error {
			if n := f.count(f.tokens); n != 0 {
				return fmt.Errorf("%d tokens left after destroy", n)
			}
			return nil
		},
	})
}

func TestAccToken_roleIsNoLongerAnArgument(t *testing.T) {
	_, url := newFakeKurra(t)
	for name, extra := range map[string]string{
		"role":      `role = "reader"`,
		"tenant_id": `tenant_id = "tenant_1"`,
		"user_id":   `user_id = "u"`,
	} {
		t.Run(name, func(t *testing.T) {
			resource.ParallelTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{{
					Config: fakeProviderConfig(url) + `
resource "kurra_token" "ci" {
  name        = "ci"
  permissions = ["npm:pull"]
  ` + extra + `
}
`,
					ExpectError: regexpMust(`(?s)Unsupported argument|read-only|Can't configure a value`),
				}},
			})
		})
	}
}

func TestAccToken_permissionsAreRequired(t *testing.T) {
	_, url := newFakeKurra(t)
	for name, perms := range map[string]string{"missing": "", "empty": "permissions = []"} {
		t.Run(name, func(t *testing.T) {
			resource.ParallelTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{{
					Config: fakeProviderConfig(url) + `
resource "kurra_token" "ci" {
  name = "ci"
  ` + perms + `
}
`,
					ExpectError: regexpMust(`(?s)permissions|at least 1`),
				}},
			})
		})
	}
}

func TestAccToken_lifetimeConflict(t *testing.T) {
	_, url := newFakeKurra(t)
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(url) + `
resource "kurra_token" "ci" {
  name            = "ci"
  permissions     = ["npm:pull"]
  expires_in_days = 7
  never_expires   = true
}
`,
			ExpectError: regexpMust(`(?s)cannot be specified when`),
		}},
	})
}

func TestAccWorkloadIdentityTrustPolicy_lifecycle(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := fakeProviderConfig(url) + `
resource "kurra_workload_identity_trust_policy" "p" {
  provider_name        = "github_actions"
  repository           = "acme/*"
  ref                  = "refs/heads/main"
  tenant_id            = "tenant_1"
  service_principal_id = "sp_9"
  permissions          = ["npm:pull"]
  registry_scope       = "all"
}
`
	updated := fakeProviderConfig(url) + `
resource "kurra_workload_identity_trust_policy" "p" {
  provider_name        = "github_actions"
  repository           = "acme/deploy"
  ref                  = "refs/heads/release"
  tenant_id            = "tenant_1"
  service_principal_id = "sp_9"
  permissions          = ["npm:pull", "oci:publish"]
  registry_scope       = "selected"
  registry_ids         = ["reg_1"]
}
`
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_workload_identity_trust_policy.p", "service_principal_id", "sp_9"),
					resource.TestCheckResourceAttr("kurra_workload_identity_trust_policy.p", "registry_scope", "all"),
					resource.TestCheckResourceAttr("kurra_workload_identity_trust_policy.p", "permissions.#", "1"),
					resource.TestCheckResourceAttr("kurra_workload_identity_trust_policy.p", "service_principal_deleted", "false"),
					resource.TestCheckResourceAttr("kurra_workload_identity_trust_policy.p", "organization_id", "org_1"),
				),
			},
			{Config: cfg, PlanOnly: true},
			{
				// Scope, repository and ref change in place; nothing is recreated.
				Config: updated,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kurra_workload_identity_trust_policy.p", "repository", "acme/deploy"),
					resource.TestCheckResourceAttr("kurra_workload_identity_trust_policy.p", "ref", "refs/heads/release"),
					resource.TestCheckResourceAttr("kurra_workload_identity_trust_policy.p", "registry_scope", "selected"),
					resource.TestCheckResourceAttr("kurra_workload_identity_trust_policy.p", "registry_ids.#", "1"),
					resource.TestCheckResourceAttr("kurra_workload_identity_trust_policy.p", "permissions.#", "2"),
					func(*terraform.State) error {
						if n := f.count(f.policies); n != 1 {
							return fmt.Errorf("update recreated the policy: %d policies", n)
						}
						return nil
					},
				),
			},
			{Config: updated, PlanOnly: true},
			{
				ResourceName: "kurra_workload_identity_trust_policy.p",
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return "tenant_1/" + s.RootModule().Resources["kurra_workload_identity_trust_policy.p"].Primary.ID, nil
				},
				ImportStateVerify: true,
			},
		},
		CheckDestroy: func(*terraform.State) error {
			if n := f.count(f.policies); n != 0 {
				return fmt.Errorf("%d policies left after destroy", n)
			}
			return nil
		},
	})
}

func regexpMust(s string) *regexp.Regexp { return regexp.MustCompile(s) }
