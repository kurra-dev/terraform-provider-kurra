package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// cannedKurra serves fixed JSON bodies by path and records the query string
// of the last request to each, so a data source test can assert both what
// the provider sends (filters) and what it maps back.
type cannedKurra struct {
	mu      sync.Mutex
	queries map[string]url.Values
}

func newCannedKurra(t *testing.T, routes map[string]any) (*cannedKurra, string) {
	t.Helper()
	c := &cannedKurra{queries: map[string]url.Values{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		c.queries[r.URL.Path] = r.URL.Query()
		c.mu.Unlock()
		body, ok := routes[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(srv.Close)
	return c, srv.URL
}

func (c *cannedKurra) query(path string) url.Values {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.queries[path]
}

func TestAccDataSources_simpleReads(t *testing.T) {
	_, srvURL := newCannedKurra(t, map[string]any{
		"/api/v1/permissions": map[string]any{"data": []map[string]any{
			{"key": "registries:read", "description": "View registries"},
			{"key": "npm:pull", "description": "Pull npm packages"},
		}},
		"/api/v1/organizations/org_1/entitlements": map[string]any{
			"sso": true, "workload_identity": true, "custom_roles": false,
			"max_tenants": 25, "max_mirrors": 100, "max_hosted_registries": 3,
		},
		"/api/v1/tenants/tenant_1/usage": map[string]any{"data": []map[string]any{
			{"ecosystem": "npm", "request_count": 1000, "cache_hit_count": 900, "bytes_served": 5000000, "bytes_redirected": 7000000},
			{"ecosystem": "docker", "request_count": 50, "cache_hit_count": 10, "bytes_served": 20},
		}},
	})
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(srvURL) + `
data "kurra_permissions" "all" {}
data "kurra_entitlements" "org" { organization_id = "org_1" }
data "kurra_usage" "t" { tenant_id = "tenant_1" }
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.kurra_permissions.all", "permissions.#", "2"),
				resource.TestCheckResourceAttr("data.kurra_permissions.all", "permissions.0.key", "registries:read"),
				resource.TestCheckResourceAttr("data.kurra_entitlements.org", "sso", "true"),
				resource.TestCheckResourceAttr("data.kurra_entitlements.org", "max_hosted_registries", "3"),
				resource.TestCheckResourceAttr("data.kurra_entitlements.org", "custom_roles", "false"),
				resource.TestCheckResourceAttr("data.kurra_entitlements.org", "max_tenants", "25"),
				resource.TestCheckResourceAttr("data.kurra_usage.t", "usage.#", "2"),
				resource.TestCheckResourceAttr("data.kurra_usage.t", "usage.0.bytes_redirected", "7000000"),
				resource.TestCheckResourceAttr("data.kurra_usage.t", "usage.1.bytes_redirected", "0"),
			),
		}},
	})
}

func TestAccDataSources_registryHostnameChallenge(t *testing.T) {
	_, srvURL := newCannedKurra(t, map[string]any{
		"/api/v1/tenants/tenant_1/registry-hostnames/challenge": map[string]any{
			"record_label": "_kurra-challenge", "record_value": "kurra-verify=abc",
		},
	})
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(srvURL) + `data "kurra_registry_hostname_challenge" "t" { tenant_id = "tenant_1" }`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.kurra_registry_hostname_challenge.t", "record_label", "_kurra-challenge"),
				resource.TestCheckResourceAttr("data.kurra_registry_hostname_challenge.t", "record_value", "kurra-verify=abc"),
			),
		}},
	})
}

func TestAccDataSources_filteredLists(t *testing.T) {
	canned, srvURL := newCannedKurra(t, map[string]any{
		"/api/v1/tenants/tenant_1/security/advisories": map[string]any{
			"data": []map[string]any{{
				"ecosystem": "npm", "name": "left-pad", "version": "1.0.0", "advisory_count": 1,
				"worst_severity": "critical", "decision": "block", "checked_at": "2026-01-01T00:00:00Z",
				"advisories": []map[string]any{{
					"id": "GHSA-1", "title": "bad", "severity": "critical", "aliases": []string{"CVE-1"},
					"cvss": map[string]any{"vector": "CVSS:3.1/AV:N", "version": "3.1", "score": 9.8},
					"epss": map[string]any{"cve": "CVE-1", "probability": 0.5, "percentile": 0.75, "score_date": "2026-01-01", "tier": "high"},
				}},
				"worst_epss":     map[string]any{"cve": "CVE-1", "probability": 0.5, "percentile": 0.75, "score_date": "2026-01-01", "tier": "high"},
				"kev_count":      1,
				"kev_ransomware": true,
				"worst_kev": map[string]any{
					"cve": "CVE-1", "vulnerability_name": "Left-pad RCE", "vendor_project": "left", "product": "pad",
					"date_added": "2026-01-02", "required_action": "Patch.", "known_ransomware_use": true,
					"reference_urls": []string{"https://example.com/a"},
				},
			}},
			"meta": map[string]any{"has_more": true, "next_cursor": "c2", "total": 7},
		},
		"/api/v1/tenants/tenant_1/audit-events": map[string]any{
			"data": []map[string]any{{"action": "registry.create", "actor": "user_1", "tenant_id": "tenant_1", "created_at": "2026-01-01T00:00:00Z"}},
			"meta": map[string]any{"has_more": false},
		},
		"/api/v1/tenants/tenant_1/artifacts": map[string]any{
			"data": []map[string]any{{"name": "left-pad", "ecosystem": "npm", "version_count": 3, "download_count": 42, "last_accessed_at": "2026-01-01T00:00:00Z"}},
			"meta": map[string]any{"has_more": true, "next_cursor": "a2"},
		},
		"/api/v1/tenants/tenant_1/oci-images/tags": map[string]any{
			"data": []map[string]any{{"tag": "latest", "manifest_digest": "sha256:abc", "media_type": "application/vnd.oci.image.manifest.v1+json", "resolved_at": "2026-01-01T00:00:00Z"}},
			"meta": map[string]any{"has_more": false},
		},
	})
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(srvURL) + `
data "kurra_security_advisories" "a" {
  tenant_id    = "tenant_1"
  ecosystem    = ["npm", "pypi"]
  decision     = ["block"]
  min_severity = "high"
  limit        = 20
}

data "kurra_audit_events" "e" {
  tenant_id = "tenant_1"
  action    = "registry.create"
  from      = "2026-01-01T00:00:00Z"
}

data "kurra_artifacts" "p" {
  tenant_id          = "tenant_1"
  ecosystem          = "npm"
  name               = "left"
  min_download_count = 10
}

data "kurra_oci_image" "i" {
  tenant_id = "tenant_1"
  ecosystem = "docker"
  name      = "library/nginx"
  limit     = 5
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.kurra_security_advisories.a", "advisories.0.name", "left-pad"),
				resource.TestCheckResourceAttr("data.kurra_security_advisories.a", "advisories.0.decision", "block"),
				resource.TestCheckResourceAttr("data.kurra_security_advisories.a", "advisories.0.advisories.0.id", "GHSA-1"),
				resource.TestCheckResourceAttr("data.kurra_security_advisories.a", "advisories.0.advisories.0.cvss_score", "9.8"),
				resource.TestCheckResourceAttr("data.kurra_security_advisories.a", "advisories.0.advisories.0.epss.tier", "high"),
				resource.TestCheckResourceAttr("data.kurra_security_advisories.a", "advisories.0.worst_epss.probability", "0.5"),
				resource.TestCheckResourceAttr("data.kurra_security_advisories.a", "advisories.0.kev_count", "1"),
				resource.TestCheckResourceAttr("data.kurra_security_advisories.a", "advisories.0.kev_ransomware", "true"),
				resource.TestCheckResourceAttr("data.kurra_security_advisories.a", "advisories.0.worst_kev.vulnerability_name", "Left-pad RCE"),
				resource.TestCheckResourceAttr("data.kurra_security_advisories.a", "advisories.0.worst_kev.reference_urls.0", "https://example.com/a"),
				resource.TestCheckResourceAttr("data.kurra_security_advisories.a", "has_more", "true"),
				resource.TestCheckResourceAttr("data.kurra_security_advisories.a", "next_cursor", "c2"),
				resource.TestCheckResourceAttr("data.kurra_security_advisories.a", "total", "7"),
				resource.TestCheckResourceAttr("data.kurra_audit_events.e", "events.0.action", "registry.create"),
				resource.TestCheckResourceAttr("data.kurra_artifacts.p", "packages.0.version_count", "3"),
				resource.TestCheckResourceAttr("data.kurra_artifacts.p", "next_cursor", "a2"),
				resource.TestCheckResourceAttr("data.kurra_oci_image.i", "tags.0.manifest_digest", "sha256:abc"),
				func(*terraform.State) error {
					q := canned.query("/api/v1/tenants/tenant_1/security/advisories")
					if got := q["ecosystem"]; len(got) != 2 || q.Get("decision") != "block" || q.Get("min_severity") != "high" || q.Get("limit") != "20" {
						return fmt.Errorf("advisories query = %v", q)
					}
					q = canned.query("/api/v1/tenants/tenant_1/audit-events")
					if q.Get("action") != "registry.create" || q.Get("from") != "2026-01-01T00:00:00Z" {
						return fmt.Errorf("audit query = %v", q)
					}
					q = canned.query("/api/v1/tenants/tenant_1/artifacts")
					if q.Get("ecosystem") != "npm" || q.Get("name") != "left" || q.Get("min_download_count") != "10" {
						return fmt.Errorf("artifacts query = %v", q)
					}
					q = canned.query("/api/v1/tenants/tenant_1/oci-images/tags")
					if q.Get("name") == "" && q.Get("image") == "" && q.Get("repository") == "" {
						return fmt.Errorf("oci query lost the image name: %v", q)
					}
					if q.Get("limit") != "5" {
						return fmt.Errorf("oci query = %v", q)
					}
					return nil
				},
			),
		}},
	})
}

