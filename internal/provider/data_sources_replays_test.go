// Copyright IT Tick 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The replay data sources against a local server answering in the live API's
// shapes (it-tick.com 2c6aef5), so a filled list, replay and click map are
// read without a site that has visits.
func replayServer(t *testing.T) *httptest.Server {
	grid := "["
	for row := 0; row < 16; row++ {
		if row > 0 {
			grid += ","
		}
		if row == 5 {
			grid += "[0,0,3,1,4,2,0,0]"
		} else {
			grid += "[0,0,0,0,0,0,0,0]"
		}
	}
	grid += "]"
	answers := map[string]string{
		"/domains/example.com/visit-replays": `{"domain":"example.com","recorded_visits_7_days":12,"replays":[` +
			`{"id":"a1b2c3d4e5f6a7b8","watch_url":"https://it-tick.com/dashboard/reports/7/visibility/replays/a1b2c3d4e5f6a7b8",` +
			`"at":"2026-12-08T10:15:00+02:00","seconds":95,"pages":3,"screen":"phone"}],` +
			`"note":"Every word on a replay is hidden and forms are left out."}`,
		"/domains/example.com/visit-replays/a1b2c3d4e5f6a7b8": `{"domain":"example.com","id":"a1b2c3d4e5f6a7b8",` +
			`"watch_url":"https://it-tick.com/dashboard/reports/7/visibility/replays/a1b2c3d4e5f6a7b8",` +
			`"at":"2026-12-08T10:15:00+02:00","seconds":95,"screen":"phone","pages":[` +
			`{"path":"/","seconds":40,"clicks":2,"deepest_scroll_percent":54},` +
			`{"path":"/offer","seconds":55,"clicks":5,"deepest_scroll_percent":100}]}`,
		"/domains/example.com/click-map": `{"domain":"example.com","from":"2026-12-02","pages":[{"path":"/offer","visits":5,` +
			`"clicks":10,"grid_16_rows_by_8_columns":` + grid + `,"scrolled_to":{"25%":4,"50%":3,"75%":1,"100%":0}}],` +
			`"note":"Clicks are counted on a grid of 16 rows down the page by 8 across."}`,
		"/domains/off.example/visit-replays":      `{"error":{"status":409,"message":"Visit replays are off for off.example: set_visit_replays turns them on."}}`,
		"/domains/example.com/visit-replays/nope": `{"error":{"status":404,"message":"Not found: example.com has no replay with that id."}}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("%s %s: a data source only reads", r.Method, r.URL.Path)
		}
		if r.URL.Path == "/domains/example.com/click-map" && r.URL.Query().Get("page") != "/offer" {
			t.Errorf("click-map without page=/offer: %q", r.URL.RawQuery)
		}
		body, ok := answers[r.URL.Path]
		w.Header().Set("Content-Type", "application/json")
		switch {
		case !ok:
			w.WriteHeader(http.StatusNotFound)
			body = `{"error":{"status":404,"message":"no route"}}`
		case regexp.MustCompile(`"status":409`).MatchString(body):
			w.WriteHeader(http.StatusConflict)
		case regexp.MustCompile(`"status":404`).MatchString(body):
			w.WriteHeader(http.StatusNotFound)
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func replayProvider(url string) string {
	return fmt.Sprintf(`
provider "ittick" {
  token    = "ittai_test"
  endpoint = %q
}
`, url)
}

func TestUnitReplayDataSources(t *testing.T) {
	srv := replayServer(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: replayProvider(srv.URL) + `
data "ittick_visit_replays" "l" {
  domain = "example.com"
}
data "ittick_visit_replay" "r" {
  domain = "example.com"
  id     = data.ittick_visit_replays.l.replays[0].id
}
data "ittick_click_map" "m" {
  domain = "example.com"
  page   = "/offer"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.ittick_visit_replays.l", "recorded_visits_7_days", "12"),
					resource.TestCheckResourceAttr("data.ittick_visit_replays.l", "replays.#", "1"),
					resource.TestCheckResourceAttr("data.ittick_visit_replays.l", "replays.0.pages", "3"),
					resource.TestCheckResourceAttr("data.ittick_visit_replays.l", "replays.0.screen", "phone"),
					resource.TestCheckResourceAttr("data.ittick_visit_replay.r", "seconds", "95"),
					resource.TestCheckResourceAttr("data.ittick_visit_replay.r", "pages.#", "2"),
					resource.TestCheckResourceAttr("data.ittick_visit_replay.r", "pages.1.path", "/offer"),
					resource.TestCheckResourceAttr("data.ittick_visit_replay.r", "pages.1.deepest_scroll_percent", "100"),
					resource.TestCheckResourceAttr("data.ittick_click_map.m", "from", "2026-12-02"),
					resource.TestCheckResourceAttr("data.ittick_click_map.m", "pages.0.grid.#", "16"),
					resource.TestCheckResourceAttr("data.ittick_click_map.m", "pages.0.grid.5.#", "8"),
					resource.TestCheckResourceAttr("data.ittick_click_map.m", "pages.0.grid.5.4", "4"),
					resource.TestCheckResourceAttr("data.ittick_click_map.m", "pages.0.scrolled_to.#", "4"),
					resource.TestCheckResourceAttr("data.ittick_click_map.m", "pages.0.scrolled_to.0", "4"),
					resource.TestCheckResourceAttr("data.ittick_click_map.m", "pages.0.scrolled_to.3", "0"),
				),
			},
			{
				Config: replayProvider(srv.URL) + `
data "ittick_visit_replays" "off" {
  domain = "off.example"
}
`,
				ExpectError: regexp.MustCompile(`IT Tick API 409: Visit replays are off`),
			},
			{
				Config: replayProvider(srv.URL) + `
data "ittick_visit_replay" "gone" {
  domain = "example.com"
  id     = "nope"
}
`,
				ExpectError: regexp.MustCompile(`IT Tick API 404`),
			},
		},
	})
}
