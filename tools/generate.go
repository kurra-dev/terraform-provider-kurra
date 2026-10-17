// Package tools holds the oapi-codegen generate directive below.
// `make generate` is the intended entrypoint (it also runs the
// swagger2openapi conversion step this alone can't do); see
// GNUmakefile.
package tools

//go:generate go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.0 -config oapi-codegen-config.yaml ../openapi/.openapi3.tmp.yaml
