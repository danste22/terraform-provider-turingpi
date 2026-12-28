---
page_title: "turingpi_usb_node1 Resource - Turing Pi"
subcategory: ""
description: |-
  Routes node 1 USB to the alternative port on board revision v2.4.
---

# turingpi_usb_node1 (Resource)

Routes node 1 USB to the alternative port on board revision v2.4.

Requires bmcd hive 2.59.0 path-form API.

## Example Usage

```hcl
resource "turingpi_usb_node1" "this" {
  # alternative_port
}
```

## Argument Reference

See the provider schema. Required fields: `alternative_port`.

Action resources (`backup`, `storage_repair`, `sdcard_format`) are not importable: create runs the action and destroy is a no-op, except where destroy reverts a pending change.
