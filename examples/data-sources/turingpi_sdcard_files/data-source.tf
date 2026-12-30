data "turingpi_sdcard_files" "example" {}

output "images" {
  description = "The files that turingpi_flash can write."
  value       = [for file in data.turingpi_sdcard_files.example.files : file if file.flashable]
}
