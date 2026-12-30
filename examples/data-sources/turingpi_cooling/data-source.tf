data "turingpi_cooling" "example" {}

output "fans" {
  description = "The names of the fans."
  value       = data.turingpi_cooling.example.devices[*].device
}
