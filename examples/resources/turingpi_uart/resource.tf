resource "turingpi_uart" "example" {
  node    = 1
  command = "uptime\n"
}
