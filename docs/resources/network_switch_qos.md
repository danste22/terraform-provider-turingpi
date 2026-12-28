---
page_title: "turingpi_network_switch_qos Resource - Turing Pi"
subcategory: ""
description: |-
  Tests, confirms, or reverts a switch QoS policy.
---

# turingpi_network_switch_qos (Resource)

Tests, confirms, or reverts a switch QoS policy.

Requires bmcd hive 2.59.0 path-form API.

## Example Usage

```hcl
resource "turingpi_network_switch_qos" "this" {
  # action
}
```

## Argument Reference

See the provider schema. Required fields: `action`.

Action resources (`backup`, `storage_repair`, `sdcard_format`) are not importable: create runs the action and destroy is a no-op, except where destroy reverts a pending change.
