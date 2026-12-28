---
page_title: "turingpi_firmware_slots Data Source - Turing Pi"
subcategory: ""
description: |-
  Firmware slots from the BMC.
---

# turingpi_firmware_slots (Data Source)

Reads the A/B slots, staged image, and last promotion from `GET /api/bmc/firmware/slots`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_firmware_slots" "this" {}

output "firmware_slots" {
  value = data.turingpi_firmware_slots.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
