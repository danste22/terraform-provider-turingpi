---
page_title: "turingpi_firmware_sources Data Source - Turing Pi"
subcategory: ""
description: |-
  Firmware sources from the BMC.
---

# turingpi_firmware_sources (Data Source)

Reads where the board looks for firmware from `GET /api/bmc/firmware/sources`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_firmware_sources" "this" {}

output "firmware_sources" {
  value = data.turingpi_firmware_sources.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
