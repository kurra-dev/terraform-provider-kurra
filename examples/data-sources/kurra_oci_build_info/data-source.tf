# Build information of one platform image, as the upstream reports it
# (unverified). One entry per Docker mirror the image was pulled through;
# empty when none recorded it.
data "kurra_oci_build_info" "app" {
  tenant_id = kurra_tenant.staging.id
  name      = "acme/app"
  digest    = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
}

output "app_sources" {
  value = [for b in data.kurra_oci_build_info.app.builds : b.annotations.source]
}

output "app_builders" {
  value = [for b in data.kurra_oci_build_info.app.builds : b.attestation.builder_id if b.attestation != null]
}
