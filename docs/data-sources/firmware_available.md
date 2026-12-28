---
page_title: "turingpi_firmware_available Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `firmware_available` from the BMC path-form API.
---

# turingpi_firmware_available (Data Source)

Reads `firmware_available` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_firmware_available" "this" {}

output "firmware_available" {
  value = data.turingpi_firmware_available.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
