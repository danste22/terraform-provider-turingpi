---
page_title: "turingpi_cooling Resource - Turing Pi"
subcategory: ""
description: |-
  Sets a cooling device step.
---

# turingpi_cooling (Resource)

Sets a cooling device step, or returns the fan to the governor. Destroy returns the device to auto.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_cooling" "fan" {
  device = "system fan"
  mode   = "auto"
}
```

## Argument Reference

- `device` - (Required, String, ForceNew) Cooling device name as reported by `GET /api/bmc/cooling`, for example `system fan`.
- `mode` - (Optional, String) `manual` holds a step. `auto` returns the fan to the governor. Defaults to `manual`.
- `speed` - (Optional, Integer) Fan step, 0 to `max_speed`. Required in manual mode. Not compared with the board in `auto` mode, where the governor changes it.

## Attribute Reference

- `id` - `cooling-{device}`.
- `document` - The cooling devices response as JSON.

## Import

```shell
terraform import turingpi_cooling.fan "cooling-system fan"
```

