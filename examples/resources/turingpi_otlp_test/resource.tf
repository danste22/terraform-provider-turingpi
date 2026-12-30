# Send one record and stop if the collector does not take it.
resource "turingpi_otlp_test" "example" {
  triggers = {
    collector = "logs.example.com"
  }

  lifecycle {
    postcondition {
      condition     = self.ok
      error_message = "The collector refused the record."
    }
  }
}
