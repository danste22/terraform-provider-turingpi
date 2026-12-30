resource "turingpi_clear_usb_boot" "example" {
  node = 1

  triggers = {
    image = "2026-12"
  }
}
