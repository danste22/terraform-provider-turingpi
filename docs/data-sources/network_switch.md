---
page_title: "turingpi_network_switch Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `network_switch` from the BMC path-form API.
---

# turingpi_network_switch (Data Source)

Reads `network_switch` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_network_switch" "this" {}

output "network_switch" {
  value = data.turingpi_network_switch.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
