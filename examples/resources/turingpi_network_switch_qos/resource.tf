resource "turingpi_network_switch_qos" "example" {
  ports = {
    node1 = { priority = 5 }
    node4 = { ingress = 100000, egress = 100000 }
  }
}
