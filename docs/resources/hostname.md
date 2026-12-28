---
page_title: "turingpi_hostname Resource - Turing Pi"
subcategory: ""
description: |-
  Sets the BMC hostname.
---

# turingpi_hostname (Resource)

Sets the BMC hostname.

Requires bmcd hive 2.59.0 path-form API.

## Example Usage

```hcl
resource "turingpi_hostname" "this" {
  # name
}
```

## Argument Reference

See the provider schema. Required fields: `name`.

Action resources (`backup`, `storage_repair`, `sdcard_format`) are not importable: create runs the action and destroy is a no-op, except where destroy reverts a pending change.
