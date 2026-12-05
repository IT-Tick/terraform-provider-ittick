data "ittick_app" "site" {
  domain = "example.com"
}

output "app_variables" {
  value = data.ittick_app.site.variables
}
