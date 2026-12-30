data "turingpi_about" "example" {}

output "firmware" {
  description = "The version of the firmware."
  value       = data.turingpi_about.example.firmware_version
}
