---
page_title: "turingpi_nodes Data Source - Turing Pi"
subcategory: ""
description: |-
  Node inventory from the BMC.
---

# turingpi_nodes (Data Source)

Reads node names, module names, power-on times, and serial console speeds from `GET /api/bmc/nodes`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_nodes" "this" {}

output "nodes" {
  value = data.turingpi_nodes.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
