---
page_title: "turingpi_tls_acme Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `tls_acme` from the BMC path-form API.
---

# turingpi_tls_acme (Data Source)

Reads `tls_acme` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_tls_acme" "this" {}

output "tls_acme" {
  value = data.turingpi_tls_acme.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
