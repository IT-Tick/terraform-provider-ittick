// Copyright IT Tick 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"os"

	"github.com/IT-Tick/terraform-provider-ittick/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ provider.Provider = &IttickProvider{}

// IttickProvider is the IT Tick provider.
type IttickProvider struct {
	// version is the provider version on release, "dev" built locally and
	// "test" in acceptance tests.
	version string
}

// IttickProviderModel is the provider block.
type IttickProviderModel struct {
	Token    types.String `tfsdk:"token"`
	Endpoint types.String `tfsdk:"endpoint"`
}

func (p *IttickProvider) Metadata(ctx context.Context, req provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "ittick"
	resp.Version = p.version
}

func (p *IttickProvider) Schema(ctx context.Context, req provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage your IT Tick hosting as code: DNS records, domains, apps, databases, mailboxes and " +
			"scheduled tasks, and read your sites' visit replays and click maps, through the IT Tick REST API. Make a token in the IT Tick dashboard under **AI Connectors**: " +
			"reads work with any token; changes need a read-and-write token and the \"AI does it for you\" add-on; " +
			"`terraform destroy` and removed resources need a token made with **Allow unattended deletes**.",
		Attributes: map[string]schema.Attribute{
			"token": schema.StringAttribute{
				MarkdownDescription: "An IT Tick API token (`ittai_...`). Defaults to the `ITTICK_TOKEN` environment variable.",
				Optional:            true,
				Sensitive:           true,
			},
			"endpoint": schema.StringAttribute{
				MarkdownDescription: "The API address. Defaults to `ITTICK_ENDPOINT`, else `" + client.DefaultBaseURL + "`.",
				Optional:            true,
			},
		},
	}
}

func (p *IttickProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var data IttickProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	token := os.Getenv("ITTICK_TOKEN")
	if !data.Token.IsNull() && !data.Token.IsUnknown() {
		token = data.Token.ValueString()
	}
	endpoint := os.Getenv("ITTICK_ENDPOINT")
	if !data.Endpoint.IsNull() && !data.Endpoint.IsUnknown() {
		endpoint = data.Endpoint.ValueString()
	}
	if token == "" {
		resp.Diagnostics.AddAttributeError(path.Root("token"), "Missing IT Tick token",
			"Set token in the provider block or the ITTICK_TOKEN environment variable. Make one in the IT Tick dashboard under AI Connectors.")
		return
	}
	c := client.New(endpoint, token, "terraform-provider-ittick/"+p.version)
	resp.DataSourceData = c
	resp.ResourceData = c
}

func (p *IttickProvider) Resources(ctx context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewDNSRecordResource,
		NewDomainResource,
		NewAppResource,
		NewAppVariableResource,
		NewAppWorkerResource,
		NewDatabaseResource,
		NewMailboxResource,
		NewScheduledTaskResource,
		NewOperationResource,
	}
}

func (p *IttickProvider) DataSources(ctx context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewDNSRecordsDataSource,
		NewDomainsDataSource,
		NewAppDataSource,
		NewDatabasesDataSource,
		NewScheduledTasksDataSource,
		NewVisitReplaysDataSource,
		NewVisitReplayDataSource,
		NewClickMapDataSource,
	}
}

// New returns the provider factory.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &IttickProvider{version: version}
	}
}
