---
page_title: "turingpi_network Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `network` from the BMC path-form API.
---

# turingpi_network (Data Source)

Reads `network` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_network" "this" {}

output "network" {
  value = data.turingpi_network.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
