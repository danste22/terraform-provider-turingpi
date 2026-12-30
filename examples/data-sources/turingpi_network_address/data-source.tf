data "turingpi_network_address" "example" {}

output "address" {
  description = "The address of the board, with its prefix."
  value       = data.turingpi_network_address.example.live.address
}
