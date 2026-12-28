---
page_title: "turingpi_firmware_check Data Source - Turing Pi"
subcategory: ""
description: |-
  Firmware update check from the BMC.
---

# turingpi_firmware_check (Data Source)

Reads whether a newer firmware release exists, per channel, from `GET /api/bmc/firmware/check`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_firmware_check" "this" {}

output "firmware_check" {
  value = data.turingpi_firmware_check.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
