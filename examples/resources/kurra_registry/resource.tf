# A pull-through mirror of npmjs, authenticated upstream with a credential.
resource "kurra_registry" "npm_mirror" {
  tenant_id              = kurra_tenant.staging.id
  ecosystem              = "npm"
  kind                   = "mirror"
  slug                   = "npmjs"
  upstream_url           = "https://registry.npmjs.org"
  upstream_credential_id = kurra_upstream_credential.npm.id
}

# A Docker Hub mirror. Docker (and Terraform) registries get a hostname of
# their own, exposed as the computed `hostname` attribute.
resource "kurra_registry" "docker_hub" {
  tenant_id    = kurra_tenant.staging.id
  ecosystem    = "docker"
  kind         = "mirror"
  slug         = "hub"
  upstream_url = "https://registry-1.docker.io"

  settings = jsonencode({
    blob_fetch_mode = "cache_first"
  })
}

# A hosted registry: kurra is the origin of your own packages. Needs a
# license that includes hosted registries. strict_mode (on by default) only
# accepts names a reservation of the registry covers.
resource "kurra_registry" "internal_pypi" {
  tenant_id      = kurra_tenant.staging.id
  ecosystem      = "pypi"
  kind           = "hosted"
  slug           = "internal"
  display_name   = "Internal PyPI"
  retention_days = 90

  settings = jsonencode({
    attestations = "require-valid"
  })
}

# A hosted Helm registry that also answers `helm push` / `oci://`.
resource "kurra_registry" "charts" {
  tenant_id = kurra_tenant.staging.id
  ecosystem = "helm"
  kind      = "hosted"
  slug      = "charts"

  settings = jsonencode({
    oci = true
  })
}

# kurra seeds default mirrors for every tenant; adopt one with:
#   terraform import kurra_registry.npm_mirror <tenant_id>/<registry_id>
#
# Destroying a registry only *removes* it (a soft delete, restorable for
# retention_days). Its slug is never reused, so a new registry cannot take
# the slug of a removed one.
