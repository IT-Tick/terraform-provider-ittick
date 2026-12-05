// Copyright IT Tick 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"net/http"
	"strconv"

	"github.com/IT-Tick/terraform-provider-ittick/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Every data source here is a read: free with any token.

func domainArg(d string) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: d, Required: true}
}

func cs(d string) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: d, Computed: true}
}
func ci(d string) schema.Int64Attribute {
	return schema.Int64Attribute{MarkdownDescription: d, Computed: true}
}
func cb(d string) schema.BoolAttribute {
	return schema.BoolAttribute{MarkdownDescription: d, Computed: true}
}
func list(d string, attrs map[string]schema.Attribute) schema.ListNestedAttribute {
	return schema.ListNestedAttribute{MarkdownDescription: d, Computed: true,
		NestedObject: schema.NestedAttributeObject{Attributes: attrs}}
}

type baseDataSource struct{ client *client.Client }

func (d *baseDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

// ittick_dns_records

func NewDNSRecordsDataSource() datasource.DataSource { return &DNSRecordsDataSource{} }

type DNSRecordsDataSource struct{ baseDataSource }

type dnsRecordsModel struct {
	Domain  types.String          `tfsdk:"domain"`
	Records []dnsRecordsItemModel `tfsdk:"records"`
}

type dnsRecordsItemModel struct {
	ID       types.String `tfsdk:"id"`
	Name     types.String `tfsdk:"name"`
	Type     types.String `tfsdk:"type"`
	Value    types.String `tfsdk:"value"`
	TTL      types.Int64  `tfsdk:"ttl"`
	Editable types.Bool   `tfsdk:"editable"`
}

func (d *DNSRecordsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_dns_records"
}

func (d *DNSRecordsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The records of a domain's DNS zone, each with the `id` that `ittick_dns_record` imports.",
		Attributes: map[string]schema.Attribute{
			"domain": domainArg("The domain."),
			"records": list("The zone's records.", map[string]schema.Attribute{
				"id": cs("The record's id."), "name": cs("Its name."), "type": cs("Its type."), "value": cs("Its value."),
				"ttl": ci("Seconds."), "editable": cb("Whether it can be changed (NS and SOA can't)."),
			}),
		},
	}
}

