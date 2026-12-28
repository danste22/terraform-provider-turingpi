---
page_title: "turingpi_cooling Resource - Turing Pi"
subcategory: ""
description: |-
  Sets a cooling device step, or returns the fan to the governor.
---

# turingpi_cooling (Resource)

Sets a cooling device step, or returns the fan to the governor.

Requires bmcd hive 2.59.0 path-form API.

## Example Usage

```hcl
resource "turingpi_cooling" "this" {
  # device, mode, speed
}
```

## Argument Reference

See the provider schema. Required fields: `device, mode, speed`.

Action resources (`backup`, `storage_repair`, `sdcard_format`) are not importable: create runs the action and destroy is a no-op, except where destroy reverts a pending change.
