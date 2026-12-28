---
page_title: "turingpi_network_switch_metrics Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `network_switch_metrics` from the BMC path-form API.
---

# turingpi_network_switch_metrics (Data Source)

Reads `network_switch_metrics` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_network_switch_metrics" "this" {}

output "network_switch_metrics" {
  value = data.turingpi_network_switch_metrics.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
