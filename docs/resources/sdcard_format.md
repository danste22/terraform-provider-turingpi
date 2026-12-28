---
page_title: "turingpi_sdcard_format Resource - Turing Pi"
subcategory: ""
description: |-
  Formats the BMC SD card.
---

# turingpi_sdcard_format (Resource)

Formats the BMC SD card. Create runs the action. Destroy is a no-op. Change `triggers` to format again.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_sdcard_format" "board" {}
```

## Argument Reference

- `triggers` - (Optional, Map of String) When changed, formats the card again.

## Attribute Reference

- `id` - `sdcard-format`.
- `last_run` - Timestamp of the last successful run.

## Import

This resource is not importable. Create runs the action.

