---
page_title: "Secrets and the state"
subcategory: ""
description: |-
  Which secrets end up in the Terraform state, and how to protect it.
---

# Secrets and the state

Terraform writes every argument of a resource to its state in plain text, also those that it hides in its output. Whoever
can read the state can read them. **Protecting the state is up to you.**

These arguments are secrets:

| Resource | Arguments |
|---|---|
| `turingpi_password` | `current_password`, `new_password` |
| `turingpi_tls_certificate` | `private_key` |
| `turingpi_tls_acme` | `eab_hmac_key` |
| `turingpi_otlp` | `headers` |
| `turingpi_flash` | `firmware_url`, if it holds a password or a signature. Terraform shows this one in its output. |

They are ordinary arguments because Terraform has to compare a new value with the old one. The board never shows any of
them, so a change that somebody makes on the board does not show up in the plan. The backup that `turingpi_backup`
writes holds secrets too. The provider makes a new file so that only you can read it.

The account in the `provider` block is not in the state, but it is in saved plan files. Set it with `TURINGPI_USERNAME`
and `TURINGPI_PASSWORD`.

**A generated password is in the state too.** `random_password` keeps its `result` there, so using it does not keep the
password out.

## Protect the state

- **OpenTofu can encrypt the state and plan files** itself, wherever they are. See
  [State and Plan Encryption](https://opentofu.org/docs/language/state/encryption/).
- **S3:** use a bucket with encryption at rest, `encrypt = true` in the backend, and a policy that lets only those in who
  need it. See the [S3 backend](https://developer.hashicorp.com/terraform/language/backend/s3).
- **Local files:** keep `*.tfstate*` and plan files out of Git, and on an encrypted disk.

## Import

An import cannot read secrets from the board. The first apply after it writes the secret once more. `turingpi_password`
is nothing but a secret and cannot be imported.
