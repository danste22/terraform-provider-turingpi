---
page_title: "turingpi_hostname Data Source - Turing Pi"
subcategory: ""
description: |-
  Board hostname from the BMC.
---

# turingpi_hostname (Data Source)

Reads the live hostname and the name after the next boot from `GET /api/bmc/hostname`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_hostname" "this" {}

output "hostname" {
  value = data.turingpi_hostname.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
