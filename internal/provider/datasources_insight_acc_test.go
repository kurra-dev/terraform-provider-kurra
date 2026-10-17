package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Lifecycle tests for kurra_workload_identity_providers,
// kurra_delivery_capabilities and kurra_blocked_artifacts.

func TestAccDataSources_workloadIdentityProviders(t *testing.T) {
	_, srvURL := newCannedKurra(t, map[string]any{
		"/api/v1/organizations/org_1/workload-identity/providers": map[string]any{"data": []map[string]any{
			{
				"id": "github_actions", "display_name": "GitHub Actions", "issuer": "https://token.actions.githubusercontent.com",
				"audience": "kurra", "immutable_ids": true, "example_subject": "repo:acme/app:ref:refs/heads/main",
				"repository":  map[string]any{"claim": "repository", "label": "Repository", "example": "acme/app"},
				"ref":         map[string]any{"claim": "ref", "label": "Ref", "example": "refs/heads/main"},
				"environment": map[string]any{"claim": "environment", "label": "Environment", "example": "production"},
			},
			{"id": "gitlab_ci", "display_name": "GitLab CI", "issuer": "https://gitlab.*", "issuer_is_pattern": true},
		}},
	})
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(srvURL) + `
data "kurra_workload_identity_providers" "all" { organization_id = "org_1" }

# The use this data source exists for: validating provider_name against what the server supports.
output "github_audience" {
  value = one([for p in data.kurra_workload_identity_providers.all.providers : p.audience if p.id == "github_actions"])
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.kurra_workload_identity_providers.all", "providers.#", "2"),
				resource.TestCheckResourceAttr("data.kurra_workload_identity_providers.all", "providers.0.id", "github_actions"),
				resource.TestCheckResourceAttr("data.kurra_workload_identity_providers.all", "providers.0.immutable_ids", "true"),
				resource.TestCheckResourceAttr("data.kurra_workload_identity_providers.all", "providers.0.repository_claim", "repository"),
				resource.TestCheckResourceAttr("data.kurra_workload_identity_providers.all", "providers.0.environment_example", "production"),
				resource.TestCheckResourceAttr("data.kurra_workload_identity_providers.all", "providers.1.issuer_is_pattern", "true"),
				resource.TestCheckResourceAttr("data.kurra_workload_identity_providers.all", "providers.1.environment_claim", ""),
				resource.TestCheckOutput("github_audience", "kurra"),
			),
		}},
	})
}

func TestAccDataSources_deliveryCapabilities(t *testing.T) {
	_, srvURL := newCannedKurra(t, map[string]any{
		"/api/v1/delivery-capabilities": map[string]any{"data": []map[string]any{
			{"ecosystem": "npm", "kind": "mirror", "addressing": "path", "capability": map[string]any{
				"redirect": true, "redirectable_routes": []string{"tarballs"}, "always_proxied": []string{"metadata"}, "warnings": []string{"needs presign"},
			}},
			{"ecosystem": "apk", "kind": "hosted", "addressing": "path", "capability": map[string]any{
				"redirect": false, "proxy_only_reason": "apk clients can't follow redirects",
			}},
		}},
	})
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(srvURL) + `
data "kurra_delivery_capabilities" "all" {}

output "redirectable" {
  value = join(",", [for c in data.kurra_delivery_capabilities.all.capabilities : "${c.ecosystem}/${c.kind}" if c.redirect])
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.kurra_delivery_capabilities.all", "id", "delivery_capabilities"),
				resource.TestCheckResourceAttr("data.kurra_delivery_capabilities.all", "capabilities.#", "2"),
				resource.TestCheckResourceAttr("data.kurra_delivery_capabilities.all", "capabilities.0.redirect", "true"),
				resource.TestCheckResourceAttr("data.kurra_delivery_capabilities.all", "capabilities.0.redirectable_routes.0", "tarballs"),
				resource.TestCheckResourceAttr("data.kurra_delivery_capabilities.all", "capabilities.0.warnings.0", "needs presign"),
				resource.TestCheckResourceAttr("data.kurra_delivery_capabilities.all", "capabilities.1.proxy_only_reason", "apk clients can't follow redirects"),
				// Absent lists are empty, not null, so a configuration can take length() of them.
				resource.TestCheckResourceAttr("data.kurra_delivery_capabilities.all", "capabilities.1.redirectable_routes.#", "0"),
				resource.TestCheckResourceAttr("data.kurra_delivery_capabilities.all", "capabilities.1.warnings.#", "0"),
				resource.TestCheckOutput("redirectable", "npm/mirror"),
			),
		}},
	})
}

