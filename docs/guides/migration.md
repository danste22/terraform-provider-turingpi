---
page_title: "From version 1 to version 2"
subcategory: ""
description: |-
  Move an existing configuration to version 2 of the provider.
---

# From version 1 to version 2

Version 2 needs a board with the firmware of the [excavador-turing fork](https://turingpi.xyz), 2.60.0 or later, and it
does not read the state of version 1. A script moves the state: it takes the resources out and writes `import` blocks that
bring them back. The board is not touched.

You need `jq`, and Terraform 1.5 or OpenTofu 1.6 or later.

## Steps

1. Get the script from the release you move to, and read it:

   ```bash
   curl -fsSLO https://raw.githubusercontent.com/freed-dev-llc/terraform-provider-turingpi/v2.0.0/scripts/migrate-v2.sh
   ```

2. In the directory of your configuration, still with version 1, look at what it would do, and then do it:

   ```bash
   sh migrate-v2.sh           # prints, changes nothing
   sh migrate-v2.sh --apply   # --cli tofu for OpenTofu
   ```

   It copies the state to `turingpi-v1-<time>.tfstate`, writes `turingpi-imports.tf`, and removes the `turingpi_*`
   resources from the state.

3. Set the version of the provider to `~> 2.0` and change the configuration as below.
4. Run `terraform init -upgrade` and `terraform plan`. The plan may only import. If it wants to create, change or replace
   something, compare the configuration with the board first.
5. Run `terraform apply`. It starts nothing: no reboot, no flash. Then delete `turingpi-imports.tf`, and the copy of the
   state when you no longer need it. That copy may hold secrets.

To go back, set the old version again and run `terraform state push -force turingpi-v1-<time>.tfstate`.

## What to change

| Version 1 | Version 2 |
|---|---|
| `turingpi_node` | `turingpi_power`, and `turingpi_flash` if it wrote an image. The script imports `turingpi_power` under the same name. |
| `boot_check` of `turingpi_node` | Gone. The `turingpi_uart` data source shows the console. |
| `turingpi_k3s_cluster`, `turingpi_talos_cluster` | Gone. See [terraform-turingpi-modules](https://github.com/freed-dev-llc/terraform-turingpi-modules). The clusters keep running, but Terraform forgets them. |
| `ready_timeout` of `turingpi_bmc_reboot` and `turingpi_bmc_reload`, `timeout` of `turingpi_bmc_firmware` | A `timeouts` block with `create` and `update`, for example `create = "5m"` |
| `last_reboot`, `last_reload`, `last_reset`, `last_upgrade`, `last_sent`, `last_cleared`, `last_triggered` | `last_run` |
| `current_mode`, `current_node`, `current_route` of `turingpi_usb` | `mode`, `node` and `route` show what the board has |

Also different:

- A change that somebody made on the board shows up in the plan.
- Another `node` replaces the resource, so the old node is switched off, or taken out of USB boot.
- `turingpi_bmc_firmware` only prepares the firmware. It runs after a restart, for example with `turingpi_bmc_reboot`.
