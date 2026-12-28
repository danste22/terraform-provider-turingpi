---
page_title: "turingpi_storage_repair Resource - Turing Pi"
subcategory: ""
description: |-
  Removes the settings volume that will not mount, and reboots.
---

# turingpi_storage_repair (Resource)

Removes the settings volume that will not mount, and reboots.

Requires bmcd hive 2.59.0 path-form API.

## Example Usage

```hcl
resource "turingpi_storage_repair" "this" {
  # confirm
}
```

## Argument Reference

See the provider schema. Required fields: `confirm`.

Action resources (`backup`, `storage_repair`, `sdcard_format`) are not importable: create runs the action and destroy is a no-op, except where destroy reverts a pending change.
