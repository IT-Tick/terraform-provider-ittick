// Copyright IT Tick 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"net/http"
	"net/url"

	"github.com/IT-Tick/terraform-provider-ittick/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Visit replays and the click map: reads of the Reports part, so the token
// needs it. They answer 409 while visit replays are off for the domain.

const replaysNeedOn = " Needs visit replays on for the domain (the dashboard's Visibility report, or the AI tool " +
	"`set_visit_replays`) and a token with the Reports part; while they are off the read fails with a 409."

// ittick_visit_replays

func NewVisitReplaysDataSource() datasource.DataSource { return &VisitReplaysDataSource{} }

type VisitReplaysDataSource struct{ baseDataSource }

type visitReplaysModel struct {
	Domain   types.String            `tfsdk:"domain"`
	Recorded types.Int64             `tfsdk:"recorded_visits_7_days"`
	Replays  []visitReplaysItemModel `tfsdk:"replays"`
	Note     types.String            `tfsdk:"note"`
}

type visitReplaysItemModel struct {
	ID       types.String `tfsdk:"id"`
	WatchURL types.String `tfsdk:"watch_url"`
	At       types.String `tfsdk:"at"`
	Seconds  types.Int64  `tfsdk:"seconds"`
	Pages    types.Int64  `tfsdk:"pages"`
	Screen   types.String `tfsdk:"screen"`
}

type visitReplayList struct {
	Recorded int64 `json:"recorded_visits_7_days"`
	Replays  []struct {
		ID       string `json:"id"`
		WatchURL string `json:"watch_url"`
		At       string `json:"at"`
		Seconds  int64  `json:"seconds"`
		Pages    int64  `json:"pages"`
		Screen   string `json:"screen"`
	} `json:"replays"`
	Note string `json:"note"`
}

func (d *VisitReplaysDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_visit_replays"
}

func (d *VisitReplaysDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The newest recorded visits of a site (up to 10), newest first, each with the `id` that " +
			"`ittick_visit_replay` reads. Every word on a replay is hidden and forms are left out; replays are kept 30 days." +
			replaysNeedOn,
		Attributes: map[string]schema.Attribute{
			"domain":                 domainArg("The site's domain."),
			"recorded_visits_7_days": ci("Visits recorded in the 7 days to now."),
			"replays": list("The replays.", map[string]schema.Attribute{
				"id": cs("The replay's id."), "watch_url": cs("Its page on the IT Tick dashboard, which plays it."),
				"at": cs("When the visit started (ISO 8601)."), "seconds": ci("Its length."), "pages": ci("Pages seen."),
				"screen": cs("`phone`, `tablet`, `laptop`, `desktop` or `unknown`."),
			}),
			"note": cs("A note on the list, such as when the first replays show."),
		},
	}
}

