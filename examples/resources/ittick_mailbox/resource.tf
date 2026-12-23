resource "ittick_mailbox" "sales" {
  domain    = "example.com"
  user      = "sales"
  quota_mb  = 2048
  real_name = "Sales team"
}

# A mailbox for a new colleague: the made password is temporary, and they choose
# their own at https://panel.it-tick.com/mail-password before mail works.
resource "ittick_mailbox" "new_colleague" {
  domain               = "example.com"
  user                 = "mona"
  quota_mb             = 1024
  real_name            = "Mona"
  must_change_password = true
}

output "sales_password" {
  value     = ittick_mailbox.sales.password
  sensitive = true
}
