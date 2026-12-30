resource "turingpi_firmware" "example" {
  source  = "official"
  version = "v2.61.0"
}

# The new version runs after a restart.
resource "turingpi_bmc_reboot" "firmware" {
  triggers = {
    version = turingpi_firmware.example.version
  }
}
