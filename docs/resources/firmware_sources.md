---
page_title: "turingpi_firmware_sources Resource - Turing Pi"
subcategory: ""
description: |-
  Replaces the firmware sources the board looks at.
---

# turingpi_firmware_sources (Resource)

Replaces the firmware sources the board looks at.

Requires bmcd hive 2.59.0 path-form API.

## Example Usage

```hcl
resource "turingpi_firmware_sources" "this" {
  # sources
}
```

## Argument Reference

See the provider schema. Required fields: `sources`.

Action resources (`backup`, `storage_repair`, `sdcard_format`) are not importable: create runs the action and destroy is a no-op, except where destroy reverts a pending change.
