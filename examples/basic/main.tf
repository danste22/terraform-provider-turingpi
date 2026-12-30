terraform {
  required_providers {
    turingpi = {
      source  = "freed-dev-llc/turingpi"
      version = "~> 2.0"
    }
  }
}

# The account comes from TURINGPI_USERNAME and TURINGPI_PASSWORD, and another
# address than https://turingpi.local from TURINGPI_ENDPOINT.
provider "turingpi" {}

resource "turingpi_power" "node" {
  for_each = toset(["1", "2"])

  node  = tonumber(each.key)
  state = "on"
}
