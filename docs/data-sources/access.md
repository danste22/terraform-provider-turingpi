---
page_title: "turingpi_access Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `access` from the BMC path-form API.
---

# turingpi_access (Data Source)

Reads `access` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_access" "this" {}

output "access" {
  value = data.turingpi_access.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
