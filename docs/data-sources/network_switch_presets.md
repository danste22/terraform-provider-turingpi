---
page_title: "turingpi_network_switch_presets Data Source - Turing Pi"
subcategory: ""
description: |-
  Switch presets from the BMC.
---

# turingpi_network_switch_presets (Data Source)

Reads the switch presets, expanded by the board, from `GET /api/bmc/network/switch/presets`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_network_switch_presets" "this" {}

output "network_switch_presets" {
  value = data.turingpi_network_switch_presets.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
