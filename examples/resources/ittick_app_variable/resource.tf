resource "ittick_app_variable" "database_url" {
  domain = "example.com"
  name   = "DATABASE_URL"
  value  = var.database_url
}

variable "database_url" {
  type      = string
  sensitive = true
}
