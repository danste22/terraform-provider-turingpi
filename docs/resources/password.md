---
page_title: "turingpi_password Resource - Turing Pi"
subcategory: ""
description: |-
  Changes a local BMC account password. Passwords are sensitive and never read back.
---

# turingpi_password (Resource)

Changes a local BMC account password. Passwords are sensitive and never read back.

Requires bmcd hive 2.59.0 path-form API.

## Example Usage

```hcl
resource "turingpi_password" "this" {
  # username, current_password, new_password
}
```

## Argument Reference

See the provider schema. Required fields: `username, current_password, new_password`.

Action resources (`backup`, `storage_repair`, `sdcard_format`) are not importable: create runs the action and destroy is a no-op, except where destroy reverts a pending change.
