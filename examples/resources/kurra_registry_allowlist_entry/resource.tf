# Restricts which client CIDRs may pull through this mirror registry at all.
# Unrelated to kurra_network_allowlist_entry, which allows kurra's own
# outbound connection *to* a private upstream target.
resource "kurra_registry_allowlist_entry" "office_network" {
  tenant_id   = kurra_tenant.staging.id
  registry_id = kurra_registry.docker_hub.id
  cidr        = "203.0.113.0/24"
}

# Import with: terraform import kurra_registry_allowlist_entry.office_network <tenant_id>/<registry_id>/<cidr>
