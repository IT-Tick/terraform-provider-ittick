// Copyright IT Tick 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"net/http"

	"github.com/IT-Tick/terraform-provider-ittick/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &AppWorkerResource{}
	_ resource.ResourceWithImportState = &AppWorkerResource{}
)

func NewAppWorkerResource() resource.Resource { return &AppWorkerResource{} }

// AppWorkerResource is ittick_app_worker.
type AppWorkerResource struct{ client *client.Client }

type appWorkerModel struct {
	ID      types.String `tfsdk:"id"`
	Domain  types.String `tfsdk:"domain"`
	Name    types.String `tfsdk:"name"`
	Command types.String `tfsdk:"command"`
	Enabled types.Bool   `tfsdk:"enabled"`
	State   types.String `tfsdk:"state"`
}

type workerItem struct {
	Name    string `json:"name"`
	Command string `json:"command"`
	On      bool   `json:"on"`
	State   string `json:"state"`
}

type workerList struct {
	Workers []workerItem `json:"workers"`
}

func (r *AppWorkerResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_app_worker"
}

func (r *AppWorkerResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A worker of a site's app: a process that runs all the time beside the app, in its live deploy " +
			"(the app needs a deploy first). A new command replaces the worker. Import with `<domain>/<name>`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The worker's name.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"domain": schema.StringAttribute{
				MarkdownDescription: "The site's domain.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "1 to 20 small letters, digits or dashes, starting with a letter, like `queue`.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"command": schema.StringAttribute{
				MarkdownDescription: "The start command, one line, run in the app's folder, like `npm run worker`. " +
					"Keep passwords in `ittick_app_variable`, not here.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether it runs. Default `true`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
			"state": schema.StringAttribute{
				MarkdownDescription: "Its state when last read: running, starting, crashed, failed or stopped.",
				Computed:            true,
			},
		},
	}
}

func (r *AppWorkerResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (r *AppWorkerResource) workerPath(m *appWorkerModel, rest ...string) string {
	return client.Path(append([]string{"domains", m.Domain.ValueString(), "app", "workers", m.Name.ValueString()}, rest...)...)
}

func (r *AppWorkerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan appWorkerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.Do(ctx, http.MethodPost, client.Path("domains", plan.Domain.ValueString(), "app", "workers"), nil,
		map[string]any{"name": plan.Name.ValueString(), "command": plan.Command.ValueString()}, nil)
	if err != nil {
		resp.Diagnostics.AddError(errorSummary("add", "the worker"), err.Error())
		return
	}
	if !plan.Enabled.ValueBool() {
		if err := r.client.Do(ctx, http.MethodPost, r.workerPath(&plan, "stop"), nil, nil, nil); err != nil {
			resp.Diagnostics.AddError(errorSummary("stop", "the worker"), err.Error())
			return
		}
	}
	r.readInto(ctx, &plan, resp.State.Set, &resp.Diagnostics)
}

func (r *AppWorkerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state appWorkerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	item, err := r.find(ctx, &state)
	if err != nil {
		resp.Diagnostics.AddError(errorSummary("read", "the workers"), err.Error())
		return
	}
	if item == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	state.fill(item)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *AppWorkerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state appWorkerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !plan.Enabled.Equal(state.Enabled) {
		verb := "stop"
		if plan.Enabled.ValueBool() {
			verb = "start"
		}
		if err := r.client.Do(ctx, http.MethodPost, r.workerPath(&plan, verb), nil, nil, nil); err != nil {
			resp.Diagnostics.AddError(errorSummary(verb, "the worker"), err.Error())
			return
		}
	}
	r.readInto(ctx, &plan, resp.State.Set, &resp.Diagnostics)
}

func (r *AppWorkerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state appWorkerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.Do(ctx, http.MethodDelete, r.workerPath(&state), nil, nil, nil)
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError(errorSummary("remove", "the worker"), err.Error())
	}
}

func (r *AppWorkerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	domain, name, err := splitImportID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Bad import id", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &appWorkerModel{
		ID: types.StringValue(name), Domain: types.StringValue(domain), Name: types.StringValue(name),
		Command: types.StringNull(), Enabled: types.BoolNull(), State: types.StringNull(),
	})...)
}

func (m *appWorkerModel) fill(item *workerItem) {
	m.ID = types.StringValue(item.Name)
	m.Command = types.StringValue(item.Command)
	m.Enabled = types.BoolValue(item.On)
	m.State = types.StringValue(item.State)
}

func (r *AppWorkerResource) find(ctx context.Context, m *appWorkerModel) (*workerItem, error) {
	var list workerList
	if err := r.client.Do(ctx, http.MethodGet, client.Path("domains", m.Domain.ValueString(), "app", "workers"), nil, nil, &list); err != nil {
		return nil, err
	}
	for i := range list.Workers {
		if list.Workers[i].Name == m.Name.ValueString() {
			return &list.Workers[i], nil
		}
	}
	return nil, nil
}

func (r *AppWorkerResource) readInto(ctx context.Context, m *appWorkerModel, setState func(context.Context, any) diagDiags, diags *diagDiags) {
	item, err := r.find(ctx, m)
	if err != nil {
		diags.AddError(errorSummary("read", "the worker"), err.Error())
		return
	}
	if item == nil {
		diags.AddError(errorSummary("read", "the worker"), "The worker isn't in the app's list.")
		return
	}
	m.fill(item)
	diags.Append(setState(ctx, m)...)
}
