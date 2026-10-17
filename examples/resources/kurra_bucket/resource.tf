# Self-hosted S3-compatible endpoint (MinIO/RustFS) with a static key.
# Requires Terraform >= 1.11 (secret_access_key is a write-only attribute).
resource "kurra_bucket" "staging" {
  tenant_id         = kurra_tenant.staging.id
  bucket            = "kurra-staging-artifacts"
  region            = "us-east-1"
  auth_mode         = "static"
  endpoint          = "https://minio.internal.example.com"
  force_path_style  = true
  access_key_id     = var.minio_access_key_id
  secret_access_key = var.minio_secret_access_key
}

variable "minio_access_key_id" {
  type = string
}

variable "minio_secret_access_key" {
  type      = string
  sensitive = true
  ephemeral = true
}

# Real AWS, cross-account STS assume-role, with no long-lived secret:
resource "kurra_bucket" "prod" {
  tenant_id = kurra_tenant.prod.id
  bucket    = "acme-kurra-prod"
  region    = "us-east-1"
  auth_mode = "assume_role"
  role_arn  = "arn:aws:iam::123456789012:role/kurra-assume"
}

output "prod_bucket_trust_policy" {
  value = kurra_bucket.prod.trust_policy
}
