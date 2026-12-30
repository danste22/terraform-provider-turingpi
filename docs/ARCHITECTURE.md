# Architecture Documentation

This document provides visual architecture documentation for the Turing Pi Terraform Provider.

## Table of Contents

1. [System Overview](#system-overview)
2. [Network Topology](#network-topology)
3. [Component Interaction](#component-interaction)
4. [Resource Lifecycle](#resource-lifecycle)
5. [Data Flow](#data-flow)
6. [Authentication Flow](#authentication-flow)

---

## System Overview

```mermaid
%%{init: {'theme': 'neutral'}}%%
graph TB
    subgraph "Terraform Workflow"
        TF[Terraform CLI]
        TFState[(terraform.tfstate)]
        TFConfig[main.tf Configuration]
    end

    subgraph "Provider Layer"
        Provider[terraform-provider-turingpi]
        Auth[auth.go<br/>Token Management]
        Helpers[helpers.go<br/>API Helpers]
    end

    subgraph "Resources"
        RPower[turingpi_power<br/>Node Power Control]
        RFlash[turingpi_flash<br/>Firmware Flashing]
        RNode[turingpi_node<br/>Full Provisioning]
    end

    subgraph "Turing Pi BMC"
        BMC[BMC API<br/>https://turingpi.local]
        UART[UART Interface<br/>Boot Monitoring]
        Nodes[Compute Nodes 1-4]
    end

    TFConfig --> TF
    TF <--> TFState
    TF --> Provider
    Provider --> Auth
    Provider --> Helpers
    Provider --> RPower
    Provider --> RFlash
    Provider --> RNode

    Auth --> BMC
    Helpers --> BMC
    RPower --> BMC
    RFlash --> BMC
    RNode --> BMC
    RNode --> UART
    BMC --> Nodes
```

---

## Network Topology

```mermaid
%%{init: {'theme': 'neutral'}}%%
graph TB
    subgraph "Operator Workstation"
        TF[Terraform CLI]
    end

    subgraph "Network Layer"
        HTTPS[HTTPS/TLS<br/>Port 443]
    end

    subgraph "Turing Pi 2.5 Board"
        subgraph "BMC"
            API[REST API<br/>/api/bmc/*]
            AUTH[Authentication<br/>/api/bmc/authenticate]
            UARTAPI[UART Endpoint<br/>/api/bmc?opt=get&type=uart]
        end

        subgraph "Compute Modules"
            N1[Node 1<br/>Slot 1]
            N2[Node 2<br/>Slot 2]
            N3[Node 3<br/>Slot 3]
            N4[Node 4<br/>Slot 4]
        end

        subgraph "BMC Hardware"
            PWR[Power Control]
            FLASH[Flash Controller]
            UART1[UART 1]
            UART2[UART 2]
            UART3[UART 3]
            UART4[UART 4]
        end
    end

    TF --> HTTPS
    HTTPS --> AUTH
    HTTPS --> API
    HTTPS --> UARTAPI

    API --> PWR
    API --> FLASH
    UARTAPI --> UART1
    UARTAPI --> UART2
    UARTAPI --> UART3
    UARTAPI --> UART4

    PWR --> N1
    PWR --> N2
    PWR --> N3
    PWR --> N4

    FLASH --> N1
    FLASH --> N2
    FLASH --> N3
    FLASH --> N4

    UART1 --> N1
    UART2 --> N2
    UART3 --> N3
    UART4 --> N4
```

---

## Component Interaction

```mermaid
%%{init: {'theme': 'neutral'}}%%
graph LR
    subgraph "Terraform Plugin SDK v2"
        Plugin[plugin.Serve]
        Schema[Provider Schema]
    end

    subgraph "provider/provider.go"
        ProviderFunc[Provider Function]
        ConfigFunc[Configure Function]
        ProviderConfig[ProviderConfig Struct]
    end

    subgraph "provider/auth.go"
        Authenticate[Authenticate Function]
        Token[(Bearer Token)]
    end

    subgraph "provider/bmc_client.go"
        BMCClient[BMCClient]
        PathForm[Path-form /api/bmc]
        Legacy[Legacy flash UART progress]
    end

    subgraph "provider/helpers.go"
        CheckBoot[checkBootStatus]
        CheckPower[checkPowerStatus]
    end

    subgraph "Resource Files"
        ResPower[resource_power.go]
        ResFlash[resource_flash.go]
        ResBoard[hostname ntp cooling TLS ...]
        ResNode[resource_node.go]
    end

    Plugin --> ProviderFunc
    ProviderFunc --> Schema
    Schema --> ConfigFunc
    ConfigFunc --> Authenticate
    Authenticate --> Token
    Token --> ProviderConfig

    ProviderConfig --> ResPower
    ProviderConfig --> ResFlash
    ProviderConfig --> ResBoard
    ProviderConfig --> ResNode

    ResPower --> BMCClient
    ResFlash --> BMCClient
    ResBoard --> BMCClient
    BMCClient --> PathForm
    BMCClient --> Legacy
    ResNode --> CheckBoot
    ResPower --> CheckPower
```

---

## Resource Lifecycle

### turingpi_power Resource

```mermaid
%%{init: {'theme': 'neutral'}}%%
stateDiagram-v2
    [*] --> Create: terraform apply
    Create --> Read: Success
    Create --> [*]: Error

    Read --> Update: State Change Detected
    Read --> Delete: terraform destroy
    Read --> Read: No Changes

    Update --> Read: Success
    Update --> [*]: Error

    Delete --> [*]: Success/Error

    state Create {
        [*] --> SetPowerState
        SetPowerState --> SetResourceID
        SetResourceID --> [*]
    }

    state Update {
        [*] --> CheckCurrentState
        CheckCurrentState --> TogglePower
        TogglePower --> [*]
    }
```

### turingpi_flash Resource

```mermaid
%%{init: {'theme': 'neutral'}}%%
stateDiagram-v2
    [*] --> Create: terraform apply
    Create --> Read: Success
    Create --> [*]: Error

    Read --> ForceNew: firmware_file changed
    Read --> ForceNew: node changed
    Read --> Delete: terraform destroy

    ForceNew --> Delete: Destroy Old
    Delete --> Create: Recreate

    Delete --> [*]: Success

    state Create {
        [*] --> ValidateFirmware
        ValidateFirmware --> InitFlash
        InitFlash --> WaitForCompletion
        WaitForCompletion --> SetResourceID
        SetResourceID --> [*]
    }
```

### turingpi_node Resource (Composite)

```mermaid
%%{init: {'theme': 'neutral'}}%%
stateDiagram-v2
    [*] --> Create: terraform apply

    state Create {
        [*] --> PowerControl
        PowerControl --> FlashFirmware: firmware_file set
        PowerControl --> BootCheck: No firmware
        FlashFirmware --> BootCheck: boot_check enabled
        FlashFirmware --> Complete: No boot_check
        BootCheck --> Complete: Pattern found
        BootCheck --> Timeout: Timeout exceeded
        Complete --> [*]
        Timeout --> [*]: Error
    }

    Create --> Read: Success
    Read --> Delete: terraform destroy

    state Delete {
        [*] --> PowerOff
        PowerOff --> [*]
    }

    Delete --> [*]
```

---

## Data Flow

### Provisioning Workflow

```mermaid
%%{init: {'theme': 'neutral'}}%%
sequenceDiagram
    participant User
    participant Terraform
    participant Provider
    participant BMC
    participant Node

    User->>Terraform: terraform apply
    Terraform->>Provider: Configure Provider
    Provider->>BMC: POST /api/bmc/authenticate
    BMC-->>Provider: Bearer Token

    alt turingpi_node resource
        Provider->>BMC: Power On Node
        BMC->>Node: Enable Power
        Node-->>BMC: Power OK

        opt firmware_file specified
            Provider->>BMC: Flash Firmware
            BMC->>Node: Write Firmware
            Node-->>BMC: Flash Complete
        end

        opt boot_check enabled
            loop Until Pattern Found or Timeout
                Provider->>BMC: GET /api/bmc?opt=get&type=uart&node=N
                BMC->>Node: Read UART
                Node-->>BMC: UART Output
                BMC-->>Provider: UART Response
                Provider->>Provider: Check for login prompt
            end
        end
    end

    Provider-->>Terraform: Resource Created
    Terraform-->>User: Apply Complete
```

### Boot Verification Detail

```mermaid
%%{init: {'theme': 'neutral'}}%%
sequenceDiagram
    participant Provider
    participant BMC
    participant UART
    participant Node

    Provider->>Provider: Start boot_check timer

    loop Poll UART (default: login_prompt_timeout)
        Provider->>BMC: GET /api/bmc?opt=get&type=uart&node={id}
        BMC->>UART: Read Buffer
        UART->>Node: Serial RX
        Node-->>UART: Boot Messages
        UART-->>BMC: UART Content
        BMC-->>Provider: JSON Response

        alt Pattern Found
            Provider->>Provider: Match "login:" or custom pattern
            Provider-->>Provider: Return Success
        else Timeout
            Provider-->>Provider: Return Error with last output
        end
    end
```

---

## Authentication Flow

```mermaid
%%{init: {'theme': 'neutral'}}%%
sequenceDiagram
    participant TF as Terraform
    participant Provider
    participant Auth as auth.go
    participant BMC as BMC API

    TF->>Provider: Initialize Provider
    Provider->>Auth: Authenticate(endpoint, username, password)

    Auth->>BMC: POST /api/bmc/authenticate
    Note over Auth,BMC: Body: {"username": "...", "password": "..."}

    alt Success
        BMC-->>Auth: 200 OK + Token
        Auth-->>Provider: token string
        Provider->>Provider: Store in ProviderConfig.Token
    else Failure
        BMC-->>Auth: 401 Unauthorized
        Auth-->>Provider: Error
        Provider-->>TF: Configuration Error
    end

    Note over Provider: Token used in all subsequent requests
    Provider->>BMC: GET /api/bmc/...
    Note over Provider,BMC: Header: Authorization: Bearer {token}
```

---

## API Endpoints Reference

v2 talks to bmcd hive path form. Success is bare JSON or `204`. A refusal is `application/problem+json`. OTLP needs hive 2.60.0.

| Endpoint | Method | Purpose | Auth |
|----------|--------|---------|------|
| `/api/bmc/authenticate` | POST | Get bearer token | None |
| `/api/bmc/about` | GET | Firmware, daemon, kernel, board identity | Bearer |
| `/api/bmc/info` | GET | Storage and interfaces | Bearer |
| `/api/bmc/power` | GET, POST | Read or set node power | Bearer |
| `/api/bmc/reset` | POST | Restart one node | Bearer |
| `/api/bmc/usb` | GET, POST | Read or set USB routing | Bearer |
| `/api/bmc/reboot` | POST | Reboot the BMC | Bearer |
| `/api/bmc/reload` | POST | Restart the daemon | Bearer |
| `/api/bmc/hostname` | GET, POST | Read or set the board name | Bearer |
| `/api/bmc/ntp` | GET, POST | Read or replace time sources | Bearer |
| `/api/bmc/otlp` | GET, PUT | Read or set OTLP log export | Bearer |
| `/api/bmc/otlp/test` | POST | Send one OTLP test record | Bearer |
| `/api/bmc/cooling` | GET, POST | Read or set a fan step | Bearer |
| `/api/bmc/sdcard` | GET | SD card size and free space | Bearer |
| `/api/bmc/sdcard/files` | GET | Files on the SD card | Bearer |
| `/api/bmc/sdcard/format` | POST | Format the SD card | Bearer |
| `/api/bmc/usb-boot` | POST | Enable USB boot | Bearer |
| `/api/bmc/usb-boot/clear` | POST | Clear USB boot | Bearer |
| `/api/bmc/node-to-msd` | POST | Reboot a node into mass-storage mode | Bearer |
| `/api/bmc/usb/node1` | POST | Node 1 alternative USB port | Bearer |
| `/api/bmc/network/reset` | POST | Reset the network switch | Bearer |
| `/api/bmc/health` | GET | Board health | Bearer |
| `/api/bmc/nodes` | GET | Node inventory | Bearer |
| `/api/bmc/storage` | GET | Settings storage state | Bearer |
| `/api/bmc/storage/repair` | POST | Repair the settings volume | Bearer |
| `/api/bmc/access` | GET | Access state | Bearer |
| `/api/bmc/access/password` | POST | Change a password | Bearer |
| `/api/bmc/access/ssh-keys` | GET, POST, DELETE | Read or change SSH keys | Bearer |
| `/api/bmc/access/client-ca` | PUT, DELETE | Set or remove the client CA | Bearer |
| `/api/bmc/config` | GET, POST | Read or apply the configuration document | Bearer |
| `/api/bmc/thermal` | GET | Temperatures and fan step | Bearer |
| `/api/bmc/network` | GET | Interfaces and switch ports | Bearer |
| `/api/bmc/firmware/sources` | GET, POST | Read or replace firmware sources | Bearer |
| `/api/bmc/firmware/available` | GET | Catalogue candidates | Bearer |
| `/api/bmc/firmware/check` | GET | Firmware update check | Bearer |
| `/api/bmc/firmware/slots` | GET | Firmware slots | Bearer |
| `/api/bmc/firmware/install` | POST | Stage a catalogue firmware version | Bearer |
| `/api/bmc/firmware/unstage` | POST | Unstage a catalogue firmware version | Bearer |
| `/api/bmc/tls/certificate` | GET, PUT, DELETE | Read, install, or remove the HTTPS certificate | Bearer |
| `/api/bmc/tls/acme` | GET, PUT, DELETE | Read, set, or disable ACME | Bearer |
| `/api/bmc/tls/acme/renew` | POST | Ask the CA for a certificate now | Bearer |
| `/api/bmc/backup` | POST | Download a configuration backup | Bearer |
| `/api/bmc/network/address` | GET, PUT | Read or apply the board address | Bearer |
| `/api/bmc/network/address/confirm` | POST | Confirm a pending address change | Bearer |
| `/api/bmc/network/address/revert` | POST | Revert a pending address change | Bearer |
| `/api/bmc/network/address/limits` | GET | Address bounds | Bearer |
| `/api/bmc/network/switch` | GET, PUT | Read or apply the switch layout | Bearer |
| `/api/bmc/network/switch/confirm` | POST | Confirm a pending switch change | Bearer |
| `/api/bmc/network/switch/revert` | POST | Revert a pending switch change | Bearer |
| `/api/bmc/network/switch/presets` | GET | Switch presets | Bearer |
| `/api/bmc/network/switch/metrics` | GET | Switch metrics | Bearer |
| `/api/bmc/network/switch/macs` | GET | Learned MAC addresses | Bearer |
| `/api/bmc/network/switch/qos` | GET, POST | Read or change switch QoS | Bearer |
| `/api/bmc?opt=get&type=uart&node={id}` | GET | Read UART output (no path form) | Bearer |
| `/api/bmc?opt=set&type=uart&node={id}` | POST | Write UART (no path form) | Bearer |
| `/api/bmc?opt=set&type=flash` | POST | Initiate node flash (no path form) | Bearer |
| `/api/bmc?opt=get&type=flash` | GET | Flash progress (no path form) | Bearer |
| `/api/bmc?opt=set&type=firmware` | POST | Initiate local BMC firmware upload | Bearer |
| `/api/bmc/upload/{handle}` | POST | Upload firmware or flash body | Bearer |
| `/api/bmc/upload/{handle}/cancel` | POST | Cancel an upload | Bearer |

Syslog waits until it lands on hive. OpenAPI, the serial websocket, and `/metrics` are not Terraform objects.

---

## Environment Variables

| Variable | Purpose | Default |
|----------|---------|---------|
| `TURINGPI_USERNAME` | BMC username | - |
| `TURINGPI_PASSWORD` | BMC password | - |
| `TURINGPI_ENDPOINT` | BMC URL | `https://turingpi.local` |
| `TURINGPI_INSECURE` | Skip TLS verification | `false` |

---

## File Structure

```
terraform-provider-turingpi/
├── main.go                              # Plugin entry point
├── provider/
│   ├── provider.go                      # Provider schema and config
│   ├── auth.go                          # Authentication logic
│   ├── helpers.go                       # Shared API helpers
│   ├── http_retry.go                    # Retry transport for transient BMC failures
│   ├── bmc_client.go                    # Path-form BMC client
│   ├── data_source_about.go            # BMC version info
│   ├── data_source_info.go             # BMC info (version, network, storage)
│   ├── data_source_power.go            # Node power status
│   ├── data_source_sdcard.go           # SD card storage info
│   ├── data_source_uart.go             # UART serial output
│   ├── data_source_usb.go             # USB routing config
│   ├── data_source_board.go            # Remaining hive read operations
│   ├── resource_bmc_firmware.go        # Local BMC firmware upload
│   ├── resource_firmware.go            # Catalogue firmware install
│   ├── resource_bmc_reboot.go          # BMC reboot
│   ├── resource_bmc_reload.go          # BMC daemon reload
│   ├── resource_clear_usb_boot.go      # Clear USB boot status
│   ├── resource_flash.go               # Firmware flash
│   ├── resource_network.go             # Address, switch, QoS
│   ├── resource_network_reset.go       # Network switch reset
│   ├── resource_node.go                # Combined node management
│   ├── resource_node_to_msd.go         # USB Mass Storage mode
│   ├── resource_power.go               # Node power control
│   ├── resource_uart.go                # UART write
│   ├── resource_usb.go                 # USB routing
│   ├── resource_usb_boot.go            # USB boot mode
│   ├── resource_hostname.go            # Hostname
│   ├── resource_ntp.go                 # NTP
│   ├── resource_cooling.go             # Cooling
│   ├── resource_config.go              # Configuration apply
│   ├── resource_access.go              # Password, SSH keys, client CA
│   ├── resource_tls.go                 # Certificate and ACME
│   ├── resource_actions.go             # Backup, repair, format, USB node 1
│   ├── resource_firmware.go            # Catalogue firmware
│   └── resource_otlp.go                # OTLP log export
├── docs/
│   ├── index.md                         # Registry documentation
│   ├── data-sources/                    # Data source documentation
│   └── resources/                       # Resource documentation
├── examples/                            # Usage examples
└── .goreleaser.yml                      # Release configuration
```
