package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Lifecycle tests for kurra_image_advisories, kurra_oci_build_info and
// kurra_signing_keys.

const imageAdvisoriesPath = "/api/v1/tenants/tenant_1/image-advisories"

func TestAccDataSources_ImageAdvisories(t *testing.T) {
	canned, srvURL := newCannedKurra(t, map[string]any{
		imageAdvisoriesPath: map[string]any{
			"state": "evaluated", "mode": "block", "floor": "high", "evaluated_at": "2026-12-01T00:00:00Z",
			"awaiting": []string{"pkg:apk/alpine/busybox"},
			"summary": map[string]any{
				"vulnerabilities": 2, "fixable": 1, "undecided": 3, "components": 40, "awaiting": 1,
				"by_severity": map[string]int{"critical": 1, "low": 1}, "unevaluated": map[string]int{"unmatchable": 2},
			},
			"vulnerabilities": []map[string]any{
				{
					"id": "CVE-2026-1", "aliases": []string{"GHSA-1"}, "severity": "critical", "summary": "bad",
					"fixable": true, "blocks": true, "excepted": false,
					"packages": []map[string]any{
						{"purl": "pkg:apk/alpine/openssl@3.0.0", "fixed_in": "3.0.1", "layer": "sha256:l1"},
						{"purl": "pkg:apk/alpine/libssl@3.0.0"},
					},
				},
				{"id": "GHSA-2", "severity": "low", "summary": "meh", "excepted": true},
			},
			"unevaluated": []map[string]any{
				{"code": "no_advisory_source", "detail": "amzn", "purls": []string{"pkg:rpm/amzn/x"}},
				{"code": "unmatchable"},
			},
		},
	})
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(srvURL) + `
data "kurra_image_advisories" "nginx" {
  tenant_id = "tenant_1"
  name      = "library/nginx"
  digest    = "sha256:abc"
}

output "blocking" {
  value = join(",", [for v in data.kurra_image_advisories.nginx.vulnerabilities : v.id if v.blocks])
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "id", "tenant_1/library/nginx/sha256:abc"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "state", "evaluated"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "reason", ""),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "mode", "block"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "floor", "high"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "evaluated_at", "2026-12-01T00:00:00Z"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "awaiting.#", "1"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "awaiting.0", "pkg:apk/alpine/busybox"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "summary.vulnerabilities", "2"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "summary.fixable", "1"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "summary.undecided", "3"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "summary.components", "40"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "summary.awaiting", "1"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "summary.by_severity.%", "2"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "summary.by_severity.critical", "1"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "summary.unevaluated.unmatchable", "2"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "vulnerabilities.#", "2"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "vulnerabilities.0.id", "CVE-2026-1"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "vulnerabilities.0.aliases.0", "GHSA-1"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "vulnerabilities.0.severity", "critical"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "vulnerabilities.0.summary", "bad"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "vulnerabilities.0.fixable", "true"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "vulnerabilities.0.blocks", "true"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "vulnerabilities.0.excepted", "false"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "vulnerabilities.0.packages.#", "2"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "vulnerabilities.0.packages.0.purl", "pkg:apk/alpine/openssl@3.0.0"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "vulnerabilities.0.packages.0.fixed_in", "3.0.1"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "vulnerabilities.0.packages.0.layer", "sha256:l1"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "vulnerabilities.0.packages.1.fixed_in", ""),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "vulnerabilities.1.excepted", "true"),
				// Absent lists are empty, not null, so a configuration can take length() of them.
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "vulnerabilities.1.aliases.#", "0"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "vulnerabilities.1.packages.#", "0"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "unevaluated.#", "2"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "unevaluated.0.code", "no_advisory_source"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "unevaluated.0.detail", "amzn"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "unevaluated.0.purls.0", "pkg:rpm/amzn/x"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.nginx", "unevaluated.1.purls.#", "0"),
				resource.TestCheckOutput("blocking", "CVE-2026-1"),
				func(*terraform.State) error {
					q := canned.query(imageAdvisoriesPath)
					if q.Get("name") != "library/nginx" || q.Get("digest") != "sha256:abc" || len(q) != 2 {
						return fmt.Errorf("query = %v", q)
					}
					return nil
				},
			),
		}},
	})
}

// not_evaluated: no summary (null), and empty lists that are still lists.
func TestAccDataSources_ImageAdvisoriesNotEvaluated(t *testing.T) {
	_, srvURL := newCannedKurra(t, map[string]any{
		imageAdvisoriesPath: map[string]any{"state": "not_evaluated", "reason": "no_sbom", "mode": "report", "floor": "high"},
	})
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(srvURL) + `
data "kurra_image_advisories" "x" {
  tenant_id = "tenant_1"
  name      = "acme/app"
  digest    = "sha256:x"
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.kurra_image_advisories.x", "state", "not_evaluated"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.x", "reason", "no_sbom"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.x", "evaluated_at", ""),
				resource.TestCheckNoResourceAttr("data.kurra_image_advisories.x", "summary"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.x", "awaiting.#", "0"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.x", "vulnerabilities.#", "0"),
				resource.TestCheckResourceAttr("data.kurra_image_advisories.x", "unevaluated.#", "0"),
			),
		}},
	})
}

