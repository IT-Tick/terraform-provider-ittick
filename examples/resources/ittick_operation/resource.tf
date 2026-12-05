# Restart the app whenever its config file changes.
resource "ittick_operation" "restart" {
  domain    = "example.com"
  operation = "restart_app"
  triggers = {
    config = filesha256("${path.module}/app.env")
  }
}

# Take a backup before a risky change.
resource "ittick_operation" "backup" {
  domain    = "example.com"
  operation = "take_backup"
}
