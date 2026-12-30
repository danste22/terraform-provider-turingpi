---
page_title: "turingpi_password Resource - Turing Pi"
subcategory: ""
description: |-
  Changes a local BMC account password.
---

# turingpi_password (Resource)

Changes a local BMC account password. Passwords are never read back into state. Destroy removes the resource from state and leaves the password on the board. If this is the account the provider logs in with, the rest of the run uses the new password; change the provider `password` before the next plan.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_password" "root" {
  username         = "root"
  current_password = var.current_password
  new_password     = var.new_password
}
```

## Argument Reference

- `username` - (Required, String) Whose password. `root` on a board.
- `current_password` - (Required, String, Sensitive) The current password.
- `new_password` - (Required, String, Sensitive) The new password. Hive requires at least 12 characters.

## Import

This resource is not importable. The BMC does not return passwords.

