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
	_ resource.Resource                = &DomainResource{}
	_ resource.ResourceWithImportState = &DomainResource{}
)

func NewDomainResource() resource.Resource { return &DomainResource{} }

// DomainResource is ittick_domain: another domain or a subdomain on a hosting account.
type DomainResource struct{ client *client.Client }

type domainModel struct {
	ID       types.String `tfsdk:"id"`
	Domain   types.String `tfsdk:"domain"`
	Name     types.String `tfsdk:"name"`
	Main     types.Bool   `tfsdk:"main"`
	Website  types.Bool   `tfsdk:"website"`
	SSL      types.Bool   `tfsdk:"ssl"`
	Mail     types.Bool   `tfsdk:"mail"`
	Folder   types.String `tfsdk:"folder"`
	Disabled types.Bool   `tfsdk:"disabled"`
}

type domainItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Main     bool   `json:"main"`
	Website  bool   `json:"website"`
	SSL      bool   `json:"ssl"`
	Mail     bool   `json:"mail"`
	Folder   string `json:"folder"`
	Disabled bool   `json:"disabled"`
}

type domainList struct {
	Domains []domainItem `json:"domains"`
}

func (r *DomainResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domain"
}

func (r *DomainResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	computedBool := func(d string) schema.BoolAttribute {
		return schema.BoolAttribute{MarkdownDescription: d, Computed: true}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Another domain or a subdomain added to a hosting account, with its own website folder. " +
			"Import with `<domain>/<name>`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The added domain's name.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"domain": schema.StringAttribute{
				MarkdownDescription: "The hosting account's domain, like `example.com`.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The new domain or subdomain, like `shop.example.com` or `another-domain.com`.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"main":     computedBool("Whether it is the account's main domain."),
			"website":  computedBool("Whether it serves a website."),
			"ssl":      computedBool("Whether it has HTTPS."),
			"mail":     computedBool("Whether it takes mail."),
			"disabled": computedBool("Whether it is switched off."),
			"folder": schema.StringAttribute{
				MarkdownDescription: "Its website folder on the server.",
				Computed:            true,
			},
		},
	}
}

func (r *DomainResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (r *DomainResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan domainModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.Do(ctx, http.MethodPost, client.Path("domains", plan.Domain.ValueString(), "domains"), nil,
		map[string]any{"name": plan.Name.ValueString()}, nil)
	if err != nil {
		resp.Diagnostics.AddError(errorSummary("add", "the domain"), err.Error())
		return
	}
	item, err := r.find(ctx, plan.Domain.ValueString(), plan.Name.ValueString())
	if err != nil || item == nil {
		msg := "The domain was added but isn't in the account's list yet."
		if err != nil {
			msg = err.Error()
		}
		resp.Diagnostics.AddError(errorSummary("read", "the added domain"), msg)
		return
	}
	plan.fill(item)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *DomainResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state domainModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	item, err := r.find(ctx, state.Domain.ValueString(), state.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(errorSummary("read", "the domains"), err.Error())
		return
	}
	if item == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	state.fill(item)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update is never called: every argument forces a new domain.
func (r *DomainResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan domainModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *DomainResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state domainModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.Do(ctx, http.MethodDelete, client.Path("domains", state.Domain.ValueString(), "domains", state.Name.ValueString()), nil, nil, nil)
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError(errorSummary("delete", "the domain"), err.Error())
	}
}

func (r *DomainResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	domain, name, err := splitImportID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Bad import id", err.Error())
		return
	}
	state := domainModel{Domain: types.StringValue(domain), Name: types.StringValue(name)}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (m *domainModel) fill(item *domainItem) {
	m.ID = types.StringValue(item.Name)
	m.Main = types.BoolValue(item.Main)
	m.Website = types.BoolValue(item.Website)
	m.SSL = types.BoolValue(item.SSL)
	m.Mail = types.BoolValue(item.Mail)
	m.Folder = types.StringValue(item.Folder)
	m.Disabled = types.BoolValue(item.Disabled)
}

func (r *DomainResource) find(ctx context.Context, domain, name string) (*domainItem, error) {
	var list domainList
	if err := r.client.Do(ctx, http.MethodGet, client.Path("domains", domain, "domains"), nil, nil, &list); err != nil {
		return nil, err
	}
	for i := range list.Domains {
		if sameHost(list.Domains[i].Name, name) {
			return &list.Domains[i], nil
		}
	}
	return nil, nil
}
