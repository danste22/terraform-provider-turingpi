resource "turingpi_network_switch" "example" {
  config = jsonencode({
    vlan_filtering = true
    stp            = true
    ports = {
      node1 = { untagged = 10 }
      node2 = { untagged = 10, tagged = [20] }
      node3 = { untagged = 1 }
      node4 = { untagged = 1 }
      ge0   = { untagged = 1, tagged = [10, 20] }
      ge1   = { untagged = 1 }
    }
  })
}
