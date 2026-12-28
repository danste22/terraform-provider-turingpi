---
page_title: "turingpi_thermal Data Source - Turing Pi"
subcategory: ""
description: |-
  Thermal state from the BMC.
---

# turingpi_thermal (Data Source)

Reads temperature sensors, trip points, and the fan step from `GET /api/bmc/thermal`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_thermal" "this" {}

output "thermal" {
  value = data.turingpi_thermal.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
