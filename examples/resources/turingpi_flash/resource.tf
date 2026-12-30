resource "turingpi_flash" "example" {
  node         = 1
  firmware_url = "https://images.example.com/node.img"
  sha256       = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

  timeouts {
    create = "45m"
  }

  lifecycle {
    prevent_destroy = true # another image or node would replace this
  }
}

# Writing an image leaves the node off. This switches it on afterwards.
resource "turingpi_power" "flashed" {
  node       = turingpi_flash.example.node
  state      = "on"
  depends_on = [turingpi_flash.example]
}
