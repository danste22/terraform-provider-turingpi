---
page_title: "turingpi_firmware Resource - Turing Pi"
subcategory: ""
description: |-
  Stages a firmware version from a catalogue source.
---

# turingpi_firmware (Resource)

Stages a firmware version from a catalogue source for the next boot. Destroy unstages it. If the version is neither staged nor running any more, for example after a rollback, the plan shows it.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_firmware" "board" {
  source  = "fork"
  version = "2.59.0"
}
```

## Argument Reference

- `source` - (Required, String) A source id from `GET /api/bmc/firmware/sources`.
- `version` - (Required, String) A version that source offers.
- `force` - (Optional, Boolean) Cancel a staged update and then stage this one. Defaults to `false`.
- `allow_downgrade` - (Optional, Boolean) Install a version that is not newer. Defaults to `false`.

## Attribute Reference

- `id` - `firmware`.
- `document` - The firmware slots response as JSON.

## Import

```shell
terraform import turingpi_firmware.board firmware
```

