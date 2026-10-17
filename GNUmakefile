# terraform-provider-kurra — run `make help` (or just `make`) to list
# available targets. Self-documenting `help` target adapted from:
# https://www.thapaliya.com/en/writings/well-documented-makefiles/

SHELL := /usr/bin/env bash
.DEFAULT_GOAL := help

##@ General

.PHONY: help
help: ## Display this help
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

##@ Build

.PHONY: build
build: ## go build ./...
	go build ./...

.PHONY: install
install: ## go install . into $GOBIN — pair with dev_overrides, see README.md
	go install .

##@ Test

.PHONY: test
test: ## Unit tests (internal/client, internal/provider) — no network, no live kurra instance
	go test ./internal/client/... ./internal/provider/...

# The TestAcc* lifecycle tests run real `terraform` against an in-memory fake
# kurra (internal/provider/fake_kurra_test.go): they need the terraform (or
# tofu, via TF_ACC_TERRAFORM_PATH) binary but no live kurra instance. Tests use
# resource.ParallelTest with their own fake each, so they scale with -parallel;
# keep new ones parallel, except any that need t.Setenv.
.PHONY: testacc
testacc: ## Lifecycle tests (TF_ACC=1) — real terraform runs against an in-memory fake kurra; needs a terraform binary
	TF_ACC=1 go test ./internal/provider/... -run TestAcc -v -parallel 8 -timeout 20m

# Same, with the race detector and a coverage profile (coverage.out).
.PHONY: testacc-race
testacc-race: ## testacc with -race and coverage; what to run when changing the fake or shared test state
	TF_ACC=1 go test ./internal/provider/... -race -parallel 8 -coverprofile=coverage.out -timeout 20m

##@ Code quality

.PHONY: fmt
fmt: ## Format the codebase in place
	gofmt -s -w .

.PHONY: fmt-check
fmt-check: ## Fail if any file needs gofmt, without writing changes — what CI runs
	@unformatted="$$(gofmt -s -l .)"; \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt needed on:"; echo "$$unformatted"; exit 1; \
	fi

.PHONY: vet
vet: ## go vet ./...
	go vet ./...

.PHONY: lint
lint: ## Run golangci-lint (requires it installed: https://golangci-lint.run)
	golangci-lint run ./...

##@ Codegen & docs

# generate rebuilds internal/client/gen from the vendored OpenAPI spec:
# Swagger 2.0 -> OpenAPI 3 (swagger2openapi, requires Node.js) -> Go
# client (oapi-codegen). Bump openapi/swagger.yaml + openapi/SPEC_VERSION
# from a newer kurra commit before running this if the API has changed.
.PHONY: generate
generate: ## Regenerate internal/client/gen from openapi/swagger.yaml
	# --patch: kurra's swag annotations sometimes omit `required: true` on a path
	# parameter (the tool reports these as "Patchable"); path parameters are always required.
	npx --yes swagger2openapi --patch openapi/swagger.yaml -o openapi/.openapi3.tmp.yaml
	cd tools && go generate ./...
	rm -f openapi/.openapi3.tmp.yaml
	gofmt -s -w internal/client/gen

.PHONY: generate-check
generate-check: generate ## Fail if internal/client/gen is stale relative to the vendored spec — what CI runs
	@git diff --exit-code -- internal/client/gen || \
		(echo "internal/client/gen is stale, run 'make generate' and commit the diff" && exit 1)

.PHONY: docs
docs: ## Regenerate docs/ from schemas + examples/ (tfplugindocs)
	go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs@latest generate

.PHONY: docs-check
docs-check: docs ## Fail if docs/ is stale relative to schemas + examples/ — what CI runs
	@git diff --exit-code -- docs || \
		(echo "docs/ is stale, run 'make docs' and commit the diff" && exit 1)

##@ CI

.PHONY: ci
ci: fmt-check vet lint test build ## Run the full suite CI runs
