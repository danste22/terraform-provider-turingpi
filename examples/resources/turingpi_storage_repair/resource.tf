data "turingpi_storage" "board" {}

resource "turingpi_storage_repair" "example" {
  count = data.turingpi_storage.board.repairable ? 1 : 0

  confirm = true
}
