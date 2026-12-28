---
page_title: "turingpi_firmware_sources Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `firmware_sources` from the BMC path-form API.
---

# turingpi_firmware_sources (Data Source)

Reads `firmware_sources` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_firmware_sources" "this" {}

output "firmware_sources" {
  value = data.turingpi_firmware_sources.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
