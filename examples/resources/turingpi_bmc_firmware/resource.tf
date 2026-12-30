resource "turingpi_bmc_firmware" "example" {
  firmware_file = "${path.module}/tp2-bmc.tpu"
}
