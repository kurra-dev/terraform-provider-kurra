# Requires Terraform >= 1.11 (secret is a write-only attribute).
resource "kurra_upstream_credential" "npm" {
  tenant_id = kurra_tenant.staging.id
  name      = "npmjs"
  scheme    = "bearer"
  secret    = var.npm_token # write-only: never read back or stored in state

  # The upstream URL prefixes this credential may be sent to (1 to 25).
  allowed_upstreams = ["https://registry.npmjs.org/"]

  # Terraform can't see changes to a write-only attribute. Bump this
  # whenever you change `secret` to push the new value to kurra.
  secret_version = "1"
}

variable "npm_token" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "kurra_upstream_credential" "docker_hub" {
  tenant_id   = kurra_tenant.staging.id
  name        = "docker-hub"
  description = "Service account for Docker Hub pulls"
  scheme      = "basic"
  username    = "svc-kurra"
  secret      = var.docker_hub_password

  allowed_upstreams = ["https://registry-1.docker.io/"]

  # Stay under Docker Hub's per-account pull quota: every mirror using this
  # credential shares the cap. Omit burst to default it to the rate rounded up.
  upstream_rate_limit = {
    requests_per_second = 2
    burst               = 10
  }
}

variable "docker_hub_password" {
  type      = string
  sensitive = true
  ephemeral = true
}

# Import with: terraform import kurra_upstream_credential.npm <tenant_id>/<credential_id>
# (the secret cannot be recovered, so it must stay in your configuration)
