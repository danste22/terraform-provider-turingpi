---
page_title: "turingpi_access Data Source - Turing Pi"
subcategory: ""
description: |-
  Access state from the BMC.
---

# turingpi_access (Data Source)

Reads who may reach the board, and how this request reached it, from `GET /api/bmc/access`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_access" "this" {}

output "access" {
  value = data.turingpi_access.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
