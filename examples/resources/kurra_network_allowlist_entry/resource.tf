# Allows an org-wide private/loopback upstream target that would
# otherwise be rejected as an SSRF risk (e.g. a self-hosted registry
# reachable only over a VPN/private-peering link).
resource "kurra_network_allowlist_entry" "internal_registry" {
  organization_id = kurra_organization.this.id
  prefix          = "10.20.0.0/16"
  description     = "Internal Artifactory mirror, reachable over the site-to-site VPN"
}

# A hostname pattern works too, not just a CIDR:
resource "kurra_network_allowlist_entry" "internal_domain" {
  organization_id = kurra_organization.this.id
  prefix          = "*.registry.internal.acme.example.com"
}

# Import with: terraform import kurra_network_allowlist_entry.internal_registry <organization_id>/<entry_id>
