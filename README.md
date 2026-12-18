# terraform-provider-kurra

[![test](https://github.com/kurra-dev/terraform-provider-kurra/actions/workflows/test.yml/badge.svg)](https://github.com/kurra-dev/terraform-provider-kurra/actions/workflows/test.yml)
[![License: MPL-2.0](https://img.shields.io/badge/License-MPL_2.0-brightgreen.svg)](LICENSE)

A Terraform provider for configuring [kurra](https://github.com/kurra-dev/kurra)
itself: organizations, tenants, registries, credentials, tokens, service
principals, roles, and the rest of a deployment's admin/control plane, through
kurra's REST API.

> **Not the Terraform registry mirror.** kurra can also act as a pull-through
> cache for the Terraform provider/module registry protocol (`terraform init`).
> That feature is unrelated to this provider, which configures a kurra
> deployment's own settings.

## Status

Pre-release. The provider tracks kurra's `main` branch, and only pre-release
versions (such as `0.0.1-prerelease`) have been tagged so far, so expect
breaking changes until a stable version such as `0.1.0`; see
[CHANGELOG.md](CHANGELOG.md).

Tagged releases are built and GPG-signed in the layout the
[Terraform Registry](https://registry.terraform.io/) expects, for publishing
there as `kurra-dev/kurra`. Builds are also attached to
[GitHub Releases](https://github.com/kurra-dev/terraform-provider-kurra/releases),
or you can build from source (see [Development](#development)).

### Releasing

Push a `v*` tag; [`release.yml`](.github/workflows/release.yml) runs
GoReleaser, which signs `SHA256SUMS` with the key in the `GPG_PRIVATE_KEY`
repository secret (unlocked by `PASSPHRASE`) and attaches
`terraform-registry-manifest.json`. The matching public key must be
registered under the `kurra-dev` namespace on the Registry, or it will reject
the release. If the Registry doesn't pick a new tag up, use **Resync** in the
provider's settings there rather than publishing the provider again.

## Requirements

| | |
|---|---|
| Terraform (or OpenTofu) | 1.11 or later: write-only attributes (`secret`, `secret_access_key`, `oidc_client_secret`) need it |
| kurra | the API revision recorded in [`openapi/SPEC_VERSION`](openapi/SPEC_VERSION) |
| Go | only to build from source; the version in [`go.mod`](go.mod) |

## Usage

```hcl
terraform {
  required_providers {
    kurra = {
      source = "kurra-dev/kurra"
      # Terraform installs a pre-release only when pinned exactly; a range
      # such as ">= 0.0.1" ignores pre-releases.
      version = "0.0.1-prerelease"
    }
  }
}

provider "kurra" {
  endpoint = "https://kurra.example.com" # or KURRA_ENDPOINT
  token    = var.kurra_token             # or KURRA_TOKEN
}

variable "kurra_token" {
  type      = string
  sensitive = true
}

resource "kurra_registry" "npm" {
  tenant_id    = var.tenant_id
  ecosystem    = "npm"
  kind         = "mirror"
  slug         = "npmjs"
  upstream_url = "https://registry.npmjs.org"
}

# A machine identity whose tokens outlive any one team member.
resource "kurra_service_principal" "ci" {
  tenant_id = var.tenant_id
  name      = "ci-publisher"
  role      = "publisher"
}

resource "kurra_service_principal_token" "ci" {
  tenant_id            = var.tenant_id
  service_principal_id = kurra_service_principal.ci.id
  name                 = "deploy"
  permissions          = ["npm:pull"]
  registry_scope       = "selected"
  registry_ids         = [kurra_registry.npm.id]
  expires_in_days      = 30
}
```

Prefer the `KURRA_ENDPOINT` and `KURRA_TOKEN` environment variables over
hardcoding a token. Full reference documentation for every resource and data
source lives in [`docs/`](docs/), and a worked example for each is under
[`examples/`](examples/).

## What it manages

| Resource | Notes |
|---|---|
| `kurra_organization` | Import-only: kurra can neither create nor delete organizations; destroy only removes it from state |
| `kurra_tenant`, `kurra_tenant_settings`, `kurra_org_settings` | Destroying a tenant is a soft delete on kurra |
| `kurra_registry` | Mirror or hosted, every ecosystem; in-place update |
| `kurra_upstream_credential` | Write-only `secret`, rotated with `secret_version`; optional upstream rate limit |
| `kurra_bucket` | A tenant's own S3-compatible storage |
| `kurra_role` | Custom roles (enterprise) |
| `kurra_token` | A personal token for the user the provider's token is attributed to; the plaintext is only available at creation |
| `kurra_service_principal`, `kurra_service_principal_token` | Machine identities and their tokens |
| `kurra_org_membership` | Enterprise |
| `kurra_sso_connection`, `kurra_sso_binding`, `kurra_sso_binding_order` | Enterprise; OIDC or SAML, with attribute-to-role bindings per tenant and their match order |
| `kurra_image_advisory_exception` | Lets image pulls through despite one vulnerability, until it expires |
| `kurra_network_allowlist_entry`, `kurra_registry_allowlist_entry` | Enterprise |
| `kurra_license_policy` | Enterprise |
| `kurra_workload_identity_trust_policy` | Enterprise; CI OIDC to short-lived tokens |

Data sources: `kurra_permissions`, `kurra_entitlements`, `kurra_usage`,
`kurra_artifacts`, `kurra_audit_events`, `kurra_security_advisories`,
`kurra_blocked_artifacts`, `kurra_oci_image`, `kurra_delivery_capabilities`
(what `delivery_mode = "redirect"` can do per registry kind),
`kurra_workload_identity_providers` (the CI providers a trust policy can name),
`kurra_image_advisories` and `kurra_oci_build_info` (a container image's
vulnerabilities and build provenance), `kurra_signing_keys`, `kurra_org_roles`,
`kurra_tenant_roles` and `kurra_sso_org_role_rules`.

Enterprise resources need the matching entitlement on your organization; kurra
answers with a 403 or 501 otherwise and the provider reports it as-is.

Not covered yet: APK package management, organization invites,
upstream-credential verification, user sessions, background jobs and queues,
blocked-artifact rechecks, registry cache purge, tenant restore, and the
trust-policy test endpoint (mostly imperative actions rather than state).
Issues and pull requests are welcome.

Left out on purpose: SSO pending account links. They are single-use (a used
link disappears), so Terraform would re-arm one on every apply.

## Authentication and multi-tenant configurations

A `provider "kurra"` block takes one token. kurra's RBAC limits tenant-scoped
resources (most of what this provider manages) to a token belonging to that
exact tenant, with no organization-level bypass. Organization-scoped resources
(`kurra_organization`, `kurra_tenant`, `kurra_org_settings`, and the
enterprise org-level resources) accept any token from a tenant in that
organization.

A configuration spanning several tenants therefore needs one provider block
per tenant, using `alias`:

```hcl
provider "kurra" {
  alias    = "staging"
  endpoint = "https://kurra.example.com"
  token    = var.staging_token
}

resource "kurra_tenant_settings" "staging" {
  provider  = kurra.staging
  tenant_id = kurra_tenant.staging.id
  settings  = jsonencode({ delivery_mode = "proxy" })
}
```

## Secrets and state

- `kurra_token.plaintext` and `kurra_service_principal_token.plaintext` are
  returned by kurra exactly once, at creation. They are stored in Terraform
  state (marked sensitive), so **protect your state**. They can't be recovered
  by `terraform import` or a refresh.
- `secret` (upstream credentials), `secret_access_key` (buckets) and
  `oidc_client_secret` (SSO) are write-only: they are never stored in state.
  Terraform can't see changes to a write-only value, so rotate an upstream
  credential by changing `secret_version` as well.

## Development

`make help` lists every target. The common loop:

```sh
make build     # go build ./...
make test      # unit tests; no network, no terraform binary needed
make testacc   # lifecycle tests: real terraform runs against an in-memory fake kurra
make ci        # what CI runs: fmt-check, vet, lint, test, build
make install   # go install . into $GOBIN
```

To try a local build, point Terraform at it with `dev_overrides` in
`~/.terraformrc` (or the file named by `TF_CLI_CONFIG_FILE`):

```hcl
provider_installation {
  dev_overrides {
    "kurra-dev/kurra" = "/path/to/go/bin" # `go env GOPATH`/bin, usually
  }
  direct {}
}
```

### Tests

- `make test` runs the unit tests, which cover the API client and provider
  configuration.
- `make testacc` runs the lifecycle tests in `internal/provider`. They drive
  real `terraform` against an in-memory stand-in for kurra's API
  (`fake_kurra_test.go`), so they need a `terraform` binary on your `PATH`
  (or `TF_ACC_TERRAFORM_PATH`) but no kurra instance. They run in parallel:
  keep new tests on `resource.ParallelTest`, with their own fake.
- `make testacc-race` adds the race detector and writes `coverage.out`.

### Regenerating the API client

`internal/client/gen/` is generated from the vendored OpenAPI spec in
`openapi/swagger.yaml`, which is itself generated from kurra's source (see
[`openapi/SPEC_VERSION`](openapi/SPEC_VERSION) for how and from which
commit). To pick up API changes:

1. Regenerate the spec from a newer kurra commit the same way, replace
   `openapi/swagger.yaml`, and update `openapi/SPEC_VERSION`.
2. Run `make generate` (Swagger 2.0 to OpenAPI 3 via `swagger2openapi`, which
   needs Node.js, then `oapi-codegen`).
3. Review the diff in `internal/client/gen/` and update the hand-written
   wrapper layer in `internal/client/*.go` for anything that changed shape.

### Docs

`docs/` is generated from each schema's descriptions and the files under
`examples/`. Never edit it by hand: change a schema or an example, run
`make docs`, and commit the diff. CI fails if `docs/` or the generated client
is stale.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Please report security issues
privately, as described in [SECURITY.md](SECURITY.md).

## License

[MPL-2.0](LICENSE)
