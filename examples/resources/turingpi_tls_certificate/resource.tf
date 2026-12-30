variable "board_key" {
  type        = string
  sensitive   = true
  description = "The private key of the certificate, PEM."
}

resource "turingpi_tls_certificate" "example" {
  certificate = file("${path.module}/board.pem")
  private_key = var.board_key
}
