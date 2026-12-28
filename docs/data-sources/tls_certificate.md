---
page_title: "turingpi_tls_certificate Data Source - Turing Pi"
subcategory: ""
description: |-
  Reads `tls_certificate` from the BMC path-form API.
---

# turingpi_tls_certificate (Data Source)

Reads `tls_certificate` from bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_tls_certificate" "this" {}

output "tls_certificate" {
  value = data.turingpi_tls_certificate.this.document
}
```

Most of these data sources expose the BMC JSON as `document`. Typed data sources that already existed (`about`, `info`, `power`, `usb`, `uart`, `sdcard`) keep their fields.
