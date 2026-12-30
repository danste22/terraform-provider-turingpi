resource "turingpi_firmware_sources" "example" {
  sources = [
    {
      id       = "mirror"
      kind     = "http"
      label    = "Our mirror"
      location = "https://mirror.example.com/turingpi"
    },
  ]
}
