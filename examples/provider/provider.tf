terraform {
  required_providers {
    turingpi = {
      source  = "freed-dev-llc/turingpi"
      version = "~> 2.0"
    }
  }
}

# The account comes from TURINGPI_USERNAME and TURINGPI_PASSWORD.
provider "turingpi" {
  endpoint = "https://turingpi.local"
}
