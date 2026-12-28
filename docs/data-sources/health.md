---
page_title: "turingpi_health Data Source - Turing Pi"
subcategory: ""
description: |-
  Board health from the BMC.
---

# turingpi_health (Data Source)

Reads uptime, load, memory, NAND, and clock from `GET /api/bmc/health`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_health" "this" {}

output "health" {
  value = data.turingpi_health.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
