---
page_title: "turingpi_sdcard_format Resource - Turing Pi"
subcategory: ""
description: |-
  Formats the BMC SD card.
---

# turingpi_sdcard_format (Resource)

Formats the BMC SD card.

Requires bmcd hive 2.59.0 path-form API.

## Example Usage

```hcl
resource "turingpi_sdcard_format" "this" {
  # triggers
}
```

## Argument Reference

See the provider schema. Required fields: `triggers`.

Action resources (`backup`, `storage_repair`, `sdcard_format`) are not importable: create runs the action and destroy is a no-op, except where destroy reverts a pending change.
