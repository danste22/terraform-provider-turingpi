terraform {
  required_providers {
    turingpi = {
      source  = "freed-dev-llc/turingpi"
      version = "~> 2.0"
    }
  }
}

provider "turingpi" {}

data "turingpi_health" "board" {}

output "health" {
  description = "Load, memory, flash storage and clock of the BMC."
  value       = data.turingpi_health.board
}

resource "turingpi_hostname" "board" {
  name = "turingpi"
}

resource "turingpi_ntp" "board" {
  servers = ["pool.ntp.org"]
}

resource "turingpi_cooling" "fan" {
  device = "system fan"
  mode   = "auto"
}
