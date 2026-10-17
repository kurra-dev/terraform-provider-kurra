# Contributing

Thanks for helping improve the kurra Terraform provider. Bug reports, doc
fixes, new resources and test improvements are all welcome.

By participating you agree to follow the [Code of Conduct](CODE_OF_CONDUCT.md).
Report security problems privately, as described in [SECURITY.md](SECURITY.md),
not in a public issue.

## Before you start

- For a bug, search the existing issues, then open one with the provider and
  Terraform versions, a minimal configuration and the error output.
- For a new resource or a larger change, open an issue first so we can agree on
  the shape (attribute names, replace vs. update behaviour) before you write
  code.
- Small fixes can go straight to a pull request.

## Setup

You need the Go version in [`go.mod`](go.mod) and a `terraform` (or `tofu`)
binary. Node.js is only needed for `make generate`.

```sh
git clone https://github.com/kurra-dev/terraform-provider-kurra
cd terraform-provider-kurra
make ci        # fmt-check, vet, lint, unit tests, build
make testacc   # lifecycle tests against an in-memory fake kurra
```

`golangci-lint` must be installed for `make lint`
(<https://golangci-lint.run>). `make help` lists every target.

## Making a change

The layout:

| Path | What it is |
|---|---|
| `internal/client/` | Hand-written wrapper over the generated client: one file per API area |
| `internal/client/gen/` | Generated from `openapi/swagger.yaml`; never edit by hand |
| `internal/provider/` | Resources and data sources |
| `examples/` | One example per resource and data source, used in the docs |
| `docs/` | Generated; never edit by hand |

When you change something:

1. **Schema or behaviour:** update the resource, its `MarkdownDescription`s and
   its example under `examples/`, then run `make docs` and commit the diff.
2. **API surface:** a new or changed kurra endpoint means a new
   `openapi/swagger.yaml`; see "Regenerating the API client" in the
   [README](README.md#regenerating-the-api-client). Don't edit generated code.
3. **Tests:** add them with the change (see below).
4. **Changelog:** add a line under "Unreleased" in [CHANGELOG.md](CHANGELOG.md)
   for anything a user would notice, and call out breaking changes.

Before opening a pull request, `make ci` and `make testacc` must pass, and
`make docs-check` and `make generate-check` must show no diff. CI runs all of
them.

## Tests

Every resource and data source is covered at two levels:

- **Client tests** (`internal/client/*_test.go`) run the wrapper against an
  `httptest` server. Add a case when you add or change a client function.
- **Lifecycle tests** (`internal/provider/*_acc_test.go`) run real `terraform`
  against `fakeKurra` (`fake_kurra_test.go` and `fake_kurra_more_test.go`), an
  in-memory stand-in for the endpoints we use. For a new resource, teach the
  fake its routes and cover: create, an empty re-plan, in-place update (if
  supported), import, destroy, and the failure paths. Add a row to the
  failure matrix in `failure_matrix_acc_test.go`; it checks create, refresh and
  delete failures for you.

Conventions:

- Use `resource.ParallelTest` and give each test its own fake via
  `newFakeKurra(t)`. The only exception is a test that needs `t.Setenv`.
- Assert on kurra's behaviour (what was sent, what was cleared), not only on
  state.
- The fake is our reading of kurra's wire format. If you find the real server
  disagrees with it, fix the fake and say so in the pull request.
- `make testacc-race` runs everything with the race detector; use it if you
  touch shared test state.

## Code style

- `gofmt -s` and `golangci-lint` (config in `.golangci.yml`) are enforced.
- Match the surrounding code: naming, comment density, error wrapping.
- Comments explain why, not what. Keep a comment when it records a kurra
  quirk (an endpoint that doesn't exist, a field that is never echoed back).
- Treat secrets carefully: never log them, never put a write-only value in
  state, and mark server-generated secrets `Sensitive`.

## Pull requests

- Keep each PR focused on one change.
- Describe what changed and why, and link the issue.
- A maintainer will review; expect some back and forth.
- Write the PR title so it reads well as a commit message.

## Licensing

The provider is licensed under [MPL-2.0](LICENSE). By contributing you agree
your contribution is licensed under the same terms.
