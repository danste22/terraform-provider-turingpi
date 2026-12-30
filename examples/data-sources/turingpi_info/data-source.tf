data "turingpi_info" "example" {}

output "storage" {
  description = "The storage of the BMC."
  value       = data.turingpi_info.example.storage_devices
}
