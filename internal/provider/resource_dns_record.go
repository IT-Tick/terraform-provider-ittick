// Copyright IT Tick 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"net/http"

	"github.com/IT-Tick/terraform-provider-ittick/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &DNSRecordResource{}
	_ resource.ResourceWithImportState = &DNSRecordResource{}
)

func NewDNSRecordResource() resource.Resource { return &DNSRecordResource{} }

// DNSRecordResource is ittick_dns_record.
type DNSRecordResource struct{ client *client.Client }

type dnsRecordModel struct {
	ID     types.String `tfsdk:"id"`
	Domain types.String `tfsdk:"domain"`
	Name   types.String `tfsdk:"name"`
	Type   types.String `tfsdk:"type"`
	Value  types.String `tfsdk:"value"`
	TTL    types.Int64  `tfsdk:"ttl"`
}

type dnsRecord struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	TTL      int64  `json:"ttl"`
	Value    string `json:"value"`
	Editable bool   `json:"editable"`
}

type dnsZone struct {
	Domain  string      `json:"domain"`
	Records []dnsRecord `json:"records"`
}

type dnsChange struct {
	ID    string     `json:"id"`
	After *dnsRecord `json:"after"`
}

func (r *DNSRecordResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_dns_record"
}

func (r *DNSRecordResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A DNS record in the zone of a domain whose DNS IT Tick serves. A value or TTL change is made in " +
			"place (the record gets a new `id`); a name or type change replaces the record. Import with `<domain>/<id>`, " +
			"the id from the `ittick_dns_records` data source or `GET /domains/{domain}/dns-records`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The record's id: 16 hex characters from its name, type and value.",
				Computed:            true,
			},
			"domain": schema.StringAttribute{
				MarkdownDescription: "The domain whose zone holds the record, like `example.com`.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The name in the zone: `www`, `_dmarc`, `@` for the domain itself.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"type": schema.StringAttribute{
				MarkdownDescription: "A, AAAA, CNAME, MX, TXT, SRV or CAA.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"value": schema.StringAttribute{
				MarkdownDescription: "The value: `192.0.2.1`, `10 mail.example.com`, a full host name for CNAME, the text of a TXT record.",
				Required:            true,
			},
			"ttl": schema.Int64Attribute{
				MarkdownDescription: "Seconds, 300 to 86400. Default 3600.",
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(3600),
			},
		},
	}
}

func (r *DNSRecordResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (r *DNSRecordResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan dnsRecordModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := map[string]any{"name": plan.Name.ValueString(), "type": plan.Type.ValueString(),
		"value": plan.Value.ValueString(), "ttl": plan.TTL.ValueInt64()}
	var answer dnsChange
	err := r.client.Do(ctx, http.MethodPost, client.Path("domains", plan.Domain.ValueString(), "dns-records"), nil, body, &answer)
	if err != nil {
		resp.Diagnostics.AddError(errorSummary("add", "the DNS record"), err.Error())
		return
	}
	if answer.ID == "" {
		resp.Diagnostics.AddError(errorSummary("add", "the DNS record"), "The API answered without the record's id.")
		return
	}
	plan.ID = types.StringValue(answer.ID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *DNSRecordResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state dnsRecordModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	record, err := r.find(ctx, state.Domain.ValueString(), state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(errorSummary("read", "the DNS zone"), err.Error())
		return
	}
	if record == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	state.Name = keepLocal(state.Name, record.Name, sameHost)
	state.Type = keepLocal(state.Type, record.Type, sameHost)
	state.Value = keepLocal(state.Value, record.Value, sameHost)
	state.TTL = types.Int64Value(record.TTL)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *DNSRecordResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state dnsRecordModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := map[string]any{"ttl": plan.TTL.ValueInt64()}
	if !sameHost(plan.Value.ValueString(), state.Value.ValueString()) {
		body["new_value"] = plan.Value.ValueString()
	}
	var answer dnsChange
	err := r.client.Do(ctx, http.MethodPatch, client.Path("domains", state.Domain.ValueString(), "dns-records", state.ID.ValueString()), nil, body, &answer)
	if err != nil {
		resp.Diagnostics.AddError(errorSummary("change", "the DNS record"), err.Error())
		return
	}
	plan.ID = state.ID
	if answer.ID != "" {
		plan.ID = types.StringValue(answer.ID)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *DNSRecordResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state dnsRecordModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.Do(ctx, http.MethodDelete, client.Path("domains", state.Domain.ValueString(), "dns-records", state.ID.ValueString()), nil, nil, nil)
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError(errorSummary("delete", "the DNS record"), err.Error())
	}
}

func (r *DNSRecordResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	domain, id, err := splitImportID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Bad import id", err.Error())
		return
	}
	record, err := r.find(ctx, domain, id)
	if err != nil {
		resp.Diagnostics.AddError(errorSummary("read", "the DNS zone"), err.Error())
		return
	}
	if record == nil {
		resp.Diagnostics.AddError("No such DNS record", "No record with id "+id+" in the zone of "+domain+".")
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &dnsRecordModel{
		ID: types.StringValue(record.ID), Domain: types.StringValue(domain), Name: types.StringValue(record.Name),
		Type: types.StringValue(record.Type), Value: types.StringValue(record.Value), TTL: types.Int64Value(record.TTL),
	})...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), record.ID)...)
}

// find reads the zone and returns the record with id, or nil.
func (r *DNSRecordResource) find(ctx context.Context, domain, id string) (*dnsRecord, error) {
	var zone dnsZone
	if err := r.client.Do(ctx, http.MethodGet, client.Path("domains", domain, "dns-records"), nil, nil, &zone); err != nil {
		return nil, err
	}
	for i := range zone.Records {
		if zone.Records[i].ID == id {
			return &zone.Records[i], nil
		}
	}
	return nil, nil
}
