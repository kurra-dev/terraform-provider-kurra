# Tags resolved for one cached OCI image. Tag list only; the
# manifest/history/chart-metadata breakdowns behind the console's
# package-detail Layers panel are out of scope for this data source.
data "kurra_oci_image" "nginx" {
  tenant_id = kurra_tenant.staging.id
  ecosystem = "docker"
  name      = "library/nginx"
}

output "nginx_tags" {
  value = [for t in data.kurra_oci_image.nginx.tags : t.tag]
}
