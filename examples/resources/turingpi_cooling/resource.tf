data "turingpi_cooling" "fans" {}

# Hold every fan at half its speed.
resource "turingpi_cooling" "example" {
  for_each = { for fan in data.turingpi_cooling.fans.devices : fan.device => fan }

  device = each.key
  speed  = floor(each.value.max_speed / 2)
}
