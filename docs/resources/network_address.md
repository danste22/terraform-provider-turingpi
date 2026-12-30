---
page_title: "turingpi_network_address Resource - Turing Pi"
subcategory: ""
description: |-
  Sets the board address and confirms it at the new address.
---

# turingpi_network_address (Resource)

Sets the board address and confirms it at the new address, in the same apply. Destroy removes the resource from state and leaves the address on the board.

The board gives up its old address as soon as it receives the change. It then waits for a confirmation at the new address, 30 seconds unless `window_s` says otherwise, and goes back to the old address if none arrives. The provider does this for you:

- **static**: it confirms at the `address` in `config`.
- **dhcp**: the new address is not known in advance. The provider uses `confirm_address` if you set it, for example to the address your DHCP server reserves for the board. Otherwise it uses the provider `endpoint` again, which works when that is a name that follows the board.

The host that runs the apply must be able to reach the new address. If it cannot, the apply fails and the board goes back by itself.

The other resources in the same run use the new address. **If the provider `endpoint` is an IP address, change it to the new address before the next plan.** The apply ends with a warning that says so. The TLS certificate is still checked against the host in `endpoint`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_network_address" "board" {
  config = jsonencode({
    mode    = "static"
    address = "192.168.1.20"
    prefix  = 24
    gateway = "192.168.1.1"
    dns     = ["192.168.1.1"]
  })
}
```

## Argument Reference

- `config` - (Required, String) Address document as JSON.
- `confirm_address` - (Optional, String) IP address to confirm the change at. See above.
- `window_s` - (Optional, Integer) Seconds the board waits for the confirmation, 10 to 300. Defaults to 30.
- `replace_hand_written` - (Optional, Boolean) Agree to replace a hand-written `/etc/network/interfaces`. Defaults to `false`.

## Attribute Reference

- `id` - `network-address`.
- `document` - The running configuration as JSON.
- `pending_token` - (Sensitive) Not used. Always empty.

## Import

```shell
terraform import turingpi_network_address.board network-address
```

