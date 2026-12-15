package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/fmurodov/terraform-provider-rebrickable/internal/provider"
)

//go:generate go tool tfplugindocs generate -provider-name rebrickable

// Set by GoReleaser.
var version = "dev"

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "run with support for debuggers like delve")
	flag.Parse()

	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/fmurodov/rebrickable",
		Debug:   debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
