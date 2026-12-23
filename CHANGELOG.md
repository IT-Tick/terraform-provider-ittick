## 0.3.0 (December 23, 2026)

FEATURES:

* **resource/ittick_mailbox:** `must_change_password` makes the mailbox's password temporary: its user must choose a
  new one at https://panel.it-tick.com/mail-password before mail apps, webmail and the cloud accept it. `false`
  cancels a pending one. The user's own new password isn't undone on the next apply. New read-only
  `password_change_pending` shows whether the user still has to choose one.

## 0.2.0 (December 9, 2026)

FEATURES:

* **New data sources:** `ittick_visit_replays` (a site's newest recorded visits), `ittick_visit_replay` (what one
  recorded visit did, page by page), `ittick_click_map` (where visitors click and how far they scroll on the most
  clicked pages). They need visit replays on for the site and a token with the Reports part.

## 0.1.0 (December 5, 2026)

FEATURES:

* **New resources:** `ittick_dns_record`, `ittick_domain`, `ittick_app`, `ittick_app_variable`, `ittick_app_worker`,
  `ittick_database`, `ittick_mailbox`, `ittick_scheduled_task`, `ittick_operation`
* **New data sources:** `ittick_dns_records`, `ittick_domains`, `ittick_app`, `ittick_databases`, `ittick_scheduled_tasks`
