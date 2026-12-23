// Copyright IT Tick 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

var hexID = regexp.MustCompile(`^[0-9a-f]{16}$`)

func TestAccDNSRecord(t *testing.T) {
	cfg := func(value string) string {
		return fmt.Sprintf(`
resource "ittick_dns_record" "t" {
  domain = %q
  name   = "tfacc-txt"
  type   = "TXT"
  value  = %q
  ttl    = 600
}
data "ittick_dns_records" "z" {
  domain     = %q
  depends_on = [ittick_dns_record.t]
}
`, testDomain(), value, testDomain())
	}
	var firstID string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg("terraform acceptance one"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestMatchResourceAttr("ittick_dns_record.t", "id", hexID),
					resource.TestCheckResourceAttr("ittick_dns_record.t", "ttl", "600"),
					resource.TestCheckResourceAttrWith("ittick_dns_record.t", "id", func(v string) error { firstID = v; return nil }),
					resource.TestCheckTypeSetElemNestedAttrs("data.ittick_dns_records.z", "records.*",
						map[string]string{"name": "tfacc-txt", "type": "TXT", "value": "terraform acceptance one"}),
				),
			},
			{
				// A value change is made in place and stores the record's new id.
				Config: cfg("terraform acceptance two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("ittick_dns_record.t", plancheck.ResourceActionUpdate),
				}},
				Check: resource.TestCheckResourceAttrWith("ittick_dns_record.t", "id", func(v string) error {
					if v == firstID || !hexID.MatchString(v) {
						return fmt.Errorf("id %q after the value change, was %q", v, firstID)
					}
					return nil
				}),
			},
			{
				ResourceName:      "ittick_dns_record.t",
				ImportState:       true,
				ImportStateIdFunc: importID("ittick_dns_record.t", "id"),
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccDNSRecordImportNoChange(t *testing.T) {
	// The zone's apex A record exists on every hosting account: import it,
	// then a plan with the same values has nothing to do. Removing it from
	// state (not destroying it) ends the test.
	cfg := fmt.Sprintf(`
data "ittick_dns_records" "z" {
  domain = %q
}
locals {
  apex = one([for r in data.ittick_dns_records.z.records : r if r.name == "@" && r.type == "A"])
}
import {
  to = ittick_dns_record.apex
  id = "%s/${local.apex.id}"
}
resource "ittick_dns_record" "apex" {
  domain = %q
  name   = "@"
  type   = "A"
  value  = local.apex.value
  ttl    = local.apex.ttl
}
`, testDomain(), testDomain(), testDomain())
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("ittick_dns_record.apex", plancheck.ResourceActionNoop),
				}},
			},
			{
				Config:   cfg,
				PlanOnly: true,
			},
			{
				Config: fmt.Sprintf(`
removed {
  from = ittick_dns_record.apex
  lifecycle {
    destroy = false
  }
}
data "ittick_dns_records" "z" {
  domain = %q
}
`, testDomain()),
			},
		},
	})
}

func TestAccDomain(t *testing.T) {
	cfg := fmt.Sprintf(`
resource "ittick_domain" "t" {
  domain = %q
  name   = "tfacc.%s"
}
data "ittick_domains" "all" {
  domain     = %q
  depends_on = [ittick_domain.t]
}
`, testDomain(), testDomain(), testDomain())
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("ittick_domain.t", "id", "tfacc."+testDomain()),
					resource.TestCheckResourceAttr("ittick_domain.t", "main", "false"),
					resource.TestCheckTypeSetElemNestedAttrs("data.ittick_domains.all", "domains.*",
						map[string]string{"name": "tfacc." + testDomain()}),
				),
			},
			{
				ResourceName:      "ittick_domain.t",
				ImportState:       true,
				ImportStateIdFunc: importID("ittick_domain.t", "name"),
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccDatabase(t *testing.T) {
	cfg := fmt.Sprintf(`
resource "ittick_database" "t" {
  domain = %q
  type   = "mysql"
  name   = "tfacc"
}
`, testDomain())
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check:  resource.TestCheckResourceAttr("ittick_database.t", "id", "mysql:tfacc"),
			},
			{
				ResourceName:      "ittick_database.t",
				ImportState:       true,
				ImportStateIdFunc: importID("ittick_database.t", "id"),
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccAppAndVariable(t *testing.T) {
	cfg := func(fallback, value string) string {
		return fmt.Sprintf(`
resource "ittick_app" "t" {
  domain   = %q
  type     = "static"
  source   = "upload"
  src      = "app"
  fallback = %q
  enabled  = false
}
resource "ittick_app_variable" "v" {
  domain = ittick_app.t.domain
  name   = "TFACC_VALUE"
  value  = %q
}
data "ittick_app" "now" {
  domain     = ittick_app.t.domain
  depends_on = [ittick_app_variable.v]
}
`, testDomain(), fallback, value)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg("", "one"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("ittick_app.t", "type", "static"),
					resource.TestCheckResourceAttr("ittick_app.t", "src", "app"),
					resource.TestCheckResourceAttr("ittick_app.t", "enabled", "false"),
					resource.TestCheckTypeSetElemAttr("data.ittick_app.now", "variables.*", "TFACC_VALUE"),
				),
			},
			{
				Config: cfg("/index.html", "two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("ittick_app.t", plancheck.ResourceActionUpdate),
					plancheck.ExpectResourceAction("ittick_app_variable.v", plancheck.ResourceActionUpdate),
				}},
				Check: resource.TestCheckResourceAttr("ittick_app.t", "fallback", "/index.html"),
			},
			{
				// The fallback page goes away again.
				Config: cfg("", "two"),
				Check:  resource.TestCheckResourceAttr("ittick_app.t", "fallback", ""),
			},
			{
				ResourceName:            "ittick_app_variable.v",
				ImportState:             true,
				ImportStateIdFunc:       importID("ittick_app_variable.v", "name"),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"value"},
			},
			{
				ResourceName:            "ittick_app.t",
				ImportState:             true,
				ImportStateId:           testDomain(),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"src"},
			},
		},
	})
}

