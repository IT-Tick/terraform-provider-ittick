# Terraform and OpenTofu provider for IT Tick

Manage your [IT Tick](https://it-tick.com) hosting as code: DNS records, domains and subdomains, apps with their
settings, variables and workers, databases, mailboxes and scheduled tasks. The provider is a thin client of the
IT Tick REST API (`https://it-tick.com/api/v1`, described at
[openapi.json](https://it-tick.com/api/v1/openapi.json)); it can do what your token can do and nothing more.

```hcl
terraform {
  required_providers {
    ittick = {
      source = "IT-Tick/ittick"
    }
  }
}

provider "ittick" {} # token from ITTICK_TOKEN

resource "ittick_dns_record" "www" {
  domain = "example.com"
  name   = "www"
  type   = "CNAME"
  value  = "example.com."
}
```

## Token

Make a token in the IT Tick dashboard under **AI Connectors** and set it as `ITTICK_TOKEN`.

- Reads (`terraform plan`, data sources) work with any token.
- Changes need a **read and write** token whose parts include what you manage (DNS, Domain, Hosting account,
  Mailboxes) and the "AI does it for you" add-on on your account.
- Deletes (`terraform destroy`, a removed resource, a replacement) need a token made with **Allow unattended
  deletes**. Without it, a delete changes nothing and answers a confirm code instead.

Every change is in your dashboard's action log, and most can be undone there.

## Resources and data sources

| Resource | Import id |
| --- | --- |
| `ittick_dns_record` | `<domain>/<id>` (id from `data.ittick_dns_records`) |
| `ittick_domain` | `<domain>/<name>` |
| `ittick_app` | `<domain>` |
| `ittick_app_variable` | `<domain>/<name>` |
| `ittick_app_worker` | `<domain>/<name>` |
| `ittick_database` | `<domain>/<type>:<name>` |
| `ittick_mailbox` | `<domain>/<user>` |
| `ittick_scheduled_task` | `<domain>/<task_id>` |
| `ittick_operation` | one-offs (deploy, restart, backup...) by their name in openapi.json |

Data sources: `ittick_dns_records`, `ittick_domains`, `ittick_app`, `ittick_databases`, `ittick_scheduled_tasks`,
`ittick_visit_replays`, `ittick_visit_replay`, `ittick_click_map` (these three need visit replays on for the site).

`ittick_operation` runs any one-off of the API by its `operationId` (the same names as the IT Tick MCP tools) when
it is created and when its `input` or `triggers` change, so one-offs work on OpenTofu too.

## Development

```sh
go build ./...
go test ./...
# acceptance tests change a real hosting account: use a throwaway test site only
TF_ACC=1 ITTICK_TOKEN=ittai_... ITTICK_TEST_DOMAIN=test-site.example go test -v ./internal/provider/
```

Docs under `docs/` are generated with `make generate` from the schema and `examples/`.

## License

[MPL-2.0](LICENSE)
