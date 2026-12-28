---
page_title: "turingpi_ssh_keys Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `ssh_keys` from the BMC path-form API.
---

# turingpi_ssh_keys (Data Source)

Reads `ssh_keys` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_ssh_keys" "this" {}

output "ssh_keys" {
  value = data.turingpi_ssh_keys.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
