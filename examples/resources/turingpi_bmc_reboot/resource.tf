resource "turingpi_bmc_reboot" "example" {
  triggers = {
    month = "2026-12"
  }

  timeouts {
    create = "5m"
    update = "5m"
  }
}
