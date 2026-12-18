# The organization role rules of a connection defined in a self-hosted
# instance's config file (auth.mapping.org_roles). Any other connection has
# none, so the list is empty.
data "kurra_sso_org_role_rules" "okta" {
  organization_id = kurra_organization.this.id
  connection_id   = kurra_sso_connection.okta.id
}

output "okta_owner_groups" {
  value = [for r in data.kurra_sso_org_role_rules.okta.rules : r.value if r.org_role == "owner"]
}
