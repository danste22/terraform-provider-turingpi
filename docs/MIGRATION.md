# Migration Guide: v1.x to v2.0.0

v2.0.0 talks only to the path-form BMC API of bmcd hive 2.59.0. It also removes the cluster resources.

## Provider pin

```hcl
terraform {
  required_providers {
    turingpi = {
      source  = "freed-dev-llc/turingpi"
      version = "~> 2.0.0"
    }
  }
}
```

## BMC firmware

The provider requires a board running this fork's firmware with bmcd 2.59.0. Stock and upstream firmware are not supported.

Legacy `GET /api/bmc?opt=&type=` calls remain only where hive has no path-form successor:

- Node flash and local BMC firmware upload: `POST /api/bmc` with `opt=set&type=flash|firmware`, then `POST /api/bmc/upload/{handle}`
- Flash progress: `GET /api/bmc?opt=get&type=flash`
- UART buffer read and write: `type=uart`

Every other BMC call uses a path such as `GET /api/bmc/about` or `POST /api/bmc/power`. Success is bare JSON or `204`. A refusal is `application/problem+json`. Login failure is HTTP 401.

## Cluster resources

`turingpi_k3s_cluster` and `turingpi_talos_cluster` are gone, together with the Helm, SSH, and Kubernetes helpers they used.

Remove those resources from configuration and state. Cluster bring-up belongs in a separate module that talks to the nodes after this provider has powered and flashed them.

```bash
terraform state rm turingpi_talos_cluster.cluster
terraform state rm turingpi_k3s_cluster.cluster
```

## Firmware upgrade

`turingpi_bmc_firmware` still uploads a local `.tpu` (or a file already on the BMC). Catalogue installs use the new resources:

- `turingpi_firmware_sources` writes the source list
- `turingpi_firmware` stages a version from a source (`POST /api/bmc/firmware/install`)
- data sources `turingpi_firmware_available`, `turingpi_firmware_check`, and `turingpi_firmware_slots` read the catalogue

## Network address and switch

`turingpi_network_address` and `turingpi_network_switch` PUT a change, then confirm it on the same client path. If confirm fails, the provider reverts. Apply from a host that can still reach the board after the change. If the confirm window expires, the board puts the old configuration back.

## Secrets

Passwords, private keys, ACME HMAC keys, client CA PEMs, backup archives, and pending network confirm tokens are sensitive. The BMC never returns passwords or private keys, so Read does not put them back into state.

## Site notes

The public API pages and hive 2.59.0 disagree in these places. Hive wins.

- [API overview](https://turingpi.xyz/reference/api/) still says it was rendered from bmcd 2.34.0. [Every operation](https://turingpi.xyz/reference/api/operations/) says 2.58.0. Hive is 2.59.0.
- The overview still says requests from the board skip authentication. Hive requires a token; on-board `tpi` uses the local token.
- OpenAPI text for some node parameters says 1-4. Hive `get_node_param` is 0-indexed (`0..3`). The provider continues to accept Terraform node IDs 1-4 and sends 0-3.

Syslog (`GET`/`PUT /api/bmc/syslog`) is not on hive 2.60.0, so this provider does not implement it.

Hive 2.60.0 adds OTLP log export. Use `turingpi_otlp` and `turingpi_otlp_test` on that firmware. Header values are sensitive and are never read back.

## Out of Terraform

These hive operations are not Terraform objects:

- `GET /api/bmc/openapi.json`
- the serial websocket (`/api/bmc/serial/ws`)
- `/metrics` on its own listener
