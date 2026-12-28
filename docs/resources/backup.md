---
page_title: "turingpi_backup Resource - Turing Pi"
subcategory: ""
description: |-
  Downloads a backup of the board configuration.
---

# turingpi_backup (Resource)

Downloads a backup of the board configuration to a local file. The archive is sensitive. Create runs the download. Destroy is a no-op. Change `triggers` to download again.

Requires bmcd hive 2.59.0.

## Example Usage

```hcl
resource "turingpi_backup" "board" {
  path = "${path.module}/bmc-backup.gz"
}
```

## Argument Reference

- `path` - (Required, String) Local path where the gzip backup is written.
- `triggers` - (Optional, Map of String) When changed, downloads the backup again.

## Attribute Reference

- `id` - `backup`.
- `last_run` - Timestamp of the last successful run.

## Import

This resource is not importable. Create runs the action.

