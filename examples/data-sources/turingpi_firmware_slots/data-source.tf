data "turingpi_firmware_slots" "example" {}

output "staged" {
  description = "The firmware that the next restart starts, if there is a new one."
  value       = data.turingpi_firmware_slots.example.staged
}
