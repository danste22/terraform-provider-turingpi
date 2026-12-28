---
page_title: "turingpi_network_switch_qos Resource - Turing Pi"
subcategory: ""
description: |-
  Tests, confirms, or reverts a switch QoS policy.
---

# turingpi_network_switch_qos (Resource)

Tests, confirms, or reverts a switch QoS policy. Destroy reverts.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_network_switch_qos" "board" {
  action = "confirm"
  config = file("${path.module}/qos.json")
}
```

## Argument Reference

- `action` - (Required, String) `test`, `confirm`, or `revert`.
- `config` - (Optional, String) QoS request body as JSON. Merged with `action`.

## Attribute Reference

- `id` - `network-switch-qos`.
- `document` - QoS capability, port policy, and pending trial as JSON.

## Import

```shell
terraform import turingpi_network_switch_qos.board network-switch-qos
```

