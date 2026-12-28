---
page_title: "turingpi_ssh_keys Data Source - Turing Pi"
subcategory: ""
description: |-
  SSH keys from the BMC.
---

# turingpi_ssh_keys (Data Source)

Reads the SSH keys root trusts from `GET /api/bmc/access/ssh-keys`.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
data "turingpi_ssh_keys" "this" {}

output "ssh_keys" {
  value = data.turingpi_ssh_keys.this.document
}
```

## Argument Reference

This data source takes no arguments.

## Attribute Reference

- `id` - Data source identifier.
- `document` - The BMC response as JSON.
