variable "collector_token" {
  type        = string
  sensitive   = true
  description = "The token of the log collector."
}

resource "turingpi_otlp" "example" {
  enabled  = true
  endpoint = "https://logs.example.com:4318"
  headers = {
    Authorization = "Bearer ${var.collector_token}"
  }
}
