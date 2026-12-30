terraform {
  required_providers {
    turingpi = {
      source  = "freed-dev-llc/turingpi"
      version = "~> 2.0"
    }
  }
}

provider "turingpi" {}

variable "firmware_url" {
  description = "The https URL of the image for node 1. Without it, nothing is written."
  type        = string
  default     = null
}

resource "turingpi_flash" "node1" {
  count = var.firmware_url == null ? 0 : 1

  node         = 1
  firmware_url = var.firmware_url
}

# Writing an image leaves the node off, so the power comes after it.
resource "turingpi_power" "node" {
  for_each = { 1 = "on", 2 = "on", 3 = "off", 4 = "on" }

  node       = tonumber(each.key)
  state      = each.value
  depends_on = [turingpi_flash.node1]
}

# What node 1 wrote to its console, for example its login prompt.
data "turingpi_uart" "node1" {
  node       = 1
  depends_on = [turingpi_power.node]
}

output "node_status" {
  description = "Whether each node is on."
  value       = { for node, power in turingpi_power.node : node => power.current_state }
}

output "console" {
  description = "The console of node 1 since the last read."
  value       = data.turingpi_uart.node1.output
}
