---
page_title: "turingpi_hostname Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `hostname` from the BMC path-form API.
---

# turingpi_hostname (Data Source)

Reads `hostname` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_hostname" "this" {}

output "hostname" {
  value = data.turingpi_hostname.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
