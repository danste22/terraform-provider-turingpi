data "turingpi_network_switch" "example" {}

output "node1_vlan" {
  description = "The untagged VLAN of node 1."
  value       = data.turingpi_network_switch.example.running.ports["node1"].untagged
}
