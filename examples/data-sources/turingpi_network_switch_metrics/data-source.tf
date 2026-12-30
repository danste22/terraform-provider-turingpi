data "turingpi_network_switch_metrics" "example" {}

output "counters" {
  description = "The counters of the ports."
  value       = jsondecode(data.turingpi_network_switch_metrics.example.document)
}