func TestAccScheduledTask(t *testing.T) {
	cfg := func(name string) string {
		return fmt.Sprintf(`
resource "ittick_scheduled_task" "t" {
  domain          = %q
  name            = %q
  preset          = "daily"
  command         = "true"
  timeout_seconds = 60
  enabled         = false
}
data "ittick_scheduled_tasks" "all" {
  domain     = %q
  depends_on = [ittick_scheduled_task.t]
}
`, testDomain(), name, testDomain())
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg("tfacc one"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("ittick_scheduled_task.t", "task_id"),
					resource.TestMatchResourceAttr("ittick_scheduled_task.t", "schedule", regexp.MustCompile(`^\d+ \d+ \* \* \*$`)),
					resource.TestCheckResourceAttr("ittick_scheduled_task.t", "enabled", "false"),
					resource.TestCheckTypeSetElemNestedAttrs("data.ittick_scheduled_tasks.all", "tasks.*",
						map[string]string{"name": "tfacc one", "command": "true"}),
				),
			},
			{
				Config: cfg("tfacc two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("ittick_scheduled_task.t", plancheck.ResourceActionUpdate),
				}},
				Check: resource.TestCheckResourceAttr("ittick_scheduled_task.t", "name", "tfacc two"),
			},
			{
				ResourceName:            "ittick_scheduled_task.t",
				ImportState:             true,
				ImportStateIdFunc:       importID("ittick_scheduled_task.t", "id"),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"preset"},
			},
		},
	})
}

func TestAccMailbox(t *testing.T) {
	cfg := func(quota int, must bool) string {
		return fmt.Sprintf(`
resource "ittick_mailbox" "t" {
  domain               = %q
  user                 = "tfacc"
  quota_mb             = %d
  real_name            = "Terraform test"
  must_change_password = %t
}
`, testDomain(), quota, must)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg(50, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("ittick_mailbox.t", "address", "tfacc@"+testDomain()),
					resource.TestCheckResourceAttrSet("ittick_mailbox.t", "password"),
					resource.TestCheckResourceAttr("ittick_mailbox.t", "must_change_password", "true"),
					resource.TestCheckResourceAttr("ittick_mailbox.t", "password_change_pending", "true"),
				),
			},
			{
				// The size changes; the pending ask stays.
				Config: cfg(60, true),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("ittick_mailbox.t", plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("ittick_mailbox.t", "quota_mb", "60"),
					resource.TestCheckResourceAttr("ittick_mailbox.t", "password_change_pending", "true"),
				),
			},
			{
				ResourceName:            "ittick_mailbox.t",
				ImportState:             true,
				ImportStateIdFunc:       importID("ittick_mailbox.t", "user"),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
			{
				// false cancels it: the password works again.
				Config: cfg(60, false),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("ittick_mailbox.t", plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("ittick_mailbox.t", "must_change_password", "false"),
					resource.TestCheckResourceAttr("ittick_mailbox.t", "password_change_pending", "false"),
				),
			},
			{
				// And true asks again on the live mailbox.
				Config: cfg(60, true),
				Check:  resource.TestCheckResourceAttr("ittick_mailbox.t", "password_change_pending", "true"),
			},
		},
	})
}

func TestAccOperation(t *testing.T) {
	// check_schedule changes nothing: it explains a schedule.
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "ittick_operation" "t" {
  domain    = %q
  operation = "check_schedule"
  input     = { schedule = "*/15 * * * *" }
}
`, testDomain()),
				Check: resource.TestMatchResourceAttr("ittick_operation.t", "result", regexp.MustCompile(`15`)),
			},
		},
	})
}

func TestAccVisitReplays(t *testing.T) {
	// Reads only. Needs visit replays on for ITTICK_TEST_DOMAIN and a token
	// with the Reports part; a test site has no visits, so the list and the
	// click map are empty and an unknown replay id is a 404.
	cfg := fmt.Sprintf(`
data "ittick_visit_replays" "l" {
  domain = %q
}
data "ittick_click_map" "m" {
  domain = %q
}
`, testDomain(), testDomain())
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.ittick_visit_replays.l", "recorded_visits_7_days"),
					resource.TestCheckResourceAttrSet("data.ittick_visit_replays.l", "replays.#"),
					resource.TestCheckResourceAttrSet("data.ittick_visit_replays.l", "note"),
					resource.TestCheckResourceAttrSet("data.ittick_click_map.m", "pages.#"),
					resource.TestCheckResourceAttrSet("data.ittick_click_map.m", "note"),
				),
			},
			{
				Config: fmt.Sprintf(`
data "ittick_visit_replay" "gone" {
  domain = %q
  id     = "tfacc0000000000"
}
`, testDomain()),
				ExpectError: regexp.MustCompile(`IT Tick API 404: Not found`),
			},
			{
				Config: fmt.Sprintf(`
data "ittick_click_map" "gone" {
  domain = %q
  page   = "/tfacc-no-such-page"
}
`, testDomain()),
				ExpectError: regexp.MustCompile(`IT Tick API 404: Not found`),
			},
		},
	})
}
