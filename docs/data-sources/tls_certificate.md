---
page_title: "turingpi_tls_certificate Data Source - Turing Pi"
subcategory: ""
description: |-
  HTTPS certificate metadata from the BMC.
---

# turingpi_tls_certificate (Data Source)

Reads the certificate the board serves from `GET /api/bmc/tls/certificate`. The private key is never returned.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_tls_certificate" "this" {}

output "tls_certificate" {
  value = data.turingpi_tls_certificate.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
