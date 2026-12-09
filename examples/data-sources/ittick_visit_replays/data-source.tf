data "ittick_visit_replays" "newest" {
  domain = "example.com"
}

output "replays_to_watch" {
  value = [for r in data.ittick_visit_replays.newest.replays : r.watch_url]
}
