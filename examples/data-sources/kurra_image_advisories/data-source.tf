# The advisory evaluation of one mirrored image, by repository and digest.
data "kurra_image_advisories" "nginx" {
  tenant_id = kurra_tenant.staging.id
  name      = "library/nginx"
  digest    = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
}

locals {
  # not_evaluated means nothing is known yet, never that the image is clean.
  nginx_evaluated = contains(["evaluated", "stale"], data.kurra_image_advisories.nginx.state)
}

output "nginx_blocking_vulnerabilities" {
  value = [for v in data.kurra_image_advisories.nginx.vulnerabilities : v.id if v.blocks]
}
