resource "turingpi_ssh_keys" "example" {
  keys = [
    trimspace(file("${path.module}/id_ed25519.pub")),
  ]
}
