// Copyright IT Tick 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"net/http"

	"github.com/IT-Tick/terraform-provider-ittick/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &MailboxResource{}
	_ resource.ResourceWithImportState = &MailboxResource{}
)

func NewMailboxResource() resource.Resource { return &MailboxResource{} }

// MailboxResource is ittick_mailbox.
type MailboxResource struct{ client *client.Client }

type mailboxModel struct {
	ID       types.String `tfsdk:"id"`
	Domain   types.String `tfsdk:"domain"`
	User     types.String `tfsdk:"user"`
	QuotaMB  types.Int64  `tfsdk:"quota_mb"`
	RealName types.String `tfsdk:"real_name"`
	Password types.String `tfsdk:"password"`
	Address  types.String `tfsdk:"address"`
}

type mailboxItem struct {
	User     string `json:"user"`
	Address  string `json:"address"`
	RealName string `json:"real_name"`
	QuotaMB  int64  `json:"quota_mb"`
}

type mailboxList struct {
	Mailboxes []mailboxItem `json:"mailboxes"`
}

func (r *MailboxResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mailbox"
}

func (r *MailboxResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A mailbox of a domain whose mail IT Tick hosts. Deleting it keeps its mail on the server for " +
			"30 days, so the action can be undone in the dashboard. Import with `<domain>/<user>`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The mailbox's name before the @.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"domain": schema.StringAttribute{
				MarkdownDescription: "The mail domain.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"user": schema.StringAttribute{
				MarkdownDescription: "The name before the @, like `sales`.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"quota_mb": schema.Int64Attribute{
				MarkdownDescription: "The mailbox size in MB (10 up to the account's size).",
				Required:            true,
			},
			"real_name": schema.StringAttribute{
				MarkdownDescription: "The name shown on mail, like `Sales team`.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"password": schema.StringAttribute{
				MarkdownDescription: "12 to 128 characters. Left out: IT Tick makes a strong one and it is kept here " +
					"(sensitive) from the answer, shown only once. A password changed outside Terraform isn't seen.",
				Optional:      true,
				Computed:      true,
				Sensitive:     true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"address": schema.StringAttribute{
				MarkdownDescription: "The full address.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *MailboxResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (r *MailboxResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan mailboxModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := map[string]any{"user": plan.User.ValueString(), "quota_mb": plan.QuotaMB.ValueInt64()}
	if set(plan.RealName) {
		body["real_name"] = plan.RealName.ValueString()
	}
	if set(plan.Password) {
		body["password"] = plan.Password.ValueString()
	}
	var answer struct {
		Password string       `json:"password"`
		After    *mailboxItem `json:"after"`
	}
	err := r.client.Do(ctx, http.MethodPost, client.Path("domains", plan.Domain.ValueString(), "mailboxes"), nil, body, &answer)
	if err != nil {
		resp.Diagnostics.AddError(errorSummary("create", "the mailbox"), err.Error())
		return
	}
	if !set(plan.Password) {
		plan.Password = types.StringValue(answer.Password)
	}
	item, err := r.find(ctx, &plan)
	if err != nil || item == nil {
		msg := "The mailbox was made but isn't in the domain's list yet."
		if err != nil {
			msg = err.Error()
		}
		resp.Diagnostics.AddError(errorSummary("read", "the mailbox"), msg)
		return
	}
	plan.fill(item)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *MailboxResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state mailboxModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	item, err := r.find(ctx, &state)
	if err != nil {
		resp.Diagnostics.AddError(errorSummary("read", "the mailboxes"), err.Error())
		return
	}
	if item == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	state.fill(item)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *MailboxResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state mailboxModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := map[string]any{}
	if !plan.QuotaMB.Equal(state.QuotaMB) {
		body["quota_mb"] = plan.QuotaMB.ValueInt64()
	}
	if set(plan.RealName) && !plan.RealName.Equal(state.RealName) {
		body["real_name"] = plan.RealName.ValueString()
	}
	if set(plan.Password) && !plan.Password.Equal(state.Password) {
		body["password"] = plan.Password.ValueString()
	}
	if len(body) > 0 {
		err := r.client.Do(ctx, http.MethodPatch, client.Path("domains", state.Domain.ValueString(), "mailboxes", state.User.ValueString()), nil, body, nil)
		if err != nil {
			resp.Diagnostics.AddError(errorSummary("change", "the mailbox"), err.Error())
			return
		}
	}
	item, err := r.find(ctx, &plan)
	if err != nil || item == nil {
		msg := "The mailbox isn't in the domain's list."
		if err != nil {
			msg = err.Error()
		}
		resp.Diagnostics.AddError(errorSummary("read", "the mailbox"), msg)
		return
	}
	plan.fill(item)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *MailboxResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state mailboxModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.Do(ctx, http.MethodDelete, client.Path("domains", state.Domain.ValueString(), "mailboxes", state.User.ValueString()), nil, nil, nil)
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError(errorSummary("delete", "the mailbox"), err.Error())
	}
}

func (r *MailboxResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	domain, user, err := splitImportID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Bad import id", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &mailboxModel{
		ID: types.StringValue(user), Domain: types.StringValue(domain), User: types.StringValue(user),
		QuotaMB: types.Int64Null(), RealName: types.StringNull(), Password: types.StringNull(), Address: types.StringNull(),
	})...)
}

func (m *mailboxModel) fill(item *mailboxItem) {
	m.ID = types.StringValue(item.User)
	m.QuotaMB = types.Int64Value(item.QuotaMB)
	m.RealName = types.StringValue(item.RealName)
	m.Address = types.StringValue(item.Address)
}

func (r *MailboxResource) find(ctx context.Context, m *mailboxModel) (*mailboxItem, error) {
	var list mailboxList
	if err := r.client.Do(ctx, http.MethodGet, client.Path("domains", m.Domain.ValueString(), "mailboxes"), nil, nil, &list); err != nil {
		return nil, err
	}
	for i := range list.Mailboxes {
		if list.Mailboxes[i].User == m.User.ValueString() {
			return &list.Mailboxes[i], nil
		}
	}
	return nil, nil
}
