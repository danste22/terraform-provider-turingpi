---
page_title: "turingpi_config Data Source - Turing Pi"
subcategory: ""
description: |-
  Configuration document from the BMC.
---

# turingpi_config (Data Source)

Reads the full configuration document from `GET /api/bmc/config`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_config" "this" {}

output "config" {
  value = data.turingpi_config.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
