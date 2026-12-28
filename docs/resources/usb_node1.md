---
page_title: "turingpi_usb_node1 Resource - Turing Pi"
subcategory: ""
description: |-
  Routes node 1 USB to the alternative port.
---

# turingpi_usb_node1 (Resource)

Routes node 1 USB to the alternative port. This exists on board revision v2.4. Destroy routes node 1 USB back to the default port.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_usb_node1" "node1" {
  alternative_port = true
}
```

## Argument Reference

- `alternative_port` - (Required, Boolean) True routes node 1 USB to the alternative port.

## Import

```shell
terraform import turingpi_usb_node1.node1 usb-node1
```

