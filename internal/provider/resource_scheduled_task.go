// Copyright IT Tick 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"net/http"
	"strconv"

	"github.com/IT-Tick/terraform-provider-ittick/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &ScheduledTaskResource{}
	_ resource.ResourceWithImportState = &ScheduledTaskResource{}
)

func NewScheduledTaskResource() resource.Resource { return &ScheduledTaskResource{} }

// ScheduledTaskResource is ittick_scheduled_task.
type ScheduledTaskResource struct{ client *client.Client }

type scheduledTaskModel struct {
	ID             types.String `tfsdk:"id"`
	Domain         types.String `tfsdk:"domain"`
	TaskID         types.Int64  `tfsdk:"task_id"`
	Name           types.String `tfsdk:"name"`
	Schedule       types.String `tfsdk:"schedule"`
	Preset         types.String `tfsdk:"preset"`
	Command        types.String `tfsdk:"command"`
	URL            types.String `tfsdk:"url"`
	TimeoutSeconds types.Int64  `tfsdk:"timeout_seconds"`
	NotifyEmail    types.String `tfsdk:"notify_email"`
	Enabled        types.Bool   `tfsdk:"enabled"`
	ScheduleText   types.String `tfsdk:"schedule_text"`
}

type taskItem struct {
	TaskID         int64   `json:"task_id"`
	Name           string  `json:"name"`
	Schedule       string  `json:"schedule"`
	ScheduleText   string  `json:"schedule_text"`
	Command        *string `json:"command"`
	URL            *string `json:"url"`
	TimeoutSeconds int64   `json:"timeout_seconds"`
	NotifyEmail    *string `json:"notify_email"`
	Enabled        bool    `json:"enabled"`
}

type taskList struct {
	Tasks []taskItem `json:"tasks"`
}

func (r *ScheduledTaskResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_scheduled_task"
}

func (r *ScheduledTaskResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	optString := func(d string) schema.StringAttribute {
		return schema.StringAttribute{MarkdownDescription: d, Optional: true}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "A scheduled task (cron job) of a site: a command or an address opened on a schedule, in Cairo " +
			"time. Give `schedule` or `preset`, and `command` or `url`. Import with `<domain>/<task_id>`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The task's number, as a string.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"task_id": schema.Int64Attribute{
				MarkdownDescription: "The task's number.",
				Computed:            true,
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"domain": schema.StringAttribute{
				MarkdownDescription: "The site's domain.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "A name for the task, up to 80 characters.",
				Required:            true,
			},
			"schedule": schema.StringAttribute{
				MarkdownDescription: "Five cron fields in Cairo time, like `*/15 * * * *`; at most every 5 minutes. " +
					"With `preset`, the schedule IT Tick picked.",
				Optional: true,
				Computed: true,
			},
			"preset": optString("Instead of schedule: `every5`, `every15`, `every30`, `hourly`, `daily`, `weekly` or `monthly`; " +
				"hourly and longer start at a minute of their own."),
			"command": optString("A shell command, one line, run as the site's user in its home folder, like `php public_html/wp-cron.php`."),
			"url":     optString("Instead of command: an http(s) address to open."),
			"timeout_seconds": schema.Int64Attribute{
				MarkdownDescription: "Time limit, 10 to 900 seconds. Default 300.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"notify_email": optString("An address emailed when the task starts failing."),
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "`false` keeps it paused. Default `true`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
			"schedule_text": schema.StringAttribute{
				MarkdownDescription: "The schedule in words.",
				Computed:            true,
			},
		},
	}
}

