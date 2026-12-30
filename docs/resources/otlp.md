---
page_title: "turingpi_otlp Resource - Turing Pi"
subcategory: ""
description: |-
  Sends BMC logs to an OTLP/HTTP collector.
---

# turingpi_otlp (Resource)

Sends BMC logs to an OpenTelemetry collector, or to VictoriaLogs, over OTLP/HTTP. Header values are never read back. An argument you remove is removed from the board. Destroy switches the export off and clears the endpoint, the CA certificate and the headers.

Requires bmcd hive 2.60.0.

## Example Usage

```hcl
resource "turingpi_otlp" "board" {
  enabled        = true
  endpoint       = "http://collector.example:4318/v1/logs"
  include_kernel = true
  headers = {
    Authorization = "Bearer example"
  }
}
```

## Argument Reference

- `enabled` - (Required, Boolean) True exports log records. False stops the export and keeps the other settings on the board.
- `endpoint` - (Optional, String) Full OTLP/HTTP URL. Required when `enabled` is true.
- `ca_certificate` - (Optional, String) PEM. When set, the only roots the collector certificate is checked against.
- `headers` - (Optional, Map of String, Sensitive) Request headers. Values are never returned.
- `include_kernel` - (Optional, Boolean) True also exports kernel messages. Defaults to true.

## Attribute Reference

- `id` - `otlp`.
- `header_names` - Header names stored on the board.
- `document` - OTLP settings without header values, and status.

## Import

```shell
terraform import turingpi_otlp.board otlp
```
