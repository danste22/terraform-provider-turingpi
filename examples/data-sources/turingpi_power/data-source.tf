data "turingpi_power" "example" {}

output "nodes_on" {
  description = "How many nodes are on."
  value       = data.turingpi_power.example.powered_on_count
}
