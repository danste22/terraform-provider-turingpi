---
page_title: "turingpi_network_switch Data Source - Turing Pi"
subcategory: ""
description: |-
  Switch configuration from the BMC.
---

# turingpi_network_switch (Data Source)

Reads the switch configuration, running and confirmed, from `GET /api/bmc/network/switch`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_network_switch" "this" {}

output "network_switch" {
  value = data.turingpi_network_switch.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
