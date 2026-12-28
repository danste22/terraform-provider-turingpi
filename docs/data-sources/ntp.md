---
page_title: "turingpi_ntp Data Source - Turing Pi"
subcategory: ""
description: |-
  NTP state from the BMC.
---

# turingpi_ntp (Data Source)

Reads time sources and clock state from `GET /api/bmc/ntp`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_ntp" "this" {}

output "ntp" {
  value = data.turingpi_ntp.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
