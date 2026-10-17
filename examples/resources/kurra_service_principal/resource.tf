# A tenant-owned machine identity: its tokens outlive any one member.
# role is the ceiling of every token the principal holds.
resource "kurra_service_principal" "ci" {
  tenant_id   = kurra_tenant.staging.id
  name        = "ci-publisher"
  description = "Publishes build artifacts from CI"
  role        = "publisher"
}

# Import with: terraform import kurra_service_principal.ci <tenant_id>/<service_principal_id>
