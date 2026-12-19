# Serve a Docker registry on your own domain. Both DNS records have to exist
# before kurra accepts the hostname, so the registry depends on them.
data "kurra_registry_hostname_challenge" "this" {
  tenant_id = kurra_tenant.staging.id
}

resource "aws_route53_record" "docker" {
  zone_id = aws_route53_zone.example.zone_id
  name    = "docker.example.com"
  type    = "CNAME"
  ttl     = 300
  records = ["images.registry.example.net"] # <slug>.<registry base domain>
}

resource "aws_route53_record" "docker_challenge" {
  zone_id = aws_route53_zone.example.zone_id
  name    = "${data.kurra_registry_hostname_challenge.this.record_label}.docker.example.com"
  type    = "TXT"
  ttl     = 300
  records = [data.kurra_registry_hostname_challenge.this.record_value]
}

resource "kurra_registry" "images" {
  tenant_id = kurra_tenant.staging.id
  ecosystem = "docker"
  kind      = "hosted"
  slug      = "images"
  hostname  = "docker.example.com"

  depends_on = [
    aws_route53_record.docker,
    aws_route53_record.docker_challenge,
  ]
}
