---
page_title: "turingpi_sdcard_files Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `sdcard_files` from the BMC path-form API.
---

# turingpi_sdcard_files (Data Source)

Reads `sdcard_files` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_sdcard_files" "this" {}

output "sdcard_files" {
  value = data.turingpi_sdcard_files.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
