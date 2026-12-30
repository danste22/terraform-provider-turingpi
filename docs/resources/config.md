---
page_title: "turingpi_config Resource - Turing Pi"
subcategory: ""
description: |-
  Applies an exported BMC configuration document.
---

# turingpi_config (Resource)

Applies an exported BMC configuration document. Only the fields you give are written and compared with the board. The apply fails if the board reports a field it could not apply.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_config" "board" {
  config = file("${path.module}/bmc-config.json")
}
```

## Argument Reference

- `config` - (Required, String) The exported configuration document as JSON.

## Attribute Reference

- `id` - `config`.
- `document` - The configuration currently on the board, as JSON.

## Import

```shell
terraform import turingpi_config.board config
```

