data "turingpi_nodes" "example" {}

output "node_names" {
  description = "The names of the nodes, node 1 first."
  value       = data.turingpi_nodes.example.nodes[*].name
}
