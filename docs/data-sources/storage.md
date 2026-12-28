---
page_title: "turingpi_storage Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `storage` from the BMC path-form API.
---

# turingpi_storage (Data Source)

Reads `storage` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_storage" "this" {}

output "storage" {
  value = data.turingpi_storage.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
