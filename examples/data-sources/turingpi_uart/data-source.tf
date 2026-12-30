data "turingpi_uart" "example" {
  node = 1
}

output "console" {
  description = "What node 1 wrote since the last read."
  value       = data.turingpi_uart.example.output
}
