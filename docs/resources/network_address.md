---
page_title: "turingpi_network_address Resource - Turing Pi"
subcategory: ""
description: |-
  Applies the board address, then confirms it.
---

# turingpi_network_address (Resource)

Applies the board address, then confirms it on the same client path. Apply from a host that can still reach the board after the change. If confirm fails, the provider reverts. Destroy reverts a pending change.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_network_address" "board" {
  config = file("${path.module}/address.json")
}
```

## Argument Reference

- `config` - (Required, String) Address document as JSON.
- `window_s` - (Optional, Integer) Seconds to wait for confirmation. The board default is used when unset.
- `replace_hand_written` - (Optional, Boolean) Agree to replace a hand-written `/etc/network/interfaces`. Defaults to `false`.

## Attribute Reference

- `id` - `network-address`.
- `document` - The running configuration as JSON.
- `pending_token` - (Sensitive) Confirm token while a change is waiting. Empty after confirm.

## Import

```shell
terraform import turingpi_network_address.board network-address
```

