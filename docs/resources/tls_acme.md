---
page_title: "turingpi_tls_acme Resource - Turing Pi"
subcategory: ""
description: |-
  Turns ACME on against a private CA.
---

# turingpi_tls_acme (Resource)

Turns ACME on against a private CA, or changes its settings. Change `renew` to ask the CA for a certificate now. Destroy disables ACME.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_tls_acme" "board" {
  directory_url = "https://ca.example.local/acme/directory"
  ca_bundle     = file("${path.module}/ca.pem")
  names         = ["turingpi.example.local"]
}
```

## Argument Reference

- `directory_url` - (Required, String) The https URL of the CA ACME directory.
- `ca_bundle` - (Required, String) PEM. The only roots the CA HTTPS certificate is checked against.
- `names` - (Optional, List of String) DNS names or IP addresses. Empty uses the board host name.
- `replace_installed` - (Optional, Boolean) Let ACME replace a certificate that you installed. Defaults to `false`.
- `eab_key_id` - (Optional, String) External Account Binding key id.
- `eab_hmac_key` - (Optional, String, Sensitive) External Account Binding HMAC key. Never returned.
- `renew` - (Optional, String) Change this nonce to ask the CA for a certificate now.

## Attribute Reference

- `id` - `tls-acme`.
- `document` - ACME settings without secrets, and state.

## Import

```shell
terraform import turingpi_tls_acme.board tls-acme
```

