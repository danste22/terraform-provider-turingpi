---
page_title: "turingpi_network_address Data Source - Turing Pi"
subcategory: ""
description: |-
  Board address from the BMC.
---

# turingpi_network_address (Data Source)

Reads the running, configured, and live board address from `GET /api/bmc/network/address`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_network_address" "this" {}

output "network_address" {
  value = data.turingpi_network_address.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
