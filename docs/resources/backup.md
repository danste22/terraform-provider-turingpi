---
page_title: "turingpi_backup Resource - Turing Pi"
subcategory: ""
description: |-
  Downloads a backup of the board configuration to a local file.
---

# turingpi_backup (Resource)

Downloads a backup of the board configuration to a local file.

Requires bmcd hive 2.59.0 path-form API.

## Example Usage

```hcl
resource "turingpi_backup" "this" {
  # path
}
```

## Argument Reference

See the provider schema. Required fields: `path`.

Action resources (`backup`, `storage_repair`, `sdcard_format`) are not importable: create runs the action and destroy is a no-op, except where destroy reverts a pending change.
