---
page_title: "turingpi_otlp_test Resource - Turing Pi"
subcategory: ""
description: |-
  Sends one OTLP test record with the stored settings.
---

# turingpi_otlp_test (Resource)

Sends one OTLP test record now. The board waits for the collector answer, at most 10 seconds. The board returns 409 when no endpoint is set, or while another test is running.

Requires bmcd hive 2.60.0.

This is an action resource. Create sends the test. Destroy is a no-op. Change `triggers` to send another record.

## Example Usage

```hcl
resource "turingpi_otlp_test" "now" {
  triggers = {
    run = "1"
  }
}
```

## Argument Reference

- `triggers` - (Optional, Map of String) A map of values that, when changed, re-runs the action.

## Attribute Reference

- `id` - `otlp-test`.
- `document` - The test outcome as JSON.
- `last_run` - Timestamp of the last successful run.