func TestAccDataSources_apiErrorSurfaces(t *testing.T) {
	_, srvURL := newCannedKurra(t, map[string]any{}) // every route 404s
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      fakeProviderConfig(srvURL) + `data "kurra_entitlements" "org" { organization_id = "org_1" }`,
			ExpectError: regexpMust(`(?i)error reading|not found|404`),
		}},
	})
}

// Every data source reports an API failure instead of returning empty data,
// whichever status kurra answers.
func TestAccDataSources_everyOneSurfacesAPIErrors(t *testing.T) {
	sources := map[string]string{
		"permissions":                 `data "kurra_permissions" "x" {}`,
		"entitlements":                `data "kurra_entitlements" "x" { organization_id = "org_1" }`,
		"usage":                       `data "kurra_usage" "x" { tenant_id = "tenant_1" }`,
		"security_advisories":         `data "kurra_security_advisories" "x" { tenant_id = "tenant_1" }`,
		"audit_events":                `data "kurra_audit_events" "x" { tenant_id = "tenant_1" }`,
		"artifacts":                   `data "kurra_artifacts" "x" { tenant_id = "tenant_1" }`,
		"oci_image":                   "data \"kurra_oci_image\" \"x\" {\n  tenant_id = \"tenant_1\"\n  ecosystem = \"docker\"\n  name = \"n\"\n}",
		"blocked_artifacts":           `data "kurra_blocked_artifacts" "x" { tenant_id = "tenant_1" }`,
		"delivery_capabilities":       `data "kurra_delivery_capabilities" "x" {}`,
		"workload_identity_providers": `data "kurra_workload_identity_providers" "x" { tenant_id = "tenant_1" }`,
		"sso_org_role_rules":          "data \"kurra_sso_org_role_rules\" \"x\" {\n  organization_id = \"org_1\"\n  connection_id = \"c\"\n}",
		"org_roles":                   `data "kurra_org_roles" "x" { organization_id = "org_1" }`,
		"tenant_roles":                "data \"kurra_tenant_roles\" \"x\" {\n  organization_id = \"org_1\"\n  tenant_id = \"tenant_1\"\n}",
		"image_advisories":            "data \"kurra_image_advisories\" \"x\" {\n  tenant_id = \"tenant_1\"\n  name = \"n\"\n  digest = \"sha256:x\"\n}",
		"oci_build_info":              "data \"kurra_oci_build_info\" \"x\" {\n  tenant_id = \"tenant_1\"\n  name = \"n\"\n  digest = \"sha256:x\"\n}",
		"registry_hostname_challenge": `data "kurra_registry_hostname_challenge" "x" { tenant_id = "tenant_1" }`,
		"signing_keys":                `data "kurra_signing_keys" "x" { tenant_id = "tenant_1" }`,
	}
	for name, hcl := range sources {
		for _, status := range []int{403, 500} {
			t.Run(fmt.Sprintf("%s/%d", name, status), func(t *testing.T) {
				f, url := newFakeKurra(t)
				f.inject("GET", "/api/v1/", status, "injected", -1)
				resource.ParallelTest(t, resource.TestCase{
					ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
					Steps: []resource.TestStep{{
						Config:      fakeProviderConfig(url) + hcl,
						ExpectError: regexpMust(fmt.Sprintf(`%d injected`, status)),
					}},
				})
			})
		}
	}
}

