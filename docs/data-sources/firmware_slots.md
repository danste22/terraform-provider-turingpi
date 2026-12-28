---
page_title: "turingpi_firmware_slots Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `firmware_slots` from the BMC path-form API.
---

# turingpi_firmware_slots (Data Source)

Reads `firmware_slots` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_firmware_slots" "this" {}

output "firmware_slots" {
  value = data.turingpi_firmware_slots.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
