resource "ittick_scheduled_task" "wp_cron" {
  domain   = "example.com"
  name     = "WordPress cron"
  schedule = "*/15 * * * *"
  command  = "php public_html/wp-cron.php"
}

resource "ittick_scheduled_task" "nightly_report" {
  domain  = "example.com"
  name    = "Nightly report"
  preset  = "daily"
  url     = "https://example.com/cron/report"
  enabled = true
}
