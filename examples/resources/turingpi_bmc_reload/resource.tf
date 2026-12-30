resource "turingpi_bmc_reload" "example" {
  triggers = {
    month = "2026-12"
  }
}