const ociBuildInfoPath = "/api/v1/tenants/tenant_1/oci-images/build-info"

func TestAccDataSources_OCIBuildInfo(t *testing.T) {
	canned, srvURL := newCannedKurra(t, map[string]any{
		ociBuildInfoPath: map[string]any{"data": []map[string]any{
			{
				"registry_id": "reg_1", "state": "fetched", "mode": "fetch", "reported_by": "registry-1.docker.io", "checked_at": "2026-12-01T00:00:00Z",
				"annotations": map[string]any{"base_name": "docker.io/library/alpine:3.20", "base_digest": "sha256:base", "source": "https://github.com/acme/app", "revision": "abc123"},
				"attestation": map[string]any{
					"predicate_type": "https://slsa.dev/provenance/v0.2", "builder_id": "https://github.com/actions/runner",
					"source_repository": "https://github.com/acme/app", "source_ref": "refs/heads/main", "source_path": "Dockerfile",
					"dockerfile": "FROM alpine", "dockerfile_truncated": true, "subject_matches": true,
					"attestation_digest": "sha256:att", "statement_digest": "sha256:stmt",
					"materials": []map[string]any{
						{"ref": "docker.io/docker/dockerfile:1", "digest": "sha256:fe", "platform": "linux/amd64", "frontend": true},
						{"ref": "docker.io/library/alpine:3.20"},
					},
				},
			},
			{"registry_id": "reg_2", "state": "none", "mode": "off", "reason": "build_info is off", "reported_by": "ghcr.io", "annotations": map[string]any{}},
		}},
	})
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(srvURL) + `
data "kurra_oci_build_info" "app" {
  tenant_id   = "tenant_1"
  name        = "acme/app"
  digest      = "sha256:abc"
  registry_id = "reg_1"
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "id", "tenant_1/acme/app/sha256:abc/reg_1"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.#", "2"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.registry_id", "reg_1"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.state", "fetched"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.mode", "fetch"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.reason", ""),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.reported_by", "registry-1.docker.io"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.checked_at", "2026-12-01T00:00:00Z"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.annotations.base_name", "docker.io/library/alpine:3.20"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.annotations.base_digest", "sha256:base"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.annotations.source", "https://github.com/acme/app"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.annotations.revision", "abc123"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.attestation.predicate_type", "https://slsa.dev/provenance/v0.2"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.attestation.builder_id", "https://github.com/actions/runner"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.attestation.source_repository", "https://github.com/acme/app"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.attestation.source_ref", "refs/heads/main"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.attestation.source_path", "Dockerfile"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.attestation.dockerfile", "FROM alpine"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.attestation.dockerfile_truncated", "true"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.attestation.subject_matches", "true"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.attestation.attestation_digest", "sha256:att"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.attestation.statement_digest", "sha256:stmt"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.attestation.materials.#", "2"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.attestation.materials.0.ref", "docker.io/docker/dockerfile:1"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.attestation.materials.0.digest", "sha256:fe"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.attestation.materials.0.platform", "linux/amd64"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.attestation.materials.0.frontend", "true"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.0.attestation.materials.1.frontend", "false"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.1.reason", "build_info is off"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.1.annotations.base_name", ""),
				// No provenance: the attestation is null, not an empty object.
				resource.TestCheckNoResourceAttr("data.kurra_oci_build_info.app", "builds.1.attestation"),
				func(*terraform.State) error {
					q := canned.query(ociBuildInfoPath)
					if q.Get("name") != "acme/app" || q.Get("digest") != "sha256:abc" || q.Get("registry_id") != "reg_1" || len(q) != 3 {
						return fmt.Errorf("query = %v", q)
					}
					return nil
				},
			),
		}},
	})
}

// An image no mirror recorded is an empty list, not an error, and without
// registry_id the parameter is left out.
func TestAccDataSources_OCIBuildInfoEmpty(t *testing.T) {
	canned, srvURL := newCannedKurra(t, map[string]any{
		ociBuildInfoPath: map[string]any{"data": []any{}},
	})
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(srvURL) + `
data "kurra_oci_build_info" "app" {
  tenant_id = "tenant_1"
  name      = "acme/app"
  digest    = "sha256:abc"
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "id", "tenant_1/acme/app/sha256:abc"),
				resource.TestCheckResourceAttr("data.kurra_oci_build_info.app", "builds.#", "0"),
				func(*terraform.State) error {
					if q := canned.query(ociBuildInfoPath); q.Has("registry_id") || len(q) != 2 {
						return fmt.Errorf("query = %v", q)
					}
					return nil
				},
			),
		}},
	})
}

