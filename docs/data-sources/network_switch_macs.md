---
page_title: "turingpi_network_switch_macs Data Source - Turing Pi"
subcategory: ""
description: |-
  Switch MAC table from the BMC.
---

# turingpi_network_switch_macs (Data Source)

Reads learned unicast MAC addresses from `GET /api/bmc/network/switch/macs`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_network_switch_macs" "this" {}

output "network_switch_macs" {
  value = data.turingpi_network_switch_macs.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
