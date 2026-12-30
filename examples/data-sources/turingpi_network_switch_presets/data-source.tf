data "turingpi_network_switch_presets" "example" {}

output "presets" {
  description = "The presets and what they mean."
  value       = jsondecode(data.turingpi_network_switch_presets.example.document)
}
