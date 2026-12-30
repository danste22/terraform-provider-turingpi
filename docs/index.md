---
page_title: "Turing Pi Provider"
subcategory: ""
description: |-
  Terraform provider for managing a Turing Pi 2 BMC on this fork's firmware (bmcd hive 2.59.0).
---

# Turing Pi Provider

The Turing Pi provider manages a Turing Pi 2 BMC that runs this fork's firmware, bmcd hive 2.59.0. It uses the path-form BMC API to power and flash compute nodes and to manage board settings.

v2.0.0 requires that firmware. See the migration guide in the provider repository if you are moving from v1.x.

## Features

- Node power, flash, USB routing, USB boot, and UART
- BMC firmware catalogue install, or local `.tpu` upload
- Board hostname, NTP, cooling, config, backup, and OTLP log export
- Access and TLS, including password, SSH keys, client CA, certificate, and ACME
- Network address and switch apply with confirm and revert
- SD card status, format, and storage repair
- BMC reboot and daemon reload
- Retry of reads and of the idempotent power, reload, and authenticate calls

## Example Usage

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
  username = "root"
  password = "turing"
  endpoint = "https://turingpi.local"
}

resource "turingpi_power" "node1" {
  node  = 1
  state = "on"
}

resource "turingpi_flash" "node1" {
  node         = 1
  firmware_url = "https://example.local/firmware.img"
}
```

## Authentication

The provider logs in to the BMC with a username and password, then sends the bearer token on later calls. If the board ends the session, for example after a reboot, the provider logs in again once.

- `username` - (Required) BMC username. Can also be set with `TURINGPI_USERNAME`.
- `password` - (Required, Sensitive) BMC password. Can also be set with `TURINGPI_PASSWORD`.
- `endpoint` - (Optional) BMC API URL. Defaults to `https://turingpi.local`. Can also be set with `TURINGPI_ENDPOINT`.
- `insecure` - (Optional) Skip TLS certificate verification. Defaults to `false`. Can also be set with `TURINGPI_INSECURE`.

```bash
export TURINGPI_USERNAME=root
export TURINGPI_PASSWORD=turing
export TURINGPI_ENDPOINT=https://10.10.88.70
export TURINGPI_INSECURE=true
```

```hcl
provider "turingpi" {}
```

## Data Sources

- [turingpi_about](data-sources/about.md) - BMC version and build information
- [turingpi_info](data-sources/info.md) - Version, network, storage, and node power
- [turingpi_power](data-sources/power.md) - Power state of nodes 1-4
- [turingpi_usb](data-sources/usb.md) - Current USB routing
- [turingpi_uart](data-sources/uart.md) - UART buffer for one node
- [turingpi_sdcard](data-sources/sdcard.md) - SD card size and free space
- [turingpi_sdcard_files](data-sources/sdcard_files.md) - Files on the SD card
- [turingpi_health](data-sources/health.md) - Board health
- [turingpi_nodes](data-sources/nodes.md) - Node inventory
- [turingpi_storage](data-sources/storage.md) - Settings storage state
- [turingpi_access](data-sources/access.md) - Access state
- [turingpi_config](data-sources/config.md) - Configuration document
- [turingpi_hostname](data-sources/hostname.md) - Board hostname
- [turingpi_thermal](data-sources/thermal.md) - Temperatures and fan step
- [turingpi_network](data-sources/network.md) - Interfaces and switch ports
- [turingpi_network_address](data-sources/network_address.md) - Board address
- [turingpi_network_address_limits](data-sources/network_address_limits.md) - Address bounds
- [turingpi_network_switch](data-sources/network_switch.md) - Switch configuration
- [turingpi_network_switch_presets](data-sources/network_switch_presets.md) - Switch presets
- [turingpi_network_switch_metrics](data-sources/network_switch_metrics.md) - Switch metrics
- [turingpi_network_switch_macs](data-sources/network_switch_macs.md) - Learned MAC addresses
- [turingpi_network_switch_qos](data-sources/network_switch_qos.md) - Switch QoS
- [turingpi_ntp](data-sources/ntp.md) - Time sources
- [turingpi_cooling](data-sources/cooling.md) - Cooling devices
- [turingpi_firmware_slots](data-sources/firmware_slots.md) - Firmware slots
- [turingpi_firmware_sources](data-sources/firmware_sources.md) - Firmware sources
- [turingpi_firmware_available](data-sources/firmware_available.md) - Catalogue candidates
- [turingpi_firmware_check](data-sources/firmware_check.md) - Firmware update check
- [turingpi_tls_certificate](data-sources/tls_certificate.md) - Served certificate metadata
- [turingpi_tls_acme](data-sources/tls_acme.md) - ACME settings
- [turingpi_ssh_keys](data-sources/ssh_keys.md) - SSH keys
- [turingpi_otlp](data-sources/otlp.md) - OTLP log export

## Resources

- [turingpi_power](resources/power.md) - Node power
- [turingpi_flash](resources/flash.md) - Node flash
- [turingpi_usb](resources/usb.md) - USB routing
- [turingpi_usb_node1](resources/usb_node1.md) - Node 1 alternative USB port
- [turingpi_usb_boot](resources/usb_boot.md) - USB boot
- [turingpi_clear_usb_boot](resources/clear_usb_boot.md) - Clear USB boot
- [turingpi_node_to_msd](resources/node_to_msd.md) - USB mass-storage mode
- [turingpi_uart](resources/uart.md) - UART write
- [turingpi_bmc_firmware](resources/bmc_firmware.md) - Local BMC firmware upload
- [turingpi_firmware_sources](resources/firmware_sources.md) - Firmware sources
- [turingpi_firmware](resources/firmware.md) - Catalogue firmware stage
- [turingpi_hostname](resources/hostname.md) - BMC hostname
- [turingpi_ntp](resources/ntp.md) - Time sources
- [turingpi_cooling](resources/cooling.md) - Cooling
- [turingpi_config](resources/config.md) - Configuration apply
- [turingpi_password](resources/password.md) - Password change
- [turingpi_ssh_keys](resources/ssh_keys.md) - SSH keys
- [turingpi_client_ca](resources/client_ca.md) - Client CA
- [turingpi_tls_certificate](resources/tls_certificate.md) - HTTPS certificate
- [turingpi_tls_acme](resources/tls_acme.md) - ACME
- [turingpi_backup](resources/backup.md) - Configuration backup
- [turingpi_storage_repair](resources/storage_repair.md) - Storage repair
- [turingpi_sdcard_format](resources/sdcard_format.md) - SD card format
- [turingpi_network_address](resources/network_address.md) - Board address
- [turingpi_network_switch](resources/network_switch.md) - Switch layout
- [turingpi_network_switch_qos](resources/network_switch_qos.md) - Switch QoS
- [turingpi_network_reset](resources/network_reset.md) - Switch reset
- [turingpi_bmc_reboot](resources/bmc_reboot.md) - BMC reboot
- [turingpi_bmc_reload](resources/bmc_reload.md) - BMC daemon reload
- [turingpi_otlp](resources/otlp.md) - OTLP log export
- [turingpi_otlp_test](resources/otlp_test.md) - OTLP test record
- [turingpi_node](resources/node.md) - Deprecated combined node resource
