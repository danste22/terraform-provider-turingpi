data "turingpi_ssh_keys" "example" {}

output "fingerprints" {
  description = "The fingerprints of the keys that may log in."
  value       = data.turingpi_ssh_keys.example.keys[*].fingerprint
}
