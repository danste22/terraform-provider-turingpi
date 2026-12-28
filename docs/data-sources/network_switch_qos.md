---
page_title: "turingpi_network_switch_qos Data Source - Turing Pi"
subcategory: ""
description: |-
  Switch QoS state from the BMC.
---

# turingpi_network_switch_qos (Data Source)

Reads QoS capability, port policy, and pending trial from `GET /api/bmc/network/switch/qos`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_network_switch_qos" "this" {}

output "network_switch_qos" {
  value = data.turingpi_network_switch_qos.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
