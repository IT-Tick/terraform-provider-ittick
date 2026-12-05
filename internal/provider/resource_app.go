// Copyright IT Tick 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/IT-Tick/terraform-provider-ittick/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &AppResource{}
	_ resource.ResourceWithImportState = &AppResource{}
)

func NewAppResource() resource.Resource { return &AppResource{} }

// AppResource is ittick_app: the settings of a site's app (one per site).
type AppResource struct{ client *client.Client }

// appSettings are the string settings of set_app_settings, by attribute name.
var appSettings = map[string]string{
	"type":        "Kind: `node`, `python`, `ruby`, `cmd` (any app that listens on `$PORT`, started by a command), `php` or `static` (a site served by Apache from the live deploy).",
	"startup":     "The start file (node: `app.js`; python: `passenger_wsgi.py`; ruby: `config.ru`), or for cmd the start command, like `npm start`.",
	"version":     "The runtime version, like `24` (node), or for cmd a list like `node@24,python@3.14`. Empty: the default.",
	"source":      "`upload` (deploy copies the upload folder) or `git` (deploy fetches the branch, a tag or a commit).",
	"src":         "The upload folder in the site's home, default `app`, or a built release file there, like `release.tar.gz`.",
	"git":         "The Git repository address (https:// or git@...). A private repo needs the deploy key from `GET /domains/{domain}/app/git`.",
	"branch":      "The branch to deploy, default `main`.",
	"build":       "A build command run after the packages install, like `npm run build`.",
	"mode":        "`sleep` (stops after 5 idle minutes), `always` (always on) or `ws` (always on, for WebSockets).",
	"webroot":     "For a php or static site: the folder in the repository that is served, like `dist`; for an app in a monorepo: the app's folder.",
	"fallback":    "For a php or static site: the page shown for every path with no file, like `/index.html` for a single-page app.",
	"keep":        "Paths kept across deploys, comma-separated, like `.env,storage`. Empty for none.",
	"trigger":     "What a webhook push deploys: `branch`, `tags` or `releases`.",
	"tag_pattern": "With trigger tags or releases: a glob the tag must match, like `v*`.",
	"health_path": "The health check path, like `/healthz`: each deploy goes live only when it answers 2xx.",
	"wildcard":    "`on` sends every other subdomain of the account's domain to this app; `off` by default.",
}

type appModel struct {
	ID             types.String `tfsdk:"id"`
	Domain         types.String `tfsdk:"domain"`
	Enabled        types.Bool   `tfsdk:"enabled"`
	HealthTimeout  types.Int64  `tfsdk:"health_timeout"`
	Type           types.String `tfsdk:"type"`
	Startup        types.String `tfsdk:"startup"`
	Version        types.String `tfsdk:"version"`
	Source         types.String `tfsdk:"source"`
	Src            types.String `tfsdk:"src"`
	Git            types.String `tfsdk:"git"`
	Branch         types.String `tfsdk:"branch"`
	Build          types.String `tfsdk:"build"`
	Mode           types.String `tfsdk:"mode"`
	Webroot        types.String `tfsdk:"webroot"`
	Fallback       types.String `tfsdk:"fallback"`
	Keep           types.String `tfsdk:"keep"`
	Trigger        types.String `tfsdk:"trigger"`
	TagPattern     types.String `tfsdk:"tag_pattern"`
	HealthPath     types.String `tfsdk:"health_path"`
	Wildcard       types.String `tfsdk:"wildcard"`
	RunningVersion types.String `tfsdk:"running_version"`
}

// strings returns the model's string settings by attribute name.
func (m *appModel) strings() map[string]*types.String {
	return map[string]*types.String{
		"type": &m.Type, "startup": &m.Startup, "version": &m.Version, "source": &m.Source, "src": &m.Src, "git": &m.Git,
		"branch": &m.Branch, "build": &m.Build, "mode": &m.Mode, "webroot": &m.Webroot, "fallback": &m.Fallback, "keep": &m.Keep,
		"trigger": &m.Trigger, "tag_pattern": &m.TagPattern, "health_path": &m.HealthPath, "wildcard": &m.Wildcard,
	}
}

// appAnswer is GET /domains/{domain}/app.
type appAnswer struct {
	Domain         string         `json:"domain"`
	On             bool           `json:"on"`
	HealthTimeout  int64          `json:"health_timeout"`
	RunningVersion string         `json:"running_version"`
	Variables      []string       `json:"variables"`
	Settings       map[string]any `json:"-"`
}

func readApp(ctx context.Context, c *client.Client, domain string) (*appAnswer, error) {
	var raw map[string]any
	if err := c.Do(ctx, http.MethodGet, client.Path("domains", domain, "app"), nil, nil, &raw); err != nil {
		return nil, err
	}
	data, _ := json.Marshal(raw)
	var app appAnswer
	if err := json.Unmarshal(data, &app); err != nil {
		return nil, err
	}
	app.Settings = raw
	return &app, nil
}

func (r *AppResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_app"
}

