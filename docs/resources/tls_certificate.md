---
page_title: "turingpi_tls_certificate Resource - Turing Pi"
subcategory: ""
description: |-
  Installs the HTTPS certificate this board serves. The private key is sensitive.
---

# turingpi_tls_certificate (Resource)

Installs the HTTPS certificate this board serves. The private key is sensitive.

Requires bmcd hive 2.59.0 path-form API.

## Example Usage

```hcl
resource "turingpi_tls_certificate" "this" {
  # certificate, private_key
}
```

## Argument Reference

See the provider schema. Required fields: `certificate, private_key`.

Action resources (`backup`, `storage_repair`, `sdcard_format`) are not importable: create runs the action and destroy is a no-op, except where destroy reverts a pending change.
