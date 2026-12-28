---
page_title: "turingpi_client_ca Resource - Turing Pi"
subcategory: ""
description: |-
  Sets the CA whose client certificates name an operator.
---

# turingpi_client_ca (Resource)

Sets the CA whose client certificates name an operator.

Requires bmcd hive 2.59.0 path-form API.

## Example Usage

```hcl
resource "turingpi_client_ca" "this" {
  # pem
}
```

## Argument Reference

See the provider schema. Required fields: `pem`.

Action resources (`backup`, `storage_repair`, `sdcard_format`) are not importable: create runs the action and destroy is a no-op, except where destroy reverts a pending change.