func (r *AppResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := map[string]schema.Attribute{
		"id": schema.StringAttribute{
			MarkdownDescription: "The site's domain.",
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
		"domain": schema.StringAttribute{
			MarkdownDescription: "The site's domain (the hosting account's domain or one added to it).",
			Required:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
		},
		"enabled": schema.BoolAttribute{
			MarkdownDescription: "Whether the app runs. `true` starts it (it needs a deploy first), `false` stops it. " +
				"Destroying the resource stops the app; its settings and deploys stay.",
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		},
		"health_timeout": schema.Int64Attribute{
			MarkdownDescription: "How long the health check waits for a new deploy, 5 to 300 seconds. Default 60.",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
		},
		"running_version": schema.StringAttribute{
			MarkdownDescription: "The runtime version the app runs now.",
			Computed:            true,
		},
	}
	for name, description := range appSettings {
		attrs[name] = schema.StringAttribute{
			MarkdownDescription: description + " Left out: kept as it is on the server.",
			Optional:            true,
			Computed:            true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "The settings of a site's app or deployed site (one per site): kind, runtime, source, build, " +
			"mode, health check and whether it runs. Deploys are one-offs: use `ittick_operation` with `operation = " +
			"\"deploy_app\"`. Import with `<domain>`.",
		Attributes: attrs,
	}
}

func (r *AppResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

// apply sends the settings of plan that differ from state (all set ones
// when state is nil), then starts or stops the app.
func (r *AppResource) apply(ctx context.Context, plan, state *appModel) error {
	body := map[string]any{}
	planStrings := plan.strings()
	var stateStrings map[string]*types.String
	if state != nil {
		stateStrings = state.strings()
	}
	for name, v := range planStrings {
		if !set(*v) {
			continue
		}
		if state != nil && stateStrings[name].Equal(*v) {
			continue
		}
		body[name] = v.ValueString()
	}
	if set(plan.HealthTimeout) && (state == nil || !state.HealthTimeout.Equal(plan.HealthTimeout)) {
		body["health_timeout"] = plan.HealthTimeout.ValueInt64()
	}
	domain := plan.Domain.ValueString()
	if len(body) > 0 {
		if err := r.client.Do(ctx, http.MethodPatch, client.Path("domains", domain, "app"), nil, body, nil); err != nil {
			return err
		}
	}
	if !set(plan.Enabled) {
		return nil
	}
	on := false
	if state != nil && set(state.Enabled) {
		on = state.Enabled.ValueBool()
	} else {
		app, err := readApp(ctx, r.client, domain)
		if err != nil {
			return err
		}
		on = app.On
	}
	switch {
	case plan.Enabled.ValueBool() && !on:
		return r.client.Do(ctx, http.MethodPost, client.Path("domains", domain, "app", "start"), nil, nil, nil)
	case !plan.Enabled.ValueBool() && on:
		return r.client.Do(ctx, http.MethodPost, client.Path("domains", domain, "app", "stop"), nil, nil, nil)
	}
	return nil
}

// fill sets m from the app read now. A setting the server answers in
// another form than it was written (src as a full path) keeps its written form.
func (m *appModel) fill(app *appAnswer) {
	m.ID = types.StringValue(m.Domain.ValueString())
	m.Enabled = types.BoolValue(app.On)
	m.HealthTimeout = types.Int64Value(app.HealthTimeout)
	m.RunningVersion = types.StringValue(app.RunningVersion)
	for name, v := range m.strings() {
		remote := str(app.Settings[name])
		local := *v
		if name == "src" && set(local) && local.ValueString() != "" && strings.HasSuffix(remote, "/"+strings.TrimPrefix(local.ValueString(), "/")) {
			continue
		}
		*v = types.StringValue(remote)
	}
}

func (r *AppResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan appModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.apply(ctx, &plan, nil); err != nil {
		resp.Diagnostics.AddError(errorSummary("set", "the app"), err.Error())
		return
	}
	r.readInto(ctx, &plan, resp.State.Set, &resp.Diagnostics)
}

func (r *AppResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state appModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.readInto(ctx, &state, resp.State.Set, &resp.Diagnostics)
}

func (r *AppResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state appModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.apply(ctx, &plan, &state); err != nil {
		resp.Diagnostics.AddError(errorSummary("change", "the app"), err.Error())
		return
	}
	r.readInto(ctx, &plan, resp.State.Set, &resp.Diagnostics)
}

func (r *AppResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state appModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	app, err := readApp(ctx, r.client, state.Domain.ValueString())
	if err != nil {
		if !client.IsNotFound(err) {
			resp.Diagnostics.AddError(errorSummary("read", "the app"), err.Error())
		}
		return
	}
	if app.On {
		err := r.client.Do(ctx, http.MethodPost, client.Path("domains", state.Domain.ValueString(), "app", "stop"), nil, nil, nil)
		if err != nil {
			resp.Diagnostics.AddError(errorSummary("stop", "the app"), err.Error())
		}
	}
}

func (r *AppResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("domain"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

func (r *AppResource) readInto(ctx context.Context, m *appModel, setState func(context.Context, any) diagDiags, diags *diagDiags) {
	app, err := readApp(ctx, r.client, m.Domain.ValueString())
	if err != nil {
		diags.AddError(errorSummary("read", "the app"), err.Error())
		return
	}
	m.fill(app)
	diags.Append(setState(ctx, m)...)
}
