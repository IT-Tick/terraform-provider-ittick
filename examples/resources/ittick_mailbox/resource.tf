resource "ittick_mailbox" "sales" {
  domain    = "example.com"
  user      = "sales"
  quota_mb  = 2048
  real_name = "Sales team"
}

output "sales_password" {
  value     = ittick_mailbox.sales.password
  sensitive = true
}
