# Only the fields that are listed are managed.
resource "turingpi_config" "example" {
  config = jsonencode({
    hostname    = "rack-1"
    ntp_servers = ["ntp.example.com"]
  })
}
