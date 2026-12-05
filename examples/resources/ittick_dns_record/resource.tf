resource "ittick_dns_record" "www" {
  domain = "example.com"
  name   = "www"
  type   = "CNAME"
  value  = "example.com."
  ttl    = 3600
}

resource "ittick_dns_record" "google_verification" {
  domain = "example.com"
  name   = "@"
  type   = "TXT"
  value  = "google-site-verification=abc123"
}
