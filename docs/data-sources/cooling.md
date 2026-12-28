---
page_title: "turingpi_cooling Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `cooling` from the BMC path-form API.
---

# turingpi_cooling (Data Source)

Reads `cooling` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_cooling" "this" {}

output "cooling" {
  value = data.turingpi_cooling.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
