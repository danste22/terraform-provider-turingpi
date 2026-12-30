data "turingpi_health" "example" {}

check "clock" {
  assert {
    condition     = data.turingpi_health.example.clock.synchronised
    error_message = "The clock of the board is not synchronised."
  }
}
