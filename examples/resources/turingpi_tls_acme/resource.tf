resource "turingpi_tls_acme" "example" {
  directory_url = "https://ca.example.com/acme/directory"
  ca_bundle     = file("${path.module}/ca.pem")
  names         = ["rack-1.example.com"]
}
