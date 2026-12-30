resource "turingpi_usb" "example" {
  node  = 1
  mode  = "host"
  route = "usb-a"
}
