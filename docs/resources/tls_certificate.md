---
page_title: "turingpi_tls_certificate Resource - Turing Pi"
subcategory: ""
description: |-
  Installs the HTTPS certificate this board serves.
---

# turingpi_tls_certificate (Resource)

Installs the HTTPS certificate this board serves. The private key is never read back. Destroy removes the certificate.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_tls_certificate" "board" {
  certificate = file("${path.module}/bmc.crt")
  private_key = file("${path.module}/bmc.key")
}
```

## Argument Reference

- `certificate` - (Required, String) PEM. Intermediates may follow the leaf, leaf first.
- `private_key` - (Required, String, Sensitive) PEM. Never logged and never returned.

## Attribute Reference

- `id` - `tls-certificate`.
- `document` - The certificate metadata as JSON.

## Import

```shell
terraform import turingpi_tls_certificate.board tls-certificate
```

