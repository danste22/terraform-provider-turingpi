---
page_title: "turingpi_network_switch_macs Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `network_switch_macs` from the BMC path-form API.
---

# turingpi_network_switch_macs (Data Source)

Reads `network_switch_macs` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_network_switch_macs" "this" {}

output "network_switch_macs" {
  value = data.turingpi_network_switch_macs.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
