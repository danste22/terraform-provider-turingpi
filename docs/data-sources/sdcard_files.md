---
page_title: "turingpi_sdcard_files Data Source - Turing Pi"
subcategory: ""
description: |-
  SD card files from the BMC.
---

# turingpi_sdcard_files (Data Source)

Reads what is on the SD card, and which files can be flashed to a node, from `GET /api/bmc/sdcard/files`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_sdcard_files" "this" {}

output "sdcard_files" {
  value = data.turingpi_sdcard_files.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