// With no filters set, the list data sources send none and still map an empty
// answer to empty (not null) lists a configuration can iterate over.
func TestAccDataSources_emptyResultsAreEmptyLists(t *testing.T) {
	canned, srvURL := newCannedKurra(t, map[string]any{
		"/api/v1/tenants/tenant_1/security/advisories": map[string]any{"data": []any{}, "meta": map[string]any{"has_more": false}},
		"/api/v1/tenants/tenant_1/audit-events":        map[string]any{"data": []any{}, "meta": map[string]any{"has_more": false}},
		"/api/v1/tenants/tenant_1/artifacts":           map[string]any{"data": []any{}, "meta": map[string]any{"has_more": false}},
		"/api/v1/tenants/tenant_1/usage":               map[string]any{"data": []any{}},
		"/api/v1/permissions":                          map[string]any{"data": []any{}},
		"/api/v1/tenants/tenant_1/oci-images/tags":     map[string]any{"data": []any{}, "meta": map[string]any{"has_more": false}},
	})
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(srvURL) + `
data "kurra_security_advisories" "a" { tenant_id = "tenant_1" }
data "kurra_audit_events" "e" { tenant_id = "tenant_1" }
data "kurra_artifacts" "p" { tenant_id = "tenant_1" }
data "kurra_usage" "u" { tenant_id = "tenant_1" }
data "kurra_permissions" "x" {}
data "kurra_oci_image" "i" {
  tenant_id = "tenant_1"
  ecosystem = "docker"
  name      = "n"
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.kurra_security_advisories.a", "advisories.#", "0"),
				resource.TestCheckResourceAttr("data.kurra_security_advisories.a", "has_more", "false"),
				resource.TestCheckResourceAttr("data.kurra_audit_events.e", "events.#", "0"),
				resource.TestCheckResourceAttr("data.kurra_artifacts.p", "packages.#", "0"),
				resource.TestCheckResourceAttr("data.kurra_usage.u", "usage.#", "0"),
				resource.TestCheckResourceAttr("data.kurra_permissions.x", "permissions.#", "0"),
				resource.TestCheckResourceAttr("data.kurra_oci_image.i", "tags.#", "0"),
				func(*terraform.State) error {
					for _, p := range []string{"/api/v1/tenants/tenant_1/security/advisories", "/api/v1/tenants/tenant_1/audit-events", "/api/v1/tenants/tenant_1/artifacts"} {
						if q := canned.query(p); len(q) != 0 {
							return fmt.Errorf("%s got query %v, want none", p, q)
						}
					}
					return nil
				},
			),
		}},
	})
}
