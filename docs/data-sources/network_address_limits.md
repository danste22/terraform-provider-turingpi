---
page_title: "turingpi_network_address_limits Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `network_address_limits` from the BMC path-form API.
---

# turingpi_network_address_limits (Data Source)

Reads `network_address_limits` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_network_address_limits" "this" {}

output "network_address_limits" {
  value = data.turingpi_network_address_limits.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
