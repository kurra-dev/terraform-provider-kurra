# The built-in organization roles, what each grants, and whether this
# organization's license lets it assign them.
data "kurra_org_roles" "this" {
  organization_id = kurra_organization.this.id
}

output "assignable_org_roles" {
  value = [for r in data.kurra_org_roles.this.roles : r.name if r.licensed]
}
