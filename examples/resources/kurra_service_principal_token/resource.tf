# plaintext is only ever populated by this resource's own create; it cannot
# be recovered by refresh or `terraform import`.
resource "kurra_service_principal_token" "ci" {
  tenant_id            = kurra_tenant.staging.id
  service_principal_id = kurra_service_principal.ci.id
  name                 = "ci-deploy"
  permissions          = ["npm:pull", "oci:publish"]
  registry_scope       = "selected"
  registry_ids         = [kurra_registry.npm.id]
  expires_in_days      = 30
}

output "ci_token_plaintext" {
  value     = kurra_service_principal_token.ci.plaintext
  sensitive = true
}
