# Lets GitHub Actions runs on acme/* main exchange their OIDC token for a
# short-lived kurra token owned by a service principal, with no long-lived
# secret stored in CI. Requires the workload_identity entitlement.
resource "kurra_workload_identity_trust_policy" "acme_main" {
  organization_id      = kurra_organization.this.id
  provider_name        = "github_actions"
  repository           = "acme/*"
  ref                  = "refs/heads/main"
  tenant_id            = kurra_tenant.staging.id
  service_principal_id = kurra_service_principal.ci.id
  permissions          = ["npm:pull"]
  registry_scope       = "all"
}

# Narrower, environment-gated policy limited to one registry:
resource "kurra_workload_identity_trust_policy" "acme_deploy" {
  organization_id      = kurra_organization.this.id
  provider_name        = "github_actions"
  repository           = "acme/deploy"
  ref                  = "refs/heads/main"
  environment          = "production"
  tenant_id            = kurra_tenant.prod.id
  service_principal_id = kurra_service_principal.deploy.id
  permissions          = ["oci:publish", "oci:pull"]
  registry_scope       = "selected"
  registry_ids         = [kurra_registry.images.id]
}

# Everything but organization_id, provider_name and tenant_id can be changed in
# place. If the repository changes and repository_id / repository_owner_id are
# not set, kurra drops the old numeric-id binding and records new ones on first use.
#
# Import with: terraform import kurra_workload_identity_trust_policy.acme_main <organization_id>/<policy_id>
