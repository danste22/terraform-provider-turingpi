---
page_title: "turingpi_hostname Resource - Turing Pi"
subcategory: ""
description: |-
  Sets the BMC hostname.
---

# turingpi_hostname (Resource)

Sets the BMC hostname. The live name and the name after the next boot can differ until reboot.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_hostname" "board" {
  name = "turingpi"
}
```

## Argument Reference

- `name` - (Required, String) One DNS label: letters, digits, hyphens; no dots.

## Attribute Reference

- `id` - `hostname`.
- `hostname` - The live hostname.
- `on_next_boot` - The hostname stored for the next boot.

## Import

```shell
terraform import turingpi_hostname.board hostname
```

