---
page_title: "turingpi_storage Data Source - Turing Pi"
subcategory: ""
description: |-
  Settings storage state from the BMC.
---

# turingpi_storage (Data Source)

Reads whether the board is keeping its settings from `GET /api/bmc/storage`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_storage" "this" {}

output "storage" {
  value = data.turingpi_storage.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
