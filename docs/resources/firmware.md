---
page_title: "turingpi_firmware Resource - Turing Pi"
subcategory: ""
description: |-
  Stages a firmware version from a catalogue source for the next boot.
---

# turingpi_firmware (Resource)

Stages a firmware version from a catalogue source for the next boot.

Requires bmcd hive 2.59.0 path-form API.

## Example Usage

```hcl
resource "turingpi_firmware" "this" {
  # source, version
}
```

## Argument Reference

See the provider schema. Required fields: `source, version`.

Action resources (`backup`, `storage_repair`, `sdcard_format`) are not importable: create runs the action and destroy is a no-op, except where destroy reverts a pending change.
