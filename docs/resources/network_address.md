---
page_title: "turingpi_network_address Resource - Turing Pi"
subcategory: ""
description: |-
  Applies the board address, then confirms it. Apply from a host that can still reach the board after the change.
---

# turingpi_network_address (Resource)

Applies the board address, then confirms it. Apply from a host that can still reach the board after the change.

Requires bmcd hive 2.59.0 path-form API.

## Example Usage

```hcl
resource "turingpi_network_address" "this" {
  # config
}
```

## Argument Reference

See the provider schema. Required fields: `config`.

Action resources (`backup`, `storage_repair`, `sdcard_format`) are not importable: create runs the action and destroy is a no-op, except where destroy reverts a pending change.
