---
page_title: "turingpi_network Data Source - Turing Pi"
subcategory: ""
description: |-
  Network state from the BMC.
---

# turingpi_network (Data Source)

Reads interfaces and switch ports from `GET /api/bmc/network`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_network" "this" {}

output "network" {
  value = data.turingpi_network.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
