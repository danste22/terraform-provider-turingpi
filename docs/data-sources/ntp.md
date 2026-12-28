---
page_title: "turingpi_ntp Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `ntp` from the BMC path-form API.
---

# turingpi_ntp (Data Source)

Reads `ntp` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_ntp" "this" {}

output "ntp" {
  value = data.turingpi_ntp.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
