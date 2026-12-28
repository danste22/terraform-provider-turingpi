---
page_title: "turingpi_ssh_keys Resource - Turing Pi"
subcategory: ""
description: |-
  Manages the SSH public keys root trusts.
---

# turingpi_ssh_keys (Resource)

Manages the SSH public keys root trusts.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_ssh_keys" "root" {
  keys = [file("~/.ssh/id_ed25519.pub")]
}
```

## Argument Reference

- `keys` - (Required, Set of String) Public keys as they appear in a `.pub` file.

## Attribute Reference

- `id` - Resource identifier.
- `document` - The SSH keys response as JSON.

## Import

```shell
terraform import turingpi_ssh_keys.root ssh-keys
```

