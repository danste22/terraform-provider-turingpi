---
page_title: "turingpi_firmware_check Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `firmware_check` from the BMC path-form API.
---

# turingpi_firmware_check (Data Source)

Reads `firmware_check` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_firmware_check" "this" {}

output "firmware_check" {
  value = data.turingpi_firmware_check.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
