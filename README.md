# Terraform Provider for Turing Pi 2.5

![Terraform Provider for Turing Pi 2.5](docs/assets/turingpi/logos/turingpi_logo_horizontal.svg)

[![Terraform Registry](https://img.shields.io/badge/terraform-registry-blue)](https://registry.terraform.io/providers/freed-dev-llc/turingpi)
[![OpenTofu Registry](https://img.shields.io/badge/opentofu-registry-blue)](https://search.opentofu.org/provider/freed-dev-llc/turingpi/latest)
[![Go Version](https://img.shields.io/github/go-mod/go-version/freed-dev-llc/terraform-provider-turingpi)](https://go.dev/)
[![Go](https://github.com/freed-dev-llc/terraform-provider-turingpi/actions/workflows/go.yml/badge.svg)](https://github.com/freed-dev-llc/terraform-provider-turingpi/actions/workflows/go.yml)
[![Security](https://github.com/freed-dev-llc/terraform-provider-turingpi/actions/workflows/security.yml/badge.svg)](https://github.com/freed-dev-llc/terraform-provider-turingpi/actions/workflows/security.yml)
[![Release](https://img.shields.io/github/v/release/freed-dev-llc/terraform-provider-turingpi)](https://github.com/freed-dev-llc/terraform-provider-turingpi/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/freed-dev-llc/terraform-provider-turingpi/total)](https://github.com/freed-dev-llc/terraform-provider-turingpi/releases)
[![License](https://img.shields.io/badge/license-Apache%202.0-blue)](LICENSE)

Manages a Turing Pi 2 through its BMC: power, images, USB and console of the nodes, and the settings, network, access and
firmware of the board.

The board needs the firmware of the [excavador-turing fork](https://turingpi.xyz), 2.60.0 or later. Stock and upstream
firmware are not supported. Coming from version 1? See the [migration guide](docs/guides/migration.md).

## Contents

- [Requirements](#requirements)
- [Quick start](#quick-start)
- [What it manages](#what-it-manages)
- [Secrets](#secrets)
- [Related modules and scripts](#related-modules-and-scripts)
- [Development](#development)
- [License](#license)

## Requirements

- A Turing Pi 2 with the fork's firmware, 2.60.0 or later
- Terraform 1.5 or later, or OpenTofu 1.6 or later
- A network path from the computer that runs Terraform to the BMC

## Quick start

```bash
export TURINGPI_USERNAME=root
export TURINGPI_PASSWORD=...
export TURINGPI_ENDPOINT=https://turingpi.local # optional
```

```hcl
terraform {
  required_providers {
    turingpi = {
      source  = "freed-dev-llc/turingpi"
      version = "~> 2.0"
    }
  }
}

provider "turingpi" {}

resource "turingpi_power" "node1" {
  node  = 1
  state = "on"
}
```

A new board has a certificate that it made itself. Set `insecure = true` (or `TURINGPI_INSECURE=true`) only if you trust
the network, and give the board a certificate with `turingpi_tls_certificate` or `turingpi_tls_acme`.

More: [documentation](docs/index.md) and [examples](examples/README.md).

## What it manages

Each name is a resource; those in *italics* are data sources only. Most resources have a data source of the same name.

| Area | Names (without `turingpi_`) |
|------|------|
| Nodes | `power`, `flash`, `uart`, `usb`, `usb_node1`, `usb_boot`, `clear_usb_boot`, `node_to_msd`, *`nodes`* |
| Board | `hostname`, `ntp`, `cooling`, `config`, `backup`, `bmc_reboot`, `bmc_reload`, *`about`*, *`info`*, *`health`*, *`thermal`* |
| Firmware | `firmware`, `firmware_sources`, `bmc_firmware`, *`firmware_available`*, *`firmware_check`*, *`firmware_slots`* |
| Network | `network_address`, `network_switch`, `network_switch_qos`, `network_reset`, *`network`*, *`network_address_limits`*, *`network_switch_macs`*, *`network_switch_metrics`*, *`network_switch_presets`* |
| Access | `password`, `ssh_keys`, `client_ca`, `tls_certificate`, `tls_acme`, *`access`* |
| Logs | `otlp`, `otlp_test` |
| Storage | `storage_repair`, `sdcard_format`, *`storage`*, *`sdcard`*, *`sdcard_files`* |

Changes that somebody makes on the board show up in the plan. Every resource except `turingpi_password` can be imported,
and the first apply after an import never reboots, flashes or formats anything.

Two of them need care:

- **`turingpi_ssh_keys` is the complete list.** Keys that are not in it are removed from the board.
- **`turingpi_network_address` confirms the change at the new address.** The computer that runs Terraform must reach it,
  otherwise the board goes back to the old one.

## Secrets

Passwords, the TLS private key, the EAB key and the OTLP headers are arguments, so **they are in the Terraform state in
plain text**. See [secrets and the state](docs/guides/state.md) for the list and for ways to protect the state.

## Related modules and scripts

This repository is the Terraform provider. Cluster modules and helper scripts live in a separate repository: [freed-dev-llc/terraform-turingpi-modules](https://github.com/freed-dev-llc/terraform-turingpi-modules). They are listed here only as a reference. Use that repository for module source, versions, and script usage.

`flash-nodes` is a module in that repository. It wraps this provider's flash resources so several nodes can be flashed together. A single node flash in this provider is `turingpi_flash`.

### Cluster modules

| Module | Description |
|--------|-------------|
| [`flash-nodes`](https://github.com/freed-dev-llc/terraform-turingpi-modules/tree/main/modules/flash-nodes) | Flash firmware to Turing Pi nodes |
| [`talos-image`](https://github.com/freed-dev-llc/terraform-turingpi-modules/tree/main/modules/talos-image) | Generate Talos images with extensions |
| [`talos-cluster`](https://github.com/freed-dev-llc/terraform-turingpi-modules/tree/main/modules/talos-cluster) | Deploy a Talos Linux Kubernetes cluster |
| [`k3s-cluster`](https://github.com/freed-dev-llc/terraform-turingpi-modules/tree/main/modules/k3s-cluster) | Deploy a K3s Kubernetes cluster on Armbian |

### Addon modules

| Module | Description |
|--------|-------------|
| [`cert-manager`](https://github.com/freed-dev-llc/terraform-turingpi-modules/tree/main/modules/addons/cert-manager) | TLS certificates with Let's Encrypt and DNS01 |
| [`ingress-nginx`](https://github.com/freed-dev-llc/terraform-turingpi-modules/tree/main/modules/addons/ingress-nginx) | NGINX Ingress controller |
| [`longhorn`](https://github.com/freed-dev-llc/terraform-turingpi-modules/tree/main/modules/addons/longhorn) | Distributed block storage with NVMe support |
| [`metallb`](https://github.com/freed-dev-llc/terraform-turingpi-modules/tree/main/modules/addons/metallb) | MetalLB load balancer |
| [`monitoring`](https://github.com/freed-dev-llc/terraform-turingpi-modules/tree/main/modules/addons/monitoring) | Prometheus, Grafana, and Alertmanager |
| [`portainer`](https://github.com/freed-dev-llc/terraform-turingpi-modules/tree/main/modules/addons/portainer) | Cluster management agent |

### Helper scripts

These scripts are in the modules repository `scripts/` directory:

| Script | Description |
|--------|-------------|
| [`cluster-preflight.sh`](https://github.com/freed-dev-llc/terraform-turingpi-modules/blob/main/scripts/cluster-preflight.sh) | Pre-deployment validation |
| [`talos-wipe.sh`](https://github.com/freed-dev-llc/terraform-turingpi-modules/blob/main/scripts/talos-wipe.sh) | Wipe and shut down a Talos cluster |
| [`k3s-wipe.sh`](https://github.com/freed-dev-llc/terraform-turingpi-modules/blob/main/scripts/k3s-wipe.sh) | Wipe and shut down a K3s cluster |
| [`find-armbian-image.sh`](https://github.com/freed-dev-llc/terraform-turingpi-modules/blob/main/scripts/find-armbian-image.sh) | Find Armbian images and generate first-boot autoconfig |

## Development

Everything compiles, tests and lints in Docker:

```bash
./scripts/docker-check.sh # all CI jobs
make generate             # the BMC client and docs/
make test
```

See [CONTRIBUTING.md](CONTRIBUTING.md) and [how it is built](docs/ARCHITECTURE.md). Set `TF_LOG=DEBUG` when you run
Terraform against a board.

## License

Apache License 2.0. See [LICENSE](LICENSE).
