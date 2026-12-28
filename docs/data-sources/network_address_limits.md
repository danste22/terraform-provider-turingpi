---
page_title: "turingpi_network_address_limits Data Source - Turing Pi"
subcategory: ""
description: |-
  Board address bounds from the BMC.
---

# turingpi_network_address_limits (Data Source)

Reads the bounds a client may ask within for the board address from `GET /api/bmc/network/address/limits`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_network_address_limits" "this" {}

output "network_address_limits" {
  value = data.turingpi_network_address_limits.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
