# Security Policy

## Reporting a vulnerability

Please **do not** open a public issue for a security problem.

Report it privately through GitHub:
<https://github.com/kurra-dev/terraform-provider-kurra/security/advisories/new>
("Report a vulnerability" on the repository's Security tab).

Include what you found, the provider version, how to reproduce it, and the
impact you expect. We'll acknowledge the report, keep you updated while we
investigate, and credit you in the advisory if you want.

## Scope

This policy covers this repository: the provider's own code and its release
artifacts. Problems in kurra itself (the server) belong to the
[kurra repository](https://github.com/kurra-dev/kurra), and problems in
Terraform or its libraries to their own projects.

Examples of what we want to hear about:

- a secret (token, credential, bucket key, client secret) written to state,
  logs or error messages when it shouldn't be;
- a write-only attribute that ends up persisted;
- certificate or credential handling flaws in the client;
- a release artifact that doesn't match its published checksums.

## Supported versions

The provider is pre-release. Fixes land on `main` and ship in the next
release; once there are tagged releases, only the latest minor version is
supported.

## Handling secrets with this provider

- `plaintext` on `kurra_token` and `kurra_service_principal_token` is stored,
  marked sensitive, in Terraform state. Use an encrypted remote backend and
  restrict access to state.
- Prefer the `KURRA_TOKEN` environment variable (or a sensitive variable) over
  a literal in configuration, and use short-lived tokens with the narrowest
  `permissions` and `registry_ids` that work.
