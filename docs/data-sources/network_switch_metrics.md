---
page_title: "turingpi_network_switch_metrics Data Source - Turing Pi"
subcategory: ""
description: |-
  Switch metrics from the BMC.
---

# turingpi_network_switch_metrics (Data Source)

Reads switch port counters, rate history, and bond state from `GET /api/bmc/network/switch/metrics`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_network_switch_metrics" "this" {}

output "network_switch_metrics" {
  value = data.turingpi_network_switch_metrics.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
