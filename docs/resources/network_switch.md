---
page_title: "turingpi_network_switch Resource - Turing Pi"
subcategory: ""
description: |-
  Applies a switch preset or document, then confirms it.
---

# turingpi_network_switch (Resource)

Applies a switch preset or document, then confirms it on the same client path. Apply from a host that can still reach the board after the change. If confirm fails, the provider reverts. Destroy reverts a pending change.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_network_switch" "board" {
  config = file("${path.module}/switch.json")
}
```

## Argument Reference

- `config` - (Required, String) Switch preset or document as JSON.
- `window_s` - (Optional, Integer) Seconds to wait for confirmation. The board default is used when unset.
- `replace_hand_written` - (Optional, Boolean) Agree to replace a hand-written configuration. Defaults to `false`.

## Attribute Reference

- `id` - `network-switch`.
- `document` - The running configuration as JSON. With a preset, a later difference from the reading taken after the apply is planned as a change of `config`.
- `pending_token` - (Sensitive) Confirm token while a change is waiting. Empty after confirm.

## Import

```shell
terraform import turingpi_network_switch.board network-switch
```

