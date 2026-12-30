data "turingpi_firmware_check" "example" {}

output "update_available" {
  description = "Whether there is a newer release."
  value       = data.turingpi_firmware_check.example.stable.update_available
}
