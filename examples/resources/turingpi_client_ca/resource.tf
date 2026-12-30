resource "turingpi_client_ca" "example" {
  pem = file("${path.module}/ca.pem")
}