func TestAccDataSources_SigningKeys(t *testing.T) {
	_, srvURL := newCannedKurra(t, map[string]any{
		"/api/v1/tenants/tenant_1/signing-keys": map[string]any{"data": []map[string]any{
			{
				"key_id": "k1", "key_type": "gpg", "algorithm": "RSA", "bits": 4096, "fingerprint": "ABCD", "expires_at_key": "2027-01-01T00:00:00Z",
				"registries": []map[string]any{
					{"registry_id": "reg_1", "key_id": "rk1", "slug": "apt-main", "display_name": "APT main", "label": "release", "ecosystem": "apt", "kind": "hosted", "added_at": "2026-01-01T00:00:00Z", "revoked_at": nil},
					{"registry_id": "reg_2", "key_id": "rk2", "slug": "rpm", "display_name": "RPM", "label": "old", "ecosystem": "rpm", "kind": "hosted", "added_at": "2026-02-01T00:00:00Z", "revoked_at": "2026-03-01T00:00:00Z"},
				},
			},
			{"key_id": "k2", "key_type": "rsa", "algorithm": "RSA", "bits": 2048, "fingerprint": "EF01", "expires_at_key": nil, "registries": []any{}},
		}},
	})
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(srvURL) + `
data "kurra_signing_keys" "all" { tenant_id = "tenant_1" }

output "revoked" {
  value = join(",", flatten([for k in data.kurra_signing_keys.all.keys : [for r in k.registries : r.slug if r.revoked_at != null]]))
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "id", "tenant_1"),
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.#", "2"),
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.0.key_id", "k1"),
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.0.key_type", "gpg"),
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.0.algorithm", "RSA"),
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.0.bits", "4096"),
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.0.fingerprint", "ABCD"),
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.0.expires_at", "2027-01-01T00:00:00Z"),
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.0.registries.#", "2"),
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.0.registries.0.registry_id", "reg_1"),
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.0.registries.0.key_id", "rk1"),
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.0.registries.0.slug", "apt-main"),
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.0.registries.0.display_name", "APT main"),
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.0.registries.0.label", "release"),
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.0.registries.0.ecosystem", "apt"),
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.0.registries.0.kind", "hosted"),
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.0.registries.0.added_at", "2026-01-01T00:00:00Z"),
				resource.TestCheckNoResourceAttr("data.kurra_signing_keys.all", "keys.0.registries.0.revoked_at"),
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.0.registries.1.revoked_at", "2026-03-01T00:00:00Z"),
				resource.TestCheckNoResourceAttr("data.kurra_signing_keys.all", "keys.1.expires_at"),
				resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.1.registries.#", "0"),
				resource.TestCheckOutput("revoked", "rpm"),
			),
		}},
	})
}

func TestAccDataSources_SigningKeysEmpty(t *testing.T) {
	_, srvURL := newCannedKurra(t, map[string]any{
		"/api/v1/tenants/tenant_1/signing-keys": map[string]any{"data": []any{}},
	})
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(srvURL) + `data "kurra_signing_keys" "all" { tenant_id = "tenant_1" }`,
			Check:  resource.TestCheckResourceAttr("data.kurra_signing_keys.all", "keys.#", "0"),
		}},
	})
}