func (d *DNSRecordsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m dnsRecordsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var zone dnsZone
	if err := d.client.Do(ctx, http.MethodGet, client.Path("domains", m.Domain.ValueString(), "dns-records"), nil, nil, &zone); err != nil {
		resp.Diagnostics.AddError(errorSummary("read", "the DNS zone"), err.Error())
		return
	}
	m.Records = []dnsRecordsItemModel{}
	for _, r := range zone.Records {
		m.Records = append(m.Records, dnsRecordsItemModel{ID: types.StringValue(r.ID), Name: types.StringValue(r.Name),
			Type: types.StringValue(r.Type), Value: types.StringValue(r.Value), TTL: types.Int64Value(r.TTL), Editable: types.BoolValue(r.Editable)})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// ittick_domains

func NewDomainsDataSource() datasource.DataSource { return &DomainsDataSource{} }

type DomainsDataSource struct{ baseDataSource }

type domainsModel struct {
	Domain  types.String       `tfsdk:"domain"`
	Domains []domainsItemModel `tfsdk:"domains"`
}

type domainsItemModel struct {
	Name     types.String `tfsdk:"name"`
	Main     types.Bool   `tfsdk:"main"`
	Website  types.Bool   `tfsdk:"website"`
	SSL      types.Bool   `tfsdk:"ssl"`
	Mail     types.Bool   `tfsdk:"mail"`
	Folder   types.String `tfsdk:"folder"`
	Disabled types.Bool   `tfsdk:"disabled"`
}

func (d *DomainsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domains"
}

func (d *DomainsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The domains and subdomains of a hosting account.",
		Attributes: map[string]schema.Attribute{
			"domain": domainArg("The hosting account's domain."),
			"domains": list("Its domains.", map[string]schema.Attribute{
				"name": cs("The domain."), "main": cb("The account's main domain."), "website": cb("Serves a website."),
				"ssl": cb("Has HTTPS."), "mail": cb("Takes mail."), "folder": cs("Website folder."), "disabled": cb("Switched off."),
			}),
		},
	}
}

func (d *DomainsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m domainsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var l domainList
	if err := d.client.Do(ctx, http.MethodGet, client.Path("domains", m.Domain.ValueString(), "domains"), nil, nil, &l); err != nil {
		resp.Diagnostics.AddError(errorSummary("read", "the domains"), err.Error())
		return
	}
	m.Domains = []domainsItemModel{}
	for _, x := range l.Domains {
		m.Domains = append(m.Domains, domainsItemModel{Name: types.StringValue(x.Name), Main: types.BoolValue(x.Main),
			Website: types.BoolValue(x.Website), SSL: types.BoolValue(x.SSL), Mail: types.BoolValue(x.Mail),
			Folder: types.StringValue(x.Folder), Disabled: types.BoolValue(x.Disabled)})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// ittick_databases

func NewDatabasesDataSource() datasource.DataSource { return &DatabasesDataSource{} }

type DatabasesDataSource struct{ baseDataSource }

type databasesModel struct {
	Domain    types.String         `tfsdk:"domain"`
	Databases []databasesItemModel `tfsdk:"databases"`
}

type databasesItemModel struct {
	ID   types.String `tfsdk:"id"`
	Type types.String `tfsdk:"type"`
	Name types.String `tfsdk:"name"`
}

func (d *DatabasesDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_databases"
}

func (d *DatabasesDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The MySQL and PostgreSQL databases of a hosting account.",
		Attributes: map[string]schema.Attribute{
			"domain": domainArg("The hosting account's domain."),
			"databases": list("Its databases.", map[string]schema.Attribute{
				"id": cs("`<type>:<name>`."), "type": cs("`mysql` or `postgres`."), "name": cs("The name."),
			}),
		},
	}
}

func (d *DatabasesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m databasesModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var l databaseList
	if err := d.client.Do(ctx, http.MethodGet, client.Path("domains", m.Domain.ValueString(), "databases"), nil, nil, &l); err != nil {
		resp.Diagnostics.AddError(errorSummary("read", "the databases"), err.Error())
		return
	}
	m.Databases = []databasesItemModel{}
	for _, x := range l.Databases {
		m.Databases = append(m.Databases, databasesItemModel{ID: types.StringValue(x.ID), Type: types.StringValue(x.Type), Name: types.StringValue(x.Name)})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// ittick_app

func NewAppDataSource() datasource.DataSource { return &AppDataSource{} }

type AppDataSource struct{ baseDataSource }

type appDataModel struct {
	Domain         types.String   `tfsdk:"domain"`
	On             types.Bool     `tfsdk:"on"`
	Type           types.String   `tfsdk:"type"`
	Mode           types.String   `tfsdk:"mode"`
	Source         types.String   `tfsdk:"source"`
	Git            types.String   `tfsdk:"git"`
	Branch         types.String   `tfsdk:"branch"`
	Version        types.String   `tfsdk:"version"`
	RunningVersion types.String   `tfsdk:"running_version"`
	Variables      []types.String `tfsdk:"variables"`
}

func (d *AppDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_app"
}

func (d *AppDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A site's app as it is now: kind, mode, source, versions and its variables' names (never values).",
		Attributes: map[string]schema.Attribute{
			"domain": domainArg("The site's domain."),
			"on":     cb("Whether it runs."), "type": cs("Its kind."), "mode": cs("sleep, always or ws."),
			"source": cs("upload or git."), "git": cs("The repository."), "branch": cs("The branch."),
			"version": cs("The runtime version set."), "running_version": cs("The runtime version running."),
			"variables": schema.ListAttribute{MarkdownDescription: "Its variables' names.", ElementType: types.StringType, Computed: true},
		},
	}
}

func (d *AppDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m appDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	app, err := readApp(ctx, d.client, m.Domain.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(errorSummary("read", "the app"), err.Error())
		return
	}
	m.On = types.BoolValue(app.On)
	m.Type = types.StringValue(str(app.Settings["type"]))
	m.Mode = types.StringValue(str(app.Settings["mode"]))
	m.Source = types.StringValue(str(app.Settings["source"]))
	m.Git = types.StringValue(str(app.Settings["git"]))
	m.Branch = types.StringValue(str(app.Settings["branch"]))
	m.Version = types.StringValue(str(app.Settings["version"]))
	m.RunningVersion = types.StringValue(app.RunningVersion)
	m.Variables = []types.String{}
	for _, v := range app.Variables {
		m.Variables = append(m.Variables, types.StringValue(v))
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// ittick_scheduled_tasks

func NewScheduledTasksDataSource() datasource.DataSource { return &ScheduledTasksDataSource{} }

type ScheduledTasksDataSource struct{ baseDataSource }

type scheduledTasksModel struct {
	Domain types.String    `tfsdk:"domain"`
	Tasks  []taskItemModel `tfsdk:"tasks"`
}

type taskItemModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	Schedule     types.String `tfsdk:"schedule"`
	ScheduleText types.String `tfsdk:"schedule_text"`
	Command      types.String `tfsdk:"command"`
	URL          types.String `tfsdk:"url"`
	Enabled      types.Bool   `tfsdk:"enabled"`
}

func (d *ScheduledTasksDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_scheduled_tasks"
}

func (d *ScheduledTasksDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A site's scheduled tasks.",
		Attributes: map[string]schema.Attribute{
			"domain": domainArg("The site's domain."),
			"tasks": list("Its tasks.", map[string]schema.Attribute{
				"id": cs("The task's number."), "name": cs("Its name."), "schedule": cs("Cron fields, Cairo time."),
				"schedule_text": cs("The schedule in words."), "command": cs("The command."), "url": cs("The address."),
				"enabled": cb("Whether it runs."),
			}),
		},
	}
}

func (d *ScheduledTasksDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m scheduledTasksModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var l taskList
	if err := d.client.Do(ctx, http.MethodGet, client.Path("domains", m.Domain.ValueString(), "scheduled-tasks"), nil, nil, &l); err != nil {
		resp.Diagnostics.AddError(errorSummary("read", "the scheduled tasks"), err.Error())
		return
	}
	m.Tasks = []taskItemModel{}
	for _, t := range l.Tasks {
		m.Tasks = append(m.Tasks, taskItemModel{ID: types.StringValue(strconv.FormatInt(t.TaskID, 10)), Name: types.StringValue(t.Name),
			Schedule: types.StringValue(t.Schedule), ScheduleText: types.StringValue(t.ScheduleText), Command: nullable(t.Command),
			URL: nullable(t.URL), Enabled: types.BoolValue(t.Enabled)})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
