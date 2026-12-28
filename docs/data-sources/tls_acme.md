---
page_title: "turingpi_tls_acme Data Source - Turing Pi"
subcategory: ""
description: |-
  ACME state from the BMC.
---

# turingpi_tls_acme (Data Source)

Reads ACME settings without secrets, and ACME state, from `GET /api/bmc/tls/acme`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_tls_acme" "this" {}

output "tls_acme" {
  value = data.turingpi_tls_acme.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
