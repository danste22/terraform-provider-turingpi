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

This provider manages a Turing Pi 2 BMC that runs this fork's firmware, bmcd hive 2.59.0. It talks to the path-form BMC API. It powers and flashes compute nodes, and it manages board settings such as hostname, network, firmware, access, and TLS.

v2.0.0 requires that firmware. Stock and upstream BMC firmware are not supported. See the [Migration Guide](docs/MIGRATION.md) if you are moving from v1.x.

## Contents

- [Features](#features)
- [Requirements](#requirements)
- [Related modules and scripts](#related-modules-and-scripts)
- [Documentation](#documentation)
- [Quick Start](#quick-start)
- [Data Sources](#data-sources)
- [Resources](#resources)
- [Examples](#examples)
- [Development](#development)
- [License](#license)

## Features

- **Path-form BMC API.** Calls such as `GET /api/bmc/about` and `POST /api/bmc/power`. Success is JSON or `204`. A refusal is `application/problem+json`.
- **Authentication.** Username and password, or `TURINGPI_USERNAME` and `TURINGPI_PASSWORD`. The provider stores a bearer token for later calls.
- **Node power.** Turn a node on or off, or reset it.
- **Node flash.** Write a node image from a URL, a local file, or a file already on the SD card. Prefer the URL path.
- **USB and boot modes.** Route USB, enable USB boot, reboot a node into mass-storage mode, and clear USB boot.
- **UART.** Read a node's serial buffer, or write a command to it.
- **BMC firmware.** Stage a catalogue version, or upload a local `.tpu`.
- **Board settings.** Hostname, NTP, cooling, config export and apply, backup, and OTLP log export.
- **Access and TLS.** Password, SSH keys, client CA, HTTPS certificate, and ACME. Secrets stay out of read-back state.
- **Network.** Board address and switch layout, with confirm and revert. Switch QoS and a switch reset.
- **Storage.** SD card status and files, SD card format, and storage repair.
- **BMC reboot and reload.** Reboot the BMC, or restart the daemon, and wait until it answers again.
- **Retries.** Reads, power, reload, and authenticate retry connection errors and 502/503/504. Other writes run once.

## Requirements

- A Turing Pi 2 board on this fork's firmware with bmcd 2.59.0
- Terraform `>= 1.5` or a current OpenTofu release
- Network access from the machine that runs Terraform to the BMC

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

## Documentation

- [Migration Guide](docs/MIGRATION.md) — move from v1.x to v2.0.0
- [Architecture](docs/ARCHITECTURE.md) — request flow and BMC endpoints
- [Resource docs](docs/resources) and [data source docs](docs/data-sources) — schema for every object
- [Terraform Registry](https://registry.terraform.io/providers/freed-dev-llc/turingpi) — published provider docs

## Quick Start

`terraform init` downloads the provider from the [Terraform Registry](https://registry.terraform.io/providers/freed-dev-llc/turingpi).

```hcl
terraform {
  required_providers {
    turingpi = {
      source  = "freed-dev-llc/turingpi"
      version = "~> 2.0.0"
    }
  }
}

provider "turingpi" {
  username = "root"                   # or TURINGPI_USERNAME
  password = "turing"                 # or TURINGPI_PASSWORD
  endpoint = "https://turingpi.local" # or TURINGPI_ENDPOINT
  insecure = false                    # or TURINGPI_INSECURE
}

resource "turingpi_power" "node1" {
  node  = 1
  state = "on"
}
```

Environment variables:

```bash
export TURINGPI_USERNAME=root
export TURINGPI_PASSWORD=turing
export TURINGPI_ENDPOINT=https://10.10.88.70
export TURINGPI_INSECURE=true
```

```hcl
provider "turingpi" {}
```

| Argument | Required | Default | Purpose |
|----------|----------|---------|---------|
| `username` | yes | `TURINGPI_USERNAME` | BMC username |
| `password` | yes | `TURINGPI_PASSWORD` | BMC password. Sensitive. |
| `endpoint` | no | `https://turingpi.local` | BMC URL |
| `insecure` | no | `false` | Skip TLS verification for a self-signed or expired certificate |

## Data Sources

`about`, `info`, `power`, `usb`, `uart`, and `sdcard` keep typed fields. The other data sources return the BMC JSON in `document`.

```hcl
data "turingpi_about" "bmc" {}

output "firmware_version" {
  value = data.turingpi_about.bmc.firmware_version
}

data "turingpi_health" "board" {}

output "health" {
  value = data.turingpi_health.board.document
}
```

| Data source | Reads |
|-------------|-------|
| [`turingpi_about`](docs/data-sources/about.md) | API, daemon, firmware, and build versions |
| [`turingpi_info`](docs/data-sources/info.md) | Version, network, storage, and node power |
| [`turingpi_power`](docs/data-sources/power.md) | Power state of nodes 1-4 |
| [`turingpi_usb`](docs/data-sources/usb.md) | Current USB routing |
| [`turingpi_uart`](docs/data-sources/uart.md) | UART buffer for one node. The read clears the buffer. |
| [`turingpi_sdcard`](docs/data-sources/sdcard.md) | SD card size and free space |
| [`turingpi_sdcard_files`](docs/data-sources/sdcard_files.md) | Files on the SD card that can be flashed |
| [`turingpi_health`](docs/data-sources/health.md) | Uptime, load, memory, NAND, and clock |
| [`turingpi_nodes`](docs/data-sources/nodes.md) | Node names, modules, power-on times, serial speeds |
| [`turingpi_storage`](docs/data-sources/storage.md) | Whether the board is keeping its settings |
| [`turingpi_access`](docs/data-sources/access.md) | Who may reach the board |
| [`turingpi_config`](docs/data-sources/config.md) | Full configuration document |
| [`turingpi_hostname`](docs/data-sources/hostname.md) | Live hostname and the name after the next boot |
| [`turingpi_thermal`](docs/data-sources/thermal.md) | Sensors, trip points, and fan step |
| [`turingpi_network`](docs/data-sources/network.md) | Interfaces and switch ports |
| [`turingpi_network_address`](docs/data-sources/network_address.md) | Running, configured, and live board address |
| [`turingpi_network_address_limits`](docs/data-sources/network_address_limits.md) | Allowed address bounds |
| [`turingpi_network_switch`](docs/data-sources/network_switch.md) | Switch configuration |
| [`turingpi_network_switch_presets`](docs/data-sources/network_switch_presets.md) | Switch presets |
| [`turingpi_network_switch_metrics`](docs/data-sources/network_switch_metrics.md) | Port counters and bond state |
| [`turingpi_network_switch_macs`](docs/data-sources/network_switch_macs.md) | Learned MAC addresses |
| [`turingpi_network_switch_qos`](docs/data-sources/network_switch_qos.md) | QoS capability and pending trial |
| [`turingpi_ntp`](docs/data-sources/ntp.md) | Time sources and clock state |
| [`turingpi_cooling`](docs/data-sources/cooling.md) | Cooling devices and setpoints |
| [`turingpi_firmware_slots`](docs/data-sources/firmware_slots.md) | A/B slots and staged image |
| [`turingpi_firmware_sources`](docs/data-sources/firmware_sources.md) | Firmware sources |
| [`turingpi_firmware_available`](docs/data-sources/firmware_available.md) | Catalogue candidates |
| [`turingpi_firmware_check`](docs/data-sources/firmware_check.md) | Whether a newer release exists |
| [`turingpi_tls_certificate`](docs/data-sources/tls_certificate.md) | Served certificate metadata |
| [`turingpi_tls_acme`](docs/data-sources/tls_acme.md) | ACME settings without secrets |
| [`turingpi_ssh_keys`](docs/data-sources/ssh_keys.md) | SSH keys root trusts |
| [`turingpi_otlp`](docs/data-sources/otlp.md) | OTLP log export settings without header values |

## Resources

Node IDs are 1-4, matching the labels on the board.

```hcl
resource "turingpi_power" "node1" {
  node  = 1
  state = "on"
}

resource "turingpi_flash" "node1" {
  node         = 1
  firmware_url = "https://example.local/firmware.img"
}

resource "turingpi_hostname" "board" {
  name = "turingpi"
}
```

| Resource | Purpose |
|----------|---------|
| [`turingpi_power`](docs/resources/power.md) | Power a node on or off, or reset it |
| [`turingpi_flash`](docs/resources/flash.md) | Flash a node from a URL, local file, or SD card path |
| [`turingpi_usb`](docs/resources/usb.md) | Route USB to a node, USB-A, or the BMC |
| [`turingpi_usb_node1`](docs/resources/usb_node1.md) | Node 1 alternative USB port on board revision v2.4 |
| [`turingpi_usb_boot`](docs/resources/usb_boot.md) | Enable USB boot for a node |
| [`turingpi_clear_usb_boot`](docs/resources/clear_usb_boot.md) | Clear USB boot |
| [`turingpi_node_to_msd`](docs/resources/node_to_msd.md) | Reboot a node into USB mass-storage mode |
| [`turingpi_uart`](docs/resources/uart.md) | Write to a node's serial console |
| [`turingpi_bmc_firmware`](docs/resources/bmc_firmware.md) | Upload a local `.tpu`, or use a file already on the BMC |
| [`turingpi_firmware_sources`](docs/resources/firmware_sources.md) | Replace the firmware source list |
| [`turingpi_firmware`](docs/resources/firmware.md) | Stage a catalogue version for the next boot |
| [`turingpi_hostname`](docs/resources/hostname.md) | Set the BMC hostname |
| [`turingpi_ntp`](docs/resources/ntp.md) | Replace the time sources |
| [`turingpi_cooling`](docs/resources/cooling.md) | Set a fan step, or return the fan to auto |
| [`turingpi_config`](docs/resources/config.md) | Apply an exported configuration document |
| [`turingpi_password`](docs/resources/password.md) | Change a local BMC password |
| [`turingpi_ssh_keys`](docs/resources/ssh_keys.md) | Set the SSH keys root trusts |
| [`turingpi_client_ca`](docs/resources/client_ca.md) | Set the client CA |
| [`turingpi_tls_certificate`](docs/resources/tls_certificate.md) | Install the HTTPS certificate |
| [`turingpi_tls_acme`](docs/resources/tls_acme.md) | Configure ACME against a private CA |
| [`turingpi_backup`](docs/resources/backup.md) | Download a configuration backup |
| [`turingpi_storage_repair`](docs/resources/storage_repair.md) | Repair the settings volume and reboot |
| [`turingpi_sdcard_format`](docs/resources/sdcard_format.md) | Format the BMC SD card |
| [`turingpi_network_address`](docs/resources/network_address.md) | Apply the board address, then confirm |
| [`turingpi_network_switch`](docs/resources/network_switch.md) | Apply the switch layout, then confirm |
| [`turingpi_network_switch_qos`](docs/resources/network_switch_qos.md) | Test, confirm, or revert switch QoS |
| [`turingpi_network_reset`](docs/resources/network_reset.md) | Reset the network switch |
| [`turingpi_bmc_reboot`](docs/resources/bmc_reboot.md) | Reboot the BMC |
| [`turingpi_bmc_reload`](docs/resources/bmc_reload.md) | Restart the BMC daemon |
| [`turingpi_otlp`](docs/resources/otlp.md) | Send BMC logs to an OTLP/HTTP collector |
| [`turingpi_otlp_test`](docs/resources/otlp_test.md) | Send one OTLP test record |
| [`turingpi_node`](docs/resources/node.md) | Deprecated. Compose `turingpi_power` and `turingpi_flash` instead. |

`firmware_file` on `turingpi_flash` is deprecated. The BMC can report that upload as finished before the eMMC write ends. Prefer `firmware_url`.

`turingpi_network_address` and `turingpi_network_switch` apply a change, then confirm it. Run apply from a host that can still reach the board after the change. If confirm fails, the provider reverts.

## Examples

| Directory | What it shows |
|-----------|----------------|
| [basic](./examples/basic) | Power nodes on |
| [flash-firmware](./examples/flash-firmware) | Flash nodes from a URL |
| [full-provisioning](./examples/full-provisioning) | Power, flash, and UART boot check with the deprecated `turingpi_node` resource |
| [board-settings](./examples/board-settings) | Hostname, NTP, cooling, and health |

## Development

Compile, test, lint, and scan in Docker. The check image pins Go 1.27.5, Terraform 1.17.3, and OpenTofu 1.13.13.

```bash
git clone https://github.com/freed-dev-llc/terraform-provider-turingpi.git
cd terraform-provider-turingpi

./scripts/docker-check.sh

./scripts/docker-run.sh go build -o terraform-provider-turingpi
./scripts/docker-run.sh go test -v -race ./...
```

Set `TF_LOG=DEBUG` when you run Terraform against a board.

## License

Apache License 2.0. See [LICENSE](LICENSE).
