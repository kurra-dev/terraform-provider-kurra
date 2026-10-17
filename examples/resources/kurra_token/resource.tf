# A personal token for the user the provider's own token is attributed to,
# minted in that token's current tenant. For a machine identity use
# kurra_service_principal_token instead.
#
# plaintext is only ever populated by this resource's own create. It
# cannot be recovered by refresh or `terraform import`. Consume it
# immediately (e.g. write to a secret manager in the same apply).
resource "kurra_token" "ci" {
  name            = "ci-deploy"
  permissions     = ["npm:pull", "oci:pull"]
  registry_ids    = [kurra_registry.npm.id]
  expires_in_days = 30
}

output "ci_token_plaintext" {
  value     = kurra_token.ci.plaintext
  sensitive = true
}

# Import with: terraform import kurra_token.ci <token_id>
# (the plaintext is not recoverable)
