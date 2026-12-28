---
page_title: "turingpi_cooling Data Source - Turing Pi"
subcategory: ""
description: |-
  Cooling state from the BMC.
---

# turingpi_cooling (Data Source)

Reads cooling devices and setpoints from `GET /api/bmc/cooling`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_cooling" "this" {}

output "cooling" {
  value = data.turingpi_cooling.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
