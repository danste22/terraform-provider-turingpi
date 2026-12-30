resource "turingpi_backup" "example" {
  path = "${path.module}/board-backup.tar.gz"

  triggers = {
    month = "2026-12"
  }
}
