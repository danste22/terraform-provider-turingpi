// Command terraform-provider-turingpi is a Terraform provider for the Turing Pi 2.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/freed-dev-llc/turingpi-terraform-provider/provider"
)

var version = "dev" // the release sets it

func main() {
	debug := flag.Bool("debug", false, "run so that a debugger such as delve can attach")
	flag.Parse()
	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/freed-dev-llc/turingpi",
		Debug:   *debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
