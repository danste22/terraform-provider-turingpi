---
page_title: "turingpi_storage_repair Resource - Turing Pi"
subcategory: ""
description: |-
  Repairs the settings volume and reboots.
---

# turingpi_storage_repair (Resource)

Removes the settings volume that will not mount, and reboots. The apply waits until the board is back. `confirm` must be true. Create runs the action. Destroy is a no-op.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_storage_repair" "board" {
  confirm = true
}
```

## Argument Reference

- `confirm` - (Required, Boolean) Must be true. The board refuses any other value.
- `triggers` - (Optional, Map of String) When changed, runs the repair again.

## Attribute Reference

- `id` - `storage-repair`.
- `last_run` - Timestamp of the last successful run.

## Import

This resource is not importable. Create runs the action.