func (r *ScheduledTaskResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

// body is the task's input from plan; with state, only what changed.
func (m *scheduledTaskModel) body(state *scheduledTaskModel) map[string]any {
	body := map[string]any{}
	putString := func(key string, v, old types.String) {
		if state != nil && v.Equal(old) {
			return
		}
		if set(v) {
			body[key] = v.ValueString()
		}
	}
	putString("name", m.Name, stateOr(state).Name)
	if set(m.Preset) && (state == nil || !m.Preset.Equal(state.Preset)) {
		body["preset"] = m.Preset.ValueString()
	} else if !set(m.Preset) {
		putString("schedule", m.Schedule, stateOr(state).Schedule)
	}
	putString("command", m.Command, stateOr(state).Command)
	putString("url", m.URL, stateOr(state).URL)
	if state != nil && !m.NotifyEmail.Equal(state.NotifyEmail) && !set(m.NotifyEmail) {
		body["notify_email"] = ""
	} else {
		putString("notify_email", m.NotifyEmail, stateOr(state).NotifyEmail)
	}
	if set(m.TimeoutSeconds) && (state == nil || !m.TimeoutSeconds.Equal(state.TimeoutSeconds)) {
		body["timeout_seconds"] = m.TimeoutSeconds.ValueInt64()
	}
	if state == nil || !m.Enabled.Equal(state.Enabled) {
		body["enabled"] = m.Enabled.ValueBool()
	}
	return body
}

func stateOr(state *scheduledTaskModel) *scheduledTaskModel {
	if state == nil {
		return &scheduledTaskModel{}
	}
	return state
}

func (r *ScheduledTaskResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan scheduledTaskModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var answer struct {
		Task *taskItem `json:"task"`
	}
	err := r.client.Do(ctx, http.MethodPost, client.Path("domains", plan.Domain.ValueString(), "scheduled-tasks"), nil, plan.body(nil), &answer)
	if err != nil {
		resp.Diagnostics.AddError(errorSummary("add", "the scheduled task"), err.Error())
		return
	}
	if answer.Task == nil {
		resp.Diagnostics.AddError(errorSummary("add", "the scheduled task"), "The API answered without the task.")
		return
	}
	plan.fill(answer.Task)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ScheduledTaskResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state scheduledTaskModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var list taskList
	if err := r.client.Do(ctx, http.MethodGet, client.Path("domains", state.Domain.ValueString(), "scheduled-tasks"), nil, nil, &list); err != nil {
		resp.Diagnostics.AddError(errorSummary("read", "the scheduled tasks"), err.Error())
		return
	}
	for i := range list.Tasks {
		if strconv.FormatInt(list.Tasks[i].TaskID, 10) == state.ID.ValueString() {
			state.fill(&list.Tasks[i])
			resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
			return
		}
	}
	resp.State.RemoveResource(ctx)
}

func (r *ScheduledTaskResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state scheduledTaskModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.ID, plan.TaskID = state.ID, state.TaskID
	var answer struct {
		Task *taskItem `json:"task"`
	}
	if body := plan.body(&state); len(body) > 0 {
		err := r.client.Do(ctx, http.MethodPatch, client.Path("domains", state.Domain.ValueString(), "scheduled-tasks", state.ID.ValueString()), nil, body, &answer)
		if err != nil {
			resp.Diagnostics.AddError(errorSummary("change", "the scheduled task"), err.Error())
			return
		}
	}
	if answer.Task == nil {
		var list taskList
		if err := r.client.Do(ctx, http.MethodGet, client.Path("domains", state.Domain.ValueString(), "scheduled-tasks"), nil, nil, &list); err != nil {
			resp.Diagnostics.AddError(errorSummary("read", "the scheduled tasks"), err.Error())
			return
		}
		for i := range list.Tasks {
			if list.Tasks[i].TaskID == state.TaskID.ValueInt64() {
				answer.Task = &list.Tasks[i]
			}
		}
	}
	if answer.Task != nil {
		plan.fill(answer.Task)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ScheduledTaskResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state scheduledTaskModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.Do(ctx, http.MethodDelete, client.Path("domains", state.Domain.ValueString(), "scheduled-tasks", state.ID.ValueString()), nil, nil, nil)
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError(errorSummary("delete", "the scheduled task"), err.Error())
	}
}

func (r *ScheduledTaskResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	domain, id, err := splitImportID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Bad import id", err.Error())
		return
	}
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Bad import id", "The task id is a number: <domain>/<task_id>.")
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &scheduledTaskModel{
		ID: types.StringValue(id), TaskID: types.Int64Value(n), Domain: types.StringValue(domain), Name: types.StringNull(),
		Schedule: types.StringNull(), Preset: types.StringNull(), Command: types.StringNull(), URL: types.StringNull(),
		TimeoutSeconds: types.Int64Null(), NotifyEmail: types.StringNull(), Enabled: types.BoolNull(), ScheduleText: types.StringNull(),
	})...)
}

// fill sets m from the task as the API answers it. The preset isn't
// answered, so it stays as configured.
func (m *scheduledTaskModel) fill(t *taskItem) {
	m.ID = types.StringValue(strconv.FormatInt(t.TaskID, 10))
	m.TaskID = types.Int64Value(t.TaskID)
	m.Name = types.StringValue(t.Name)
	m.Schedule = types.StringValue(t.Schedule)
	m.ScheduleText = types.StringValue(t.ScheduleText)
	m.Command = nullable(t.Command)
	m.URL = nullable(t.URL)
	m.NotifyEmail = nullable(t.NotifyEmail)
	m.TimeoutSeconds = types.Int64Value(t.TimeoutSeconds)
	m.Enabled = types.BoolValue(t.Enabled)
}

func nullable(s *string) types.String {
	if s == nil || *s == "" {
		return types.StringNull()
	}
	return types.StringValue(*s)
}
