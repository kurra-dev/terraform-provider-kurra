# WARNING: creating an org's FIRST membership permanently closes kurra's
# "bootstrap window" for any unattributed token (e.g. a bootstrap admin
# token) on that org, with no way back in through the API. Make sure
# the token driving this apply is itself a real, attributed user before
# applying this against an org with zero existing memberships.
resource "kurra_org_membership" "alice_owner" {
  organization_id = kurra_organization.this.id
  user_id         = "user_01hx..."
  role            = "owner"
}

# Import with: terraform import kurra_org_membership.alice_owner <organization_id>/<user_id>
