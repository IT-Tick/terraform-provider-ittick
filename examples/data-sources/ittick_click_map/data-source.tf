data "ittick_click_map" "offer" {
  domain = "example.com"
  page   = "/offer"
}

output "reached_the_end" {
  value = data.ittick_click_map.offer.pages[0].scrolled_to[3]
}
