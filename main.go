// Command terraform-provider-kurra serves the kurra Terraform provider
// over the plugin protocol. See internal/provider for the actual implementation.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/kurra-dev/terraform-provider-kurra/internal/provider"
)

// version is set by goreleaser at build time via -ldflags; "dev" for
// local `go install`/`go run` builds.
var version = "dev"

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "run the provider with support for debuggers like delve")
	flag.Parse()

	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/kurra-dev/kurra",
		Debug:   debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
