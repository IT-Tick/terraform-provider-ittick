resource "ittick_app_worker" "queue" {
  domain  = "example.com"
  name    = "queue"
  command = "npm run worker"
}
