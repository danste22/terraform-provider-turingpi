---
page_title: "turingpi_ntp Resource - Turing Pi"
subcategory: ""
description: |-
  Replaces the BMC time sources.
---

# turingpi_ntp (Resource)

Replaces the BMC time sources.

Requires bmcd hive 2.59.0 path-form API.

## Example Usage

```hcl
resource "turingpi_ntp" "this" {
  # servers
}
```

## Argument Reference

See the provider schema. Required fields: `servers`.

Action resources (`backup`, `storage_repair`, `sdcard_format`) are not importable: create runs the action and destroy is a no-op, except where destroy reverts a pending change.
