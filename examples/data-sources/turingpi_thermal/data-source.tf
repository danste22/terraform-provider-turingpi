data "turingpi_thermal" "example" {}

output "temperatures" {
  description = "The temperatures in degrees Celsius."
  value       = data.turingpi_thermal.example.sensors[*].temperature_c
}
