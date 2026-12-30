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
  description = "The https URL that the board downloads the image from."
  type        = string
}

variable "sha256" {
  description = "The SHA-256 of the image."
  type        = string
  default     = null
}

# Another node, image or checksum writes the node again.
resource "turingpi_flash" "node" {
  for_each = toset(["1", "2"])

  node         = tonumber(each.key)
  firmware_url = var.firmware_url
  sha256       = var.sha256
}
