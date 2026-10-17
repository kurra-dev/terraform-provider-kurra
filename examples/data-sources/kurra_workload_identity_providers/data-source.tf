# What the server supports, and what each trust-policy field means for it.
data "kurra_workload_identity_providers" "this" {
  organization_id = kurra_organization.this.id
}

locals {
  github = one([for p in data.kurra_workload_identity_providers.this.providers : p if p.id == "github_actions"])
}

# Fail the plan early if the server doesn't know the provider, instead of at apply.
resource "kurra_workload_identity_trust_policy" "acme_main" {
  organization_id      = kurra_organization.this.id
  provider_name        = local.github.id
  repository           = "acme/*" # a ${local.github.repository_label}, e.g. ${local.github.repository_example}
  ref                  = "refs/heads/main"
  tenant_id            = kurra_tenant.staging.id
  service_principal_id = kurra_service_principal.ci.id
  permissions          = ["npm:pull"]
  registry_scope       = "all"
}

# CI must request its OIDC token with this audience:
output "github_oidc_audience" {
  value = local.github.audience
}
