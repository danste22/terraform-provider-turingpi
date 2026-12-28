---
page_title: "turingpi_nodes Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `nodes` from the BMC path-form API.
---

# turingpi_nodes (Data Source)

Reads `nodes` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_nodes" "this" {}

output "nodes" {
  value = data.turingpi_nodes.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
