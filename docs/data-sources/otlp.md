---
page_title: "turingpi_otlp Data Source - Turing Pi"
subcategory: ""
description: |-
  OTLP log export settings without header values, and status.
---

# turingpi_otlp (Data Source)

Reads OTLP log export settings without header values, and what happened since the daemon started.

Requires bmcd hive 2.60.0.

## Example Usage

```hcl
data "turingpi_otlp" "board" {}
```

## Attribute Reference

- `id` - `turingpi-otlp`.
- `document` - The BMC response as JSON.
