---
page_title: "turingpi_ntp Resource - Turing Pi"
subcategory: ""
description: |-
  Replaces the BMC time sources.
---

# turingpi_ntp (Resource)

Replaces the BMC time sources and reloads chrony.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_ntp" "board" {
  servers = ["pool.ntp.org"]
}
```

## Argument Reference

- `servers` - (Required, List of String) Time sources in preference order. An empty list restores the image pool.

## Attribute Reference

- `id` - `ntp`.
- `configurable` - `false` when this image cannot apply a saved server list.
- `document` - The full NTP response as JSON.

## Import

```shell
terraform import turingpi_ntp.board ntp
```

