# Changelog

## Unreleased

- **Tracks kurra `0566a6b6`** (main; enterprise `eeed248`). A custom registry
  hostname outside the registry base domain now needs a TXT record as well as
  the CNAME before kurra accepts it. New data source
  `kurra_registry_hostname_challenge` returns the record, which is the same for
  every hostname of a tenant and never changes. Hostnames already claimed are
  not affected.
- **Tracks kurra `1adb846d`** (main; enterprise `5f0328b`). Breaking, but this
  provider is still unreleased:
  - `kurra_sso_mapping_rule` is replaced by **`kurra_sso_binding`**: kurra
    replaced mapping rules with bindings. A binding grants `role` in one tenant
    to people whose `attribute` holds `value`; with neither set it is the
    tenant's catch-all. `role`, `attribute` and `value` now change in place
    (switching between a catch-all and an explicit binding replaces it), `match`
    is gone, and new computed `catch_all` and `position` (the first matching
    explicit binding of a tenant wins). Import ID:
    `<organization_id>/<connection_id>/<binding_id>`.
  - `kurra_sso_connection`: `default_tenant_id` and `default_role` are gone;
    use a catch-all `kurra_sso_binding` per tenant instead. New computed
    `managed` (a connection a self-hosted instance's config file defines).
  - `kurra_workload_identity_trust_policy` is now tenant-scoped, as on kurra:
    `organization_id` is computed instead of required, the calling token's
    current tenant must be `tenant_id` (`workload_identity:write` and
    `service_principals:write` there), and the import ID is
    `<tenant_id>/<policy_id>`.
  - `data.kurra_workload_identity_providers`: takes `tenant_id` instead of
    `organization_id`.
  - New in this API, now exposed:
    - `kurra_upstream_credential`: optional `upstream_rate_limit`
      (`requests_per_second`, `burst`) caps the calls kurra makes with the
      credential across every mirror that uses it; removing it removes the cap.
    - New resource `kurra_sso_binding_order`: the match order of a tenant's
      explicit SSO bindings. Destroying it leaves the order in place.
    - New resource `kurra_image_advisory_exception`: lets container image
      pulls through despite one vulnerability, until `expires_at`, for every
      image or one digest and every package or one component.
    - New data sources: `kurra_image_advisories` (an image's SBOM checked
      against OSV), `kurra_oci_build_info` (base image, source and BuildKit
      provenance), `kurra_signing_keys`, `kurra_org_roles`,
      `kurra_tenant_roles` and `kurra_sso_org_role_rules`.
  - Not exposed: SSO pending account links (arming, revoking and listing
    them, and the unclaimed accounts they are for): single-use links are an
    operational step, not configuration Terraform can usefully hold. Also
    the full advisory list of one security advisory row and the Homebrew
    protocol routes.
- Fix: the provider warned "Unexpected kurra token format" for every current
  token. kurra's token prefix is `kurra_` (it was `cg_`); the format check and
  docs now match.
- **Tracks kurra `b4bc665c`** (main). Breaking, but this provider is still
  unreleased:
  - `kurra_upstream_credential`: new required `allowed_upstreams` (1 to 25
    upstream URL prefixes the credential may be sent to); kurra now rejects a
    create without it.
  - `kurra_license_policy`: new `unknown_action` (`block`, the default, or
    `allow`) for packages whose license cannot be read.
  - `kurra_tenant`: `max_upstreams` is gone (kurra removed it).
  - `kurra_organization`: `max_tenants` is gone (kurra no longer returns it on
    the organization; the limit is `max_tenants` on `data.kurra_entitlements`).
  - `data.kurra_entitlements`: `max_upstreams`, `hosted_registry`,
    `osv_proactive_sync`, `private_network_allowlist` and `private_registry`
    are gone; new `max_mirrors`, `max_hosted_registries` and
    `max_registry_hostnames`.
  - `kurra_registry`: custom hostnames. `hostname` is settable on create (for
    docker, terraform and OCI helm registries) and `slug` is now optional when
    it is given (kurra derives it). Changing `hostname` later makes the new
    host the primary in place; the previous primary keeps serving. New
    computed `hostnames` lists every host, primary first.
  - `data.kurra_security_advisories`: each package row gains `worst_epss`,
    `kev_count`, `kev_ransomware` and `worst_kev` (CISA Known Exploited
    Vulnerabilities), and each advisory gains `epss`.
  - Not exposed: releasing a non-primary registry hostname
    (`DELETE /tenants/{id}/registry-hostnames/{hostname}`), and signature keys
    (the `cosign` and `notation` key types), because the provider has no
    signing-key resource.

- **Tracks kurra `0313ae69`** (main), which includes the request-optionality
  fix. `data.kurra_artifacts` packages gain a computed `hosted` attribute (true for
  a package published to a hosted registry). The new `GET /discovery` and
  tenant purge endpoints are deliberately not exposed: purge is an irreversible
  asynchronous operation that doesn't fit Terraform's model.
- **Tracks kurra `fbdcad78`** (main; enterprise `e4b3d28`) after a further API
  refactor. Breaking, but this provider is still unreleased:
  - `kurra_token` now mints a personal token through `POST /me/tokens` (kurra
    removed its tenant-scoped token endpoints): `permissions` is required,
    `role`, `tenant_id` and `user_id` are gone as inputs, and the token's id
    alone imports it. For machine identities use `kurra_service_principal_token`.
  - `kurra_sso_connection` can be updated in place (everything but `protocol`)
    and gained `name`, `enabled`, `oidc_scopes`, `saml_idp_metadata_xml`,
    `oidc_client_secret_version` (rotate the write-only secret) and computed
    `status`, `has_client_secret` and the URLs to register at the identity
    provider. The default mapping (`default_tenant_id` + `default_role`) is now
    optional.
  - New `kurra_sso_mapping_rule` (attribute value to a role in one tenant).
  - `kurra_workload_identity_trust_policy` updates in place (everything but
    `organization_id`, `provider_name` and `tenant_id`).
  - `kurra_tenant`: `slug` is optional (kurra derives it), new create-only
    `grant_creator`; destroying is a soft delete.
  - `kurra_organization`: kurra has no delete endpoint, so destroy only removes
    it from state.
  - `kurra_registry` sends `strict_mode` on create.
  - `data.kurra_entitlements`: `advisory_quarantine` is now `advisory_block`;
    new `edition`, `minimum_age` and `registry_signatures`.
  - `data.kurra_security_advisories`: the `decision` filter no longer has
    `quarantine`.
  - New data sources: `kurra_blocked_artifacts` (what the gates are refusing,
    with status/gate/ecosystem filters and paging), `kurra_delivery_capabilities`
    (what redirect delivery can do per registry kind) and
    `kurra_workload_identity_providers` (the CI providers a trust policy can name).
  - `make generate` runs `swagger2openapi --patch` (kurra's restore endpoint
    leaves `required: true` off a path parameter).

- **Tracks kurra `a21d5658`** (main; enterprise `89fce0f`) after its API
  refactor. Breaking, but this provider is still unreleased:
  - Tenant roles are now `admin`, `security_manager`, `publisher`, `reader`
    and `auditor` (`member`/`read_only` are gone): `kurra_token.role`,
    `kurra_sso_connection.default_role`.
  - New `kurra_service_principal` and `kurra_service_principal_token`.
  - `kurra_workload_identity_trust_policy` no longer takes `role`: it names a
    `service_principal_id` plus `permissions`, `registry_scope` and
    `registry_ids`, and gained `repository_id`/`repository_owner_id`.
  - `kurra_token` gained `permissions`, `registry_ids`, `expires_in_days`,
    `never_expires`, and reads back `expires_at`/`service_principal_id`.
  - `kurra_registry_token_scope` and `data.kurra_storage` are removed (kurra
    dropped their endpoints; scope a token with `registry_ids` instead).
  - `kurra_registry` accepts the `apk` ecosystem and a `delivery_mode`
    setting; `kurra_bucket` gained `can_presign`/`has_content` and
    `public_endpoint` now applies to both auth modes; `kurra_usage` gained
    `bytes_redirected`.

- **Tracks kurra `8fefe1d`** (main; enterprise `e994b9c`), whose registry
  model replaced the per-ecosystem upstream stores. Breaking, but this
  provider is still unreleased:
  - New `kurra_registry` (mirror or hosted, every ecosystem, in-place
    update) replaces `kurra_upstream`, `kurra_apt_upstream`,
    `kurra_composer_upstream`, `kurra_rpm_upstream` and
    `kurra_helm_registry`. Destroying one only soft-removes it: kurra never
    reuses a slug.
  - New `kurra_upstream_credential` (named, tenant-wide, in-place update,
    `secret_version` to rotate the write-only secret) replaces
    `kurra_credential`, which was keyed by ecosystem/upstream. Mirrors
    reference it through `upstream_credential_id`.
  - `kurra_upstream_allowlist_entry` and `kurra_upstream_token_scope` are now
    `kurra_registry_allowlist_entry` and `kurra_registry_token_scope`, keyed
    by `registry_id`.
- Earlier in this cycle (kurra `7920328`): `kurra_tenant_settings` reads the
  tenant's own override map via `?include=own`; `kurra_security_advisories`
  gained multi-value `ecosystem`, `decision`, `total` and per-row advisory
  detail; `kurra_bucket` gained `public_endpoint` and
  `allow_private_endpoint`; `kurra_role` reports `member_count`/`token_count`;
  `kurra_entitlements` gained `hosted_registry`.

- Initial provider scaffold: `terraform-plugin-framework` setup, OpenAPI
  client-generation pipeline (`swagger2openapi` + `oapi-codegen` against a
  vendored copy of kurra's `docs/openapi/swagger.yaml`).
- `kurra_organization` (import-only; kurra has no API to create an
  organization).
- `kurra_tenant`.
- `kurra_tenant_settings`.
- `kurra_org_settings`.
- `kurra_upstream`, `kurra_apt_upstream` (RequiresReplace, since there is no update endpoint).
- `kurra_credential` (write-only `secret`, RequiresReplace).
- `kurra_token` (`plaintext` populated only by create; RequiresReplace).
- `kurra_bucket` (real in-place update; write-only `secret_access_key`).
- `kurra_role`, `kurra_org_membership`, `kurra_sso_connection`,
  `kurra_network_allowlist_entry`, `kurra_upstream_allowlist_entry`,
  `kurra_upstream_token_scope`, `kurra_license_policy`,
  `kurra_helm_registry` (enterprise tier). `kurra_role`/`kurra_helm_registry`
  have real single-item GETs; the rest list-scan (unpaginated) or, for
  the two `upstream_access` resources, have no server-assigned id at
  all, so they are keyed by their natural attributes instead. `kurra_role` is the
  only resource in the whole provider with a genuine full in-place
  `Update`.
- Validated the enterprise-tier resources end-to-end (apply/plan/destroy, zero drift) against a
  live kurra enterprise instance. Found two real kurra bugs in the
  process, both independent of this provider:
  - `enterprise/netallowlist/postgres/postgres.go`'s `AddEntry` passes
    an unattributed caller's empty `UserID` straight into a
    uuid-typed `created_by` column with no empty-to-NULL conversion, so
    any token minted with no `user_id` (e.g. the bootstrap admin
    token) gets a `500` creating a network allowlist entry.
    `kurra_network_allowlist_entry` is excluded from the live-test
    config pending a fix.
  - Creating an org's *first* `kurra_org_membership` permanently closes
    kurra's org "bootstrap window" (`enterprise/orgrbac`'s
    `CanActOnOrg`) for any unattributed token, with no way back in
    through the API. This was confirmed live and required a direct database
    `DELETE` to recover. `kurra_org_membership`'s CRUD is covered by
    unit tests only; a repeatable apply/destroy cycle isn't safe
    against a shared dev environment with a bootstrap token.
- Fixed `kurra_tenant`'s `Read` making a 403 "tenant mismatch" against a
  live enterprise server: it called the tenant-scoped `GET
  /tenants/{tenant_id}` (gated to a token belonging to that exact tenant),
  which fails for the org-admin token `Create` itself requires. `Read`
  now lists `GET /organizations/{org_id}/tenants` and matches by id,
  consistent with Create/Update/Delete's org-scoped auth model. Validated
  end-to-end (apply/plan/destroy, zero drift) against a live kurra
  enterprise instance.
- Read-only data sources: `kurra_permissions` (the RBAC registry
  `kurra_role.permissions` is validated against), `kurra_storage`
  (server-wide default backend), `kurra_entitlements` (an org's licensed
  enterprise feature set), `kurra_usage` (a tenant's per-ecosystem
  counters), `kurra_security_advisories` and `kurra_audit_events`
  (one page at a time; `cursor`/`limit` inputs and computed
  `has_more`/`next_cursor` mirror the API's own pagination directly,
  rather than this provider auto-paginating an unbounded, live-growing
  log to completion), `kurra_artifacts` (the cached-artifact catalog
  search, every filter the endpoint supports), and `kurra_oci_image`
  (tags resolved for one docker/helm image; the manifest/history/
  chart-metadata breakdowns behind the console's Layers panel are out of
  scope). Validated end-to-end against a live kurra enterprise instance:
  all 8 read real data correctly on `apply`, and re-`plan` showed zero
  changes.
- Docs and examples: an `examples/resources/kurra_*/resource.tf` for
  every resource and `examples/data-sources/kurra_*/data-source.tf` for
  every data source; `docs/` is
  now fully generated via `make docs` (`tfplugindocs`) from those
  examples plus each schema's `MarkdownDescription`. Added the
  Terraform-registry-mirror naming-disambiguation paragraph to
  `kurra_apt_upstream` (it was already on `kurra_upstream`, but missing
  here).
- CI scaffolding (not yet exercised, as nothing is pushed): `.github/workflows/test.yml`
  (fmt/vet/lint/build/unit-tests, plus `generate-check`/`docs-check`
  jobs that fail on a stale `internal/client/gen` or `docs/`) and
  `.github/workflows/release.yml` (goreleaser on a `v*` tag push, once
  one exists). `.goreleaser.yml` added: per-OS/arch archives, unsigned
  `SHA256SUMS`, GitHub Releases only, with no Terraform Registry publish, so
  no GPG signing setup. New `make fmt-check`/`generate-check`/`docs-check`
  targets back the new CI jobs; `make ci` now runs the full local suite
  (`fmt-check vet lint test build`) instead of just `vet test build`.
- Fixed a real (if harmless) lint bug caught while wiring `lint` into
  `make ci`: `tools/generate.go`'s package doc comment contained the
  literal substring `// go:generate` (a space after `//`, in prose, not
  a directive), which `golangci-lint`'s staticcheck flagged as an
  ineffectual directive. Reworded the comment; the real `//go:generate`
  directive two lines down (no space) was always correct and unaffected.
- `GNUmakefile` now follows kurra's own self-documenting Makefile
  pattern: `##@ <Category>` section headers, a trailing `## description`
  on every target, and a `help` target (the new `.DEFAULT_GOAL`) that
  renders them — `make` or `make help` lists everything grouped by
  category instead of requiring a read of the file itself.
- Synced to kurra `main` at `ea119d8` (enterprise submodule `f0bd9ee`;
  uncommitted work in progress excluded). The spec kurra commits under
  `docs/openapi/` is stale relative to its enterprise submodule (it omits
  the workload-identity, Composer, RPM and RubyGems routes), so
  `openapi/swagger.yaml` is now regenerated with kurra's own
  `openapi-gen` invocation against a clean checkout of that commit;
  `openapi/SPEC_VERSION` documents this. New resources from the
  additions: `kurra_composer_upstream` and `kurra_rpm_upstream`
  (tenant-scoped, like `kurra_apt_upstream`, plus a `kind` of `mirror` or
  `published`), and `kurra_workload_identity_trust_policy` (enterprise,
  org-scoped: lets a CI workload exchange its OIDC token for a short-lived
  kurra token; the attribute is `provider_name` because `provider` is a
  reserved Terraform meta-argument). `kurra_entitlements` gains
  `workload_identity`. Not modeled: the workload-identity exchange call
  (made by CI, not Terraform), package upload/publish endpoints, the
  RubyGems/Composer/RPM wire protocols, and API-token expiry (only
  minted by the exchange, never settable via `POST .../tokens`).
