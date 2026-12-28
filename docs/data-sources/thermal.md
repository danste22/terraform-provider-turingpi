---
page_title: "turingpi_thermal Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `thermal` from the BMC path-form API.
---

# turingpi_thermal (Data Source)

Reads `thermal` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_thermal" "this" {}

output "thermal" {
  value = data.turingpi_thermal.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
