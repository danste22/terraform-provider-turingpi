data "turingpi_access" "example" {}

output "local_account" {
  description = "The account that logs in with a password."
  value       = data.turingpi_access.example.local_account
}
