---
page_title: "turingpi_ssh_keys Resource - Turing Pi"
subcategory: ""
description: |-
  Manages the SSH public keys root trusts.
---

# turingpi_ssh_keys (Resource)

Manages the SSH public keys root trusts.

~> **The list is complete.** An apply removes every key on the board that is not listed here, also keys that somebody added by hand. The plan shows such a key as its fingerprint (`SHA256:...`). New keys are added before old ones are removed.

Destroy removes the listed keys and leaves all others.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_ssh_keys" "root" {
  keys = [file("~/.ssh/id_ed25519.pub")]
}
```

## Argument Reference

- `keys` - (Required, Set of String) Public keys as they appear in a `.pub` file: type, key, comment. Options in front of a key are refused by the board.

## Attribute Reference

- `id` - Resource identifier.
- `document` - The SSH keys response as JSON.

## Import

```shell
terraform import turingpi_ssh_keys.root ssh-keys
```

The board reports fingerprints, not keys. After an import the state holds fingerprints, and the first apply replaces them with your keys without changing the board where they match.

