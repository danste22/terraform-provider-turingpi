---
page_title: "turingpi_firmware_sources Resource - Turing Pi"
subcategory: ""
description: |-
  Replaces the firmware sources the board looks at.
---

# turingpi_firmware_sources (Resource)

Replaces the firmware sources the board looks at. Destroy removes the resource from state and leaves the sources on the board.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_firmware_sources" "board" {
  sources = file("${path.module}/firmware-sources.json")
}
```

## Argument Reference

- `sources` - (Required, String) The sources document as JSON.

## Attribute Reference

- `id` - `firmware-sources`.
- `document` - The sources currently on the board, as JSON.

## Import

```shell
terraform import turingpi_firmware_sources.board firmware-sources
```