func TestAccDataSources_blockedArtifacts(t *testing.T) {
	canned, srvURL := newCannedKurra(t, map[string]any{
		"/api/v1/tenants/tenant_1/security/blocked-artifacts": map[string]any{
			"data": []map[string]any{{
				"id": "b1", "ecosystem": "npm", "name": "left-pad", "version": "1.0.0", "gate": "advisory", "status": "active", "block_count": 7,
				"first_blocked_at": "2026-01-01T00:00:00Z", "last_blocked_at": "2026-01-02T00:00:00Z",
				"reasons":    []string{"GHSA-1"},
				"references": []map[string]any{{"id": "GHSA-1", "severity": "critical", "title": "bad", "url": "https://example.com/GHSA-1"}},
			}, {
				"id": "b2", "ecosystem": "pypi", "name": "requests", "gate": "min_age", "status": "active", "available_at": "2026-02-01T00:00:00Z",
			}},
			"meta": map[string]any{"has_more": true, "next_cursor": "c2"},
		},
	})
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(srvURL) + `
data "kurra_blocked_artifacts" "b" {
  tenant_id = "tenant_1"
  status    = "active,excepted"
  gate      = "advisory,min_age"
  ecosystem = "npm,pypi"
  q         = "e"
  limit     = 25
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.kurra_blocked_artifacts.b", "artifacts.#", "2"),
				resource.TestCheckResourceAttr("data.kurra_blocked_artifacts.b", "artifacts.0.name", "left-pad"),
				resource.TestCheckResourceAttr("data.kurra_blocked_artifacts.b", "artifacts.0.block_count", "7"),
				resource.TestCheckResourceAttr("data.kurra_blocked_artifacts.b", "artifacts.0.reasons.0", "GHSA-1"),
				resource.TestCheckResourceAttr("data.kurra_blocked_artifacts.b", "artifacts.0.references.0.severity", "critical"),
				resource.TestCheckResourceAttr("data.kurra_blocked_artifacts.b", "artifacts.1.available_at", "2026-02-01T00:00:00Z"),
				resource.TestCheckResourceAttr("data.kurra_blocked_artifacts.b", "artifacts.1.reasons.#", "0"),
				resource.TestCheckResourceAttr("data.kurra_blocked_artifacts.b", "artifacts.1.references.#", "0"),
				resource.TestCheckResourceAttr("data.kurra_blocked_artifacts.b", "has_more", "true"),
				resource.TestCheckResourceAttr("data.kurra_blocked_artifacts.b", "next_cursor", "c2"),
				func(*terraform.State) error {
					q := canned.query("/api/v1/tenants/tenant_1/security/blocked-artifacts")
					if q.Get("status") != "active,excepted" || q.Get("gate") != "advisory,min_age" || q.Get("ecosystem") != "npm,pypi" || q.Get("q") != "e" || q.Get("limit") != "25" {
						return fmt.Errorf("query = %v", q)
					}
					return nil
				},
			),
		}},
	})
}

func TestAccDataSources_blockedArtifactsEmpty(t *testing.T) {
	canned, srvURL := newCannedKurra(t, map[string]any{
		"/api/v1/tenants/tenant_1/security/blocked-artifacts": map[string]any{"data": []any{}},
	})
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(srvURL) + `data "kurra_blocked_artifacts" "b" { tenant_id = "tenant_1" }`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.kurra_blocked_artifacts.b", "artifacts.#", "0"),
				resource.TestCheckResourceAttr("data.kurra_blocked_artifacts.b", "has_more", "false"),
				func(*terraform.State) error {
					if q := canned.query("/api/v1/tenants/tenant_1/security/blocked-artifacts"); len(q) != 0 {
						return fmt.Errorf("an unfiltered read sent %v", q)
					}
					return nil
				},
			),
		}},
	})
}

// kurra rejects an unknown status or gate with a 422; that must reach the user.
func TestAccDataSources_blockedArtifactsValidationErrorIsReported(t *testing.T) {
	f, url := newFakeKurra(t)
	ft := f.inject("GET", "/security/blocked-artifacts", 422, "validation_error", -1)
	ft.message = "unknown gate \"bogus\""
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(url) + `
data "kurra_blocked_artifacts" "b" {
  tenant_id = "tenant_1"
  gate      = "bogus"
}
`,
			ExpectError: regexpMust(`422 validation_error(?s:.*)unknown gate`),
		}},
	})
}
