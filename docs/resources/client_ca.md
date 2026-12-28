---
page_title: "turingpi_client_ca Resource - Turing Pi"
subcategory: ""
description: |-
  Sets the CA whose client certificates name an operator.
---

# turingpi_client_ca (Resource)

Sets the CA whose client certificates name an operator. Destroy removes the client CA.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_client_ca" "board" {
  pem = file("${path.module}/client-ca.pem")
}
```

## Argument Reference

- `pem` - (Required, String, Sensitive) One or more certificates, PEM.
- `identity_header` - (Optional, String) Header an identity is read from.

## Attribute Reference

- `id` - `client-ca`.
- `document` - The access state as JSON. CA private material is not returned.

## Import

```shell
terraform import turingpi_client_ca.board client-ca
```

