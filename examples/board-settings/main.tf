terraform {
  required_providers {
    turingpi = {
      source  = "freed-dev-llc/turingpi"
      version = "~> 2.0.0"
    }
  }
}

provider "turingpi" {}

data "turingpi_health" "board" {}

output "health" {
  description = "Board health document from the BMC."
  value       = data.turingpi_health.board.document
}

resource "turingpi_hostname" "board" {
  name = "turingpi"
}

resource "turingpi_ntp" "board" {
  servers = ["pool.ntp.org"]
}

resource "turingpi_cooling" "fan" {
  device = "cooling_device0"
  mode   = "auto"
}
