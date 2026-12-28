---
page_title: "turingpi_config Resource - Turing Pi"
subcategory: ""
description: |-
  Applies an exported BMC configuration document.
---

# turingpi_config (Resource)

Applies an exported BMC configuration document.

Requires bmcd hive 2.59.0 path-form API.

## Example Usage

```hcl
resource "turingpi_config" "this" {
  # config
}
```

## Argument Reference

See the provider schema. Required fields: `config`.

Action resources (`backup`, `storage_repair`, `sdcard_format`) are not importable: create runs the action and destroy is a no-op, except where destroy reverts a pending change.
