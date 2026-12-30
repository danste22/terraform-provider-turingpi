variable "old_password" {
  type        = string
  sensitive   = true
  description = "The password that the board has now."
}

variable "new_password" {
  type        = string
  sensitive   = true
  description = "The password to set, at least 12 characters."
}

resource "turingpi_password" "example" {
  username         = "root"
  current_password = var.old_password
  new_password     = var.new_password
}
