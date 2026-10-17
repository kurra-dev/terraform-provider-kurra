package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ resource.Resource                = &ssoMappingRuleResource{}
	_ resource.ResourceWithConfigure   = &ssoMappingRuleResource{}
	_ resource.ResourceWithImportState = &ssoMappingRuleResource{}
)

func NewSSOMappingRuleResource() resource.Resource {
	return &ssoMappingRuleResource{}
}

type ssoMappingRuleResource struct {
	client *kurraclient.Client
}

type ssoMappingRuleResourceModel struct {
	ID             types.String `tfsdk:"id"`
	OrganizationID types.String `tfsdk:"organization_id"`
	ConnectionID   types.String `tfsdk:"connection_id"`
	Attribute      types.String `tfsdk:"attribute"`
	Value          types.String `tfsdk:"value"`
	Match          types.String `tfsdk:"match"`
	TenantID       types.String `tfsdk:"tenant_id"`
	Role           types.String `tfsdk:"role"`
	CreatedAt      types.String `tfsdk:"created_at"`
	CreatedBy      types.String `tfsdk:"created_by"`
}

var ssoMappingRuleFieldPaths = map[string]path.Path{
	"targets[0].tenant_id": path.Root("tenant_id"),
	"targets[0].role":      path.Root("role"),
	"attribute":            path.Root("attribute"),
	"value":                path.Root("value"),
	"match":                path.Root("match"),
}

func (r *ssoMappingRuleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sso_mapping_rule"
}

func (r *ssoMappingRuleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Grants a role in one tenant to the people whose identity-provider attribute has a " +
			"given value (enterprise: needs the `sso` entitlement), for example everyone in the `platform` " +
			"group becomes a `publisher` in `staging`. A login that matches no rule gets the connection's " +
			"default mapping, or is refused. To grant several tenants for one value, use one rule per tenant. " +
			"Members already provisioned by a rule lose that access at their next sign-in once it is deleted; " +
			"manually granted memberships are never touched. kurra has no update endpoint, so every attribute " +
			"forces replacement. The caller must hold every permission of `role`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization_id": schema.StringAttribute{Required: true, PlanModifiers: replace},
			"connection_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The `kurra_sso_connection` this rule belongs to (at most 200 rules per connection).",
				PlanModifiers:       replace,
			},
			"attribute": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The OIDC claim or SAML attribute to read, such as `groups`.",
				PlanModifiers:       replace,
			},
			"value": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Compared byte for byte with each value the attribute holds.",
				PlanModifiers:       replace,
			},
			"match": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "How `value` is compared. kurra's only mode today, and the default, is `exact`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()},
			},
			"tenant_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Must belong to `organization_id`.",
				PlanModifiers:       replace,
			},
			"role": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "A system role or one of the tenant's own custom roles.",
				PlanModifiers:       replace,
			},
			"created_at": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created_by": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *ssoMappingRuleResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

func (r *ssoMappingRuleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ssoMappingRuleResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rule, err := r.client.CreateSSOMappingRule(ctx, plan.OrganizationID.ValueString(), plan.ConnectionID.ValueString(),
		plan.Attribute.ValueString(), plan.Value.ValueString(), plan.Match.ValueString(), plan.TenantID.ValueString(), plan.Role.ValueString())
	if err != nil {
		addAPIError(&resp.Diagnostics, "Error creating kurra_sso_mapping_rule", err, ssoMappingRuleFieldPaths)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, ssoMappingRuleModelFromClient(rule))...)
}

func (r *ssoMappingRuleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ssoMappingRuleResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rule, err := r.client.GetSSOMappingRule(ctx, state.OrganizationID.ValueString(), state.ConnectionID.ValueString(), state.ID.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_sso_mapping_rule", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, ssoMappingRuleModelFromClient(rule))...)
}

func (r *ssoMappingRuleResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError(
		"kurra_sso_mapping_rule does not support in-place update",
		"every attribute forces resource replacement, so this codepath should be unreachable; please report this as a bug.",
	)
}

func (r *ssoMappingRuleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ssoMappingRuleResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteSSOMappingRule(ctx, state.OrganizationID.ValueString(), state.ConnectionID.ValueString(), state.ID.ValueString())
	if err != nil && !kurraclient.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting kurra_sso_mapping_rule", err.Error())
	}
}

func (r *ssoMappingRuleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := splitImportID(req.ID, 3)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Import Identifier", `Expected import identifier of the form "organization_id/connection_id/rule_id", got: `+req.ID)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("connection_id"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[2])...)
}

func ssoMappingRuleModelFromClient(r *kurraclient.SSOMappingRule) ssoMappingRuleResourceModel {
	return ssoMappingRuleResourceModel{
		ID:             types.StringValue(r.ID),
		OrganizationID: types.StringValue(r.OrganizationID),
		ConnectionID:   types.StringValue(r.ConnectionID),
		Attribute:      types.StringValue(r.Attribute),
		Value:          types.StringValue(r.Value),
		Match:          types.StringValue(r.Match),
		TenantID:       types.StringValue(r.TenantID),
		Role:           types.StringValue(r.Role),
		CreatedAt:      types.StringValue(r.CreatedAt),
		CreatedBy:      types.StringValue(r.CreatedBy),
	}
}
