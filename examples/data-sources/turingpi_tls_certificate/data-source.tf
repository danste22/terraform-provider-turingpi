data "turingpi_tls_certificate" "example" {}

output "certificate_ends" {
  description = "When the certificate of the board ends."
  value       = data.turingpi_tls_certificate.example.not_after
}
