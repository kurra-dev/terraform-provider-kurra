# kurra_organization is import-only; kurra has no API to create an
# organization. Import an existing one, then manage its name from here:
#
#   terraform import kurra_organization.this org_01hx...
#
# kurra has no endpoint to delete an organization, so `terraform destroy`
# only removes it from state.
resource "kurra_organization" "this" {
  id   = "org_01hx..."
  name = "Acme Corp"
}
