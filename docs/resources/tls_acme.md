---
page_title: "turingpi_tls_acme Resource - Turing Pi"
subcategory: ""
description: |-
  Turns ACME on against a private CA.
---

# turingpi_tls_acme (Resource)

Turns ACME on against a private CA.

Requires bmcd hive 2.59.0 path-form API.

## Example Usage

```hcl
resource "turingpi_tls_acme" "this" {
  # directory_url, ca_bundle
}
```

## Argument Reference

See the provider schema. Required fields: `directory_url, ca_bundle`.

Action resources (`backup`, `storage_repair`, `sdcard_format`) are not importable: create runs the action and destroy is a no-op, except where destroy reverts a pending change.
