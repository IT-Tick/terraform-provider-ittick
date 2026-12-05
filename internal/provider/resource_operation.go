// Copyright IT Tick 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/IT-Tick/terraform-provider-ittick/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &OperationResource{}

func NewOperationResource() resource.Resource { return &OperationResource{} }

// OperationResource is ittick_operation: a one-off run on create.
type OperationResource struct{ client *client.Client }

type operationModel struct {
	ID        types.String `tfsdk:"id"`
	Domain    types.String `tfsdk:"domain"`
	Operation types.String `tfsdk:"operation"`
	Input     types.Map    `tfsdk:"input"`
	Triggers  types.Map    `tfsdk:"triggers"`
	Result    types.String `tfsdk:"result"`
}

func (r *OperationResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_operation"
}

func (r *OperationResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.Map{mapplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Runs a one-off (a deploy, a restart, a backup, a new password...) when it is created and again " +
			"when `operation`, `input` or `triggers` change; destroying it changes nothing. `operation` is the tool's name, " +
			"the `operationId` in https://it-tick.com/api/v1/openapi.json (the same names as the IT Tick MCP), like " +
			"`deploy_app` or `restart_app`. Works on Terraform and OpenTofu.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The action's id when the run made one, else the operation's name.",
				Computed:            true,
			},
			"domain": schema.StringAttribute{
				MarkdownDescription: "The domain the operation works on, when its path has `{domain}`.",
				Optional:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"operation": schema.StringAttribute{
				MarkdownDescription: "The tool's name, like `deploy_app`.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"input": schema.MapAttribute{
				MarkdownDescription: "The tool's other arguments as strings, like `{ ref = \"v1.2.0\" }`; numbers, " +
					"`true`/`false` and lists are written in JSON form (`\"300\"`, `\"[\\\"a\\\"]\"`).",
				ElementType:   types.StringType,
				Optional:      true,
				PlanModifiers: replace,
			},
			"triggers": schema.MapAttribute{
				MarkdownDescription: "Any values; a change runs the operation again (for example a release tag or a file hash).",
				ElementType:         types.StringType,
				Optional:            true,
				PlanModifiers:       replace,
			},
			"result": schema.StringAttribute{
				MarkdownDescription: "The answer of the run, as JSON.",
				Computed:            true,
			},
		},
	}
}

func (r *OperationResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req.ProviderData, &resp.Diagnostics)
}

func (r *OperationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan operationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	input := map[string]string{}
	if set(plan.Input) {
		resp.Diagnostics.Append(plan.Input.ElementsAs(ctx, &input, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	result, err := r.run(ctx, plan.Operation.ValueString(), plan.Domain.ValueString(), input)
	if err != nil {
		resp.Diagnostics.AddError(errorSummary("run", plan.Operation.ValueString()), err.Error())
		return
	}
	data, _ := json.Marshal(result)
	plan.Result = types.StringValue(string(data))
	plan.ID = plan.Operation
	if id, ok := result["action_id"]; ok && id != nil {
		plan.ID = types.StringValue(fmt.Sprint(id))
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// run calls the route of operation with domain and input.
func (r *OperationResource) run(ctx context.Context, operation, domain string, input map[string]string) (map[string]any, error) {
	ops, err := r.client.Operations(ctx)
	if err != nil {
		return nil, fmt.Errorf("can't read the API's operations: %w", err)
	}
	op, ok := ops[operation]
	if !ok {
		return nil, fmt.Errorf("no operation %q in the API (see its openapi.json)", operation)
	}
	values := map[string]any{}
	for k, v := range input {
		typed, err := op.Typed(k, v)
		if err != nil {
			return nil, err
		}
		values[k] = typed
	}
	if domain != "" {
		values["domain"] = domain
	}
	segments := strings.Split(strings.TrimPrefix(op.Path, "/"), "/")
	for i, s := range segments {
		if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
			name := strings.Trim(s, "{}")
			v, ok := values[name]
			if !ok {
				return nil, fmt.Errorf("%s needs %s (set domain, or %s in input)", operation, name, name)
			}
			segments[i] = fmt.Sprint(v)
			delete(values, name)
		}
	}
	p := client.Path(segments...)
	var query url.Values
	var body any
	if op.Method == http.MethodGet || op.Method == http.MethodDelete {
		query = url.Values{}
		for k, v := range values {
			if list, ok := v.([]any); ok {
				for _, x := range list {
					query.Add(k, fmt.Sprint(x))
				}
				continue
			}
			query.Set(k, fmt.Sprint(v))
		}
	} else if len(values) > 0 {
		body = values
	}
	var result map[string]any
	if err := r.client.Do(ctx, op.Method, p, query, body, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *OperationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state operationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update is never called: every argument runs the operation again.
func (r *OperationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan operationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *OperationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
}
