// Copyright IT Tick 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// A fake mail server in the live API's shapes (it-tick.com 078578a): one mailbox list, POST and PATCH answer
// at once. It records each write body so the test sees what the provider sent.
type fakeMail struct {
	mu     sync.Mutex
	boxes  map[string]map[string]any
	writes []map[string]any
}

func (f *fakeMail) server(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		var body map[string]any
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&body)
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/domains/example.com/mailboxes":
			list := []map[string]any{}
			for _, b := range f.boxes {
				list = append(list, b)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"mailboxes": list, "aliases": []any{}})
		case r.Method == http.MethodPost && r.URL.Path == "/domains/example.com/mailboxes":
			f.writes = append(f.writes, body)
			user, _ := body["user"].(string)
			must, _ := body["must_change_password"].(bool)
			f.boxes[user] = map[string]any{"user": user, "address": user + "@example.com", "real_name": "",
				"quota_mb": body["quota_mb"], "must_change_password": must}
			_ = json.NewEncoder(w).Encode(map[string]any{"password": "made-for-this-test-123", "after": f.boxes[user]})
		case r.Method == http.MethodPatch && r.URL.Path == "/domains/example.com/mailboxes/sales":
			f.writes = append(f.writes, body)
			for k, v := range body {
				if k != "password" {
					f.boxes["sales"][k] = v
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"after": f.boxes["sales"]})
		case r.Method == http.MethodDelete && r.URL.Path == "/domains/example.com/mailboxes/sales":
			delete(f.boxes, "sales")
			_, _ = w.Write([]byte(`{}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"status":404,"message":"no route"}}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func (f *fakeMail) last() map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.writes) == 0 {
		return nil
	}
	return f.writes[len(f.writes)-1]
}

func (f *fakeMail) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.writes)
}

// A user who sets their own password ends the ask on the server; the same configuration must not ask again.
func TestMailboxMustChangePasswordNotReasked(t *testing.T) {
	f := &fakeMail{boxes: map[string]map[string]any{}}
	srv := f.server(t)
	cfg := func(must bool) string {
		return replayProvider(srv.URL) + fmt.Sprintf(`
resource "ittick_mailbox" "t" {
  domain               = "example.com"
  user                 = "sales"
  quota_mb             = 100
  must_change_password = %t
}
`, must)
	}
	writesBefore := 0
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg(true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("ittick_mailbox.t", "password_change_pending", "true"),
					func(_ *terraform.State) error {
						if f.last()["must_change_password"] != true {
							return fmt.Errorf("create sent %v", f.last())
						}
						return nil
					},
				),
			},
			{
				// The user set a new password at the password page.
				PreConfig: func() {
					f.mu.Lock()
					f.boxes["sales"]["must_change_password"] = false
					f.mu.Unlock()
					writesBefore = f.count()
				},
				Config: cfg(true),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("ittick_mailbox.t", "must_change_password", "true"),
					resource.TestCheckResourceAttr("ittick_mailbox.t", "password_change_pending", "false"),
					func(_ *terraform.State) error {
						if f.count() != writesBefore {
							return fmt.Errorf("a write was sent: %v", f.last())
						}
						return nil
					},
				),
			},
			{
				Config: cfg(false),
				Check: func(_ *terraform.State) error {
					if v, ok := f.last()["must_change_password"]; !ok || v != false {
						return fmt.Errorf("change sent %v", f.last())
					}
					return nil
				},
			},
		},
	})
}
