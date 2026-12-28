---
page_title: "turingpi_firmware_available Data Source - Turing Pi"
subcategory: ""
description: |-
  Firmware catalogue candidates from the BMC.
---

# turingpi_firmware_available (Data Source)

Reads every enabled firmware source's candidates from `GET /api/bmc/firmware/available`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_firmware_available" "this" {
  refresh = true
}

output "available" {
  value = data.turingpi_firmware_available.this.document
}
```

## Argument Reference

- `refresh` - (Optional, Boolean) Ask the board to re-poll sources behind the answer. Defaults to `false`.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
