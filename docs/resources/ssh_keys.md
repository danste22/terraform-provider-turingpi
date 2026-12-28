---
page_title: "turingpi_ssh_keys Resource - Turing Pi"
subcategory: ""
description: |-
  Manages the SSH public keys root trusts.
---

# turingpi_ssh_keys (Resource)

Manages the SSH public keys root trusts.

Requires bmcd hive 2.59.0 path-form API.

## Example Usage

```hcl
resource "turingpi_ssh_keys" "this" {
  # keys
}
```

## Argument Reference

See the provider schema. Required fields: `keys`.

Action resources (`backup`, `storage_repair`, `sdcard_format`) are not importable: create runs the action and destroy is a no-op, except where destroy reverts a pending change.
