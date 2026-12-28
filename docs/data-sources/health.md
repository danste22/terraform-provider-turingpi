---
page_title: "turingpi_health Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `health` from the BMC path-form API.
---

# turingpi_health (Data Source)

Reads `health` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_health" "this" {}

output "health" {
  value = data.turingpi_health.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
