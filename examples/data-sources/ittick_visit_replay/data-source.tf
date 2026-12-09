data "ittick_visit_replays" "newest" {
  domain = "example.com"
}

data "ittick_visit_replay" "last" {
  domain = "example.com"
  id     = data.ittick_visit_replays.newest.replays[0].id
}

output "pages_seen" {
  value = [for p in data.ittick_visit_replay.last.pages : "${p.path}: ${p.seconds}s, ${p.clicks} clicks"]
}
