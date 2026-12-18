# Every signing key registered on the tenant's registries, each key once.
data "kurra_signing_keys" "this" {
  tenant_id = kurra_tenant.staging.id
}

# Keys still active on at least one registry.
output "active_key_fingerprints" {
  value = [
    for k in data.kurra_signing_keys.this.keys : k.fingerprint
    if anytrue([for r in k.registries : r.revoked_at == null])
  ]
}
