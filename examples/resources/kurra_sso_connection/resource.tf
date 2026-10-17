# OIDC. Requires Terraform >= 1.11 (oidc_client_secret is write-only).
resource "kurra_sso_connection" "okta" {
  organization_id = kurra_organization.this.id
  name            = "Okta"
  protocol        = "oidc"
  oidc_issuer     = "https://acme.okta.com"
  oidc_client_id  = "0oa1b2c3d4e5f6g7h8i9"

  # Write-only: bump the version whenever the secret changes to rotate it.
  oidc_client_secret         = var.okta_client_secret
  oidc_client_secret_version = "1"

  # Optional default mapping for logins that match no kurra_sso_mapping_rule.
  # Leave both unset to refuse them.
  default_tenant_id = kurra_tenant.staging.id
  default_role      = "reader"
}

variable "okta_client_secret" {
  type      = string
  sensitive = true
  ephemeral = true
}

# Register these at the identity provider:
output "okta_redirect_uri" {
  value = kurra_sso_connection.okta.callback_url
}

# SAML: either give kurra the identity provider's metadata document...
resource "kurra_sso_connection" "adfs" {
  organization_id       = kurra_organization.this.id
  name                  = "ADFS"
  protocol              = "saml"
  saml_idp_metadata_xml = file("${path.module}/adfs-metadata.xml")
}

# ...or the individual fields.
resource "kurra_sso_connection" "adfs_manual" {
  organization_id    = kurra_organization.this.id
  name               = "ADFS (manual)"
  enabled            = false
  protocol           = "saml"
  saml_idp_sso_url   = "https://adfs.acme.example.com/adfs/ls"
  saml_idp_entity_id = "https://adfs.acme.example.com/adfs/services/trust"
  saml_idp_cert_pem  = file("${path.module}/adfs-idp-cert.pem")
}

# Import with: terraform import kurra_sso_connection.okta <organization_id>/<connection_id>
