---
page_title: "turingpi_config Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `config` from the BMC path-form API.
---

# turingpi_config (Data Source)

Reads `config` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_config" "this" {}

output "config" {
  value = data.turingpi_config.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