func (d *VisitReplaysDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m visitReplaysModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var l visitReplayList
	if err := d.client.Do(ctx, http.MethodGet, client.Path("domains", m.Domain.ValueString(), "visit-replays"), nil, nil, &l); err != nil {
		resp.Diagnostics.AddError(errorSummary("read", "the visit replays"), err.Error())
		return
	}
	m.Recorded = types.Int64Value(l.Recorded)
	m.Note = types.StringValue(l.Note)
	m.Replays = []visitReplaysItemModel{}
	for _, r := range l.Replays {
		m.Replays = append(m.Replays, visitReplaysItemModel{ID: types.StringValue(r.ID), WatchURL: types.StringValue(r.WatchURL),
			At: types.StringValue(r.At), Seconds: types.Int64Value(r.Seconds), Pages: types.Int64Value(r.Pages), Screen: types.StringValue(r.Screen)})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// ittick_visit_replay

func NewVisitReplayDataSource() datasource.DataSource { return &VisitReplayDataSource{} }

type VisitReplayDataSource struct{ baseDataSource }

type visitReplayModel struct {
	Domain   types.String           `tfsdk:"domain"`
	ID       types.String           `tfsdk:"id"`
	WatchURL types.String           `tfsdk:"watch_url"`
	At       types.String           `tfsdk:"at"`
	Seconds  types.Int64            `tfsdk:"seconds"`
	Screen   types.String           `tfsdk:"screen"`
	Pages    []visitReplayPageModel `tfsdk:"pages"`
}

type visitReplayPageModel struct {
	Path          types.String `tfsdk:"path"`
	Seconds       types.Int64  `tfsdk:"seconds"`
	Clicks        types.Int64  `tfsdk:"clicks"`
	DeepestScroll types.Int64  `tfsdk:"deepest_scroll_percent"`
}

type visitReplay struct {
	WatchURL string `json:"watch_url"`
	At       string `json:"at"`
	Seconds  int64  `json:"seconds"`
	Screen   string `json:"screen"`
	Pages    []struct {
		Path          string `json:"path"`
		Seconds       int64  `json:"seconds"`
		Clicks        int64  `json:"clicks"`
		DeepestScroll int64  `json:"deepest_scroll_percent"`
	} `json:"pages"`
}

func (d *VisitReplayDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_visit_replay"
}

func (d *VisitReplayDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "What one recorded visit did: when it started, its length, screen size and the pages in the " +
			"order seen. A summary only, never the recording itself: watch it at `watch_url`. An id that isn't one of the " +
			"domain's fails with a 404." + replaysNeedOn,
		Attributes: map[string]schema.Attribute{
			"domain":    domainArg("The site's domain."),
			"id":        schema.StringAttribute{MarkdownDescription: "The replay's id, as `ittick_visit_replays` lists it.", Required: true},
			"watch_url": cs("Its page on the IT Tick dashboard, which plays it."), "at": cs("When the visit started (ISO 8601)."),
			"seconds": ci("Its length."), "screen": cs("`phone`, `tablet`, `laptop`, `desktop` or `unknown`."),
			"pages": list("The pages in the order seen.", map[string]schema.Attribute{
				"path": cs("The page's path."), "seconds": ci("Seconds on it."), "clicks": ci("Clicks on it."),
				"deepest_scroll_percent": ci("How far down it was scrolled, in percent of the page."),
			}),
		},
	}
}

func (d *VisitReplayDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m visitReplayModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var r visitReplay
	if err := d.client.Do(ctx, http.MethodGet, client.Path("domains", m.Domain.ValueString(), "visit-replays", m.ID.ValueString()), nil, nil, &r); err != nil {
		resp.Diagnostics.AddError(errorSummary("read", "the visit replay"), err.Error())
		return
	}
	m.WatchURL = types.StringValue(r.WatchURL)
	m.At = types.StringValue(r.At)
	m.Seconds = types.Int64Value(r.Seconds)
	m.Screen = types.StringValue(r.Screen)
	m.Pages = []visitReplayPageModel{}
	for _, p := range r.Pages {
		m.Pages = append(m.Pages, visitReplayPageModel{Path: types.StringValue(p.Path), Seconds: types.Int64Value(p.Seconds),
			Clicks: types.Int64Value(p.Clicks), DeepestScroll: types.Int64Value(p.DeepestScroll)})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// ittick_click_map

func NewClickMapDataSource() datasource.DataSource { return &ClickMapDataSource{} }

type ClickMapDataSource struct{ baseDataSource }

type clickMapModel struct {
	Domain types.String        `tfsdk:"domain"`
	Page   types.String        `tfsdk:"page"`
	From   types.String        `tfsdk:"from"`
	Pages  []clickMapPageModel `tfsdk:"pages"`
	Note   types.String        `tfsdk:"note"`
}

type clickMapPageModel struct {
	Path       types.String    `tfsdk:"path"`
	Visits     types.Int64     `tfsdk:"visits"`
	Clicks     types.Int64     `tfsdk:"clicks"`
	Grid       [][]types.Int64 `tfsdk:"grid"`
	ScrolledTo []types.Int64   `tfsdk:"scrolled_to"`
}

type clickMap struct {
	From  *string `json:"from"`
	Pages []struct {
		Path       string           `json:"path"`
		Visits     int64            `json:"visits"`
		Clicks     int64            `json:"clicks"`
		Grid       [][]int64        `json:"grid_16_rows_by_8_columns"`
		ScrolledTo map[string]int64 `json:"scrolled_to"`
	} `json:"pages"`
	Note string `json:"note"`
}

func (d *ClickMapDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_click_map"
}

func (d *ClickMapDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Where visitors click and how far they scroll on a site's most clicked pages (up to 3, each " +
			"seen in 5 visits or more in the 7 days to now)." + replaysNeedOn,
		Attributes: map[string]schema.Attribute{
			"domain": domainArg("The site's domain."),
			"page": schema.StringAttribute{MarkdownDescription: "One page's path, such as `/offer`; every listed page when left " +
				"out. A page without a click map fails with a 404.", Optional: true},
			"from": cs("The first day counted (null before the first click map)."),
			"pages": list("The pages.", map[string]schema.Attribute{
				"path": cs("The page's path."), "visits": ci("Visits that saw it."), "clicks": ci("Clicks on it."),
				"grid": schema.ListAttribute{MarkdownDescription: "Its clicks on a grid of 16 rows down the page by 8 columns " +
					"across: `grid[0]` is the top row, `grid[0][0]` its left cell.",
					ElementType: types.ListType{ElemType: types.Int64Type}, Computed: true},
				"scrolled_to": schema.ListAttribute{MarkdownDescription: "The visits that scrolled to 25, 50, 75 and 100% of it.",
					ElementType: types.Int64Type, Computed: true},
			}),
			"note": cs("A note on the map, such as when the first one shows."),
		},
	}
}

func (d *ClickMapDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m clickMapModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var query url.Values
	if set(m.Page) {
		query = url.Values{"page": {m.Page.ValueString()}}
	}
	var c clickMap
	if err := d.client.Do(ctx, http.MethodGet, client.Path("domains", m.Domain.ValueString(), "click-map"), query, nil, &c); err != nil {
		resp.Diagnostics.AddError(errorSummary("read", "the click map"), err.Error())
		return
	}
	m.From = nullable(c.From)
	m.Note = types.StringValue(c.Note)
	m.Pages = []clickMapPageModel{}
	for _, p := range c.Pages {
		grid := [][]types.Int64{}
		for _, row := range p.Grid {
			cells := []types.Int64{}
			for _, n := range row {
				cells = append(cells, types.Int64Value(n))
			}
			grid = append(grid, cells)
		}
		scrolled := []types.Int64{}
		for _, pct := range []string{"25%", "50%", "75%", "100%"} {
			scrolled = append(scrolled, types.Int64Value(p.ScrolledTo[pct]))
		}
		m.Pages = append(m.Pages, clickMapPageModel{Path: types.StringValue(p.Path), Visits: types.Int64Value(p.Visits),
			Clicks: types.Int64Value(p.Clicks), Grid: grid, ScrolledTo: scrolled})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
