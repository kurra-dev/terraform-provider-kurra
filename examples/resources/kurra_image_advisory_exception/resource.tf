# Let images through despite a vulnerability in a package that is present but
# never loaded, until the base image ships a fix. Check an image's findings
# with data.kurra_image_advisories first.
resource "kurra_image_advisory_exception" "openssl" {
  tenant_id        = kurra_tenant.staging.id
  vulnerability_id = "CVE-2026-0001"
  component        = "pkg:deb/debian/openssl" # omit to cover every package
  reason           = "libssl is not loaded by our services; revisit when bookworm ships the fix"
  expires_at       = "2027-03-31T00:00:00Z"
}

# Narrowed to one image digest:
resource "kurra_image_advisory_exception" "legacy_api" {
  tenant_id        = kurra_tenant.staging.id
  vulnerability_id = "GHSA-xxxx-yyyy-zzzz"
  digest           = "sha256:4f53cda18c2baa0c0354bb5f9a3ecbe5ed12ab4d8e11ba873c2f11161202b945"
  reason           = "legacy-api is being retired in Q1"
  expires_at       = "2027-01-31T00:00:00Z"
}

# Import with: terraform import kurra_image_advisory_exception.openssl <tenant_id>/<exception_id>
