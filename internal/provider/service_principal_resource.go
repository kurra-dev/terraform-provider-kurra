package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ resource.Resource                = &servicePrincipalResource{}
	_ resource.ResourceWithConfigure   = &servicePrincipalResource{}
	_ resource.ResourceWithImportState = &servicePrincipalResource{}
)

func NewServicePrincipalResource() resource.Resource {
	return &servicePrincipalResource{}
}

type servicePrincipalResource struct {
	client *kurraclient.Client
}

type servicePrincipalResourceModel struct {
	ID          types.String `tfsdk:"id"`
	TenantID    types.String `tfsdk:"tenant_id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Role        types.String `tfsdk:"role"`
	Disabled    types.Bool   `tfsdk:"disabled"`
	TokenCount  types.Int64  `tfsdk:"token_count"`
	CreatedBy   types.String `tfsdk:"created_by"`
	CreatedAt   types.String `tfsdk:"created_at"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
}

func (r *servicePrincipalResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_service_principal"
}

func (r *servicePrincipalResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A tenant-owned machine identity. Its tokens (`kurra_service_principal_token`, or " +
			"minted by a `kurra_workload_identity_trust_policy`) belong to the principal rather than a person, " +
			"so they keep working when the member who created it leaves. `role` is the ceiling of every token " +
			"it holds, checked at each request. Deleting the principal revokes all its tokens. Requires the " +
			"`service_principals:write` permission on this tenant.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"tenant_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Unique within the tenant, ignoring case.",
			},
			"description": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString(""),
			},
			"role": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "`publisher`, `reader`, or a custom role holding only registry permissions. " +
					"`admin`, `auditor` and `security_manager` are refused.",
			},
			"disabled": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "While true, none of the principal's tokens authenticates.",
			},
			"token_count": schema.Int64Attribute{
				Computed:            true,
				MarkdownDescription: "Live (unrevoked, unexpired) tokens of the principal.",
			},
			"created_by": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created_at": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_at": schema.StringAttribute{
				Computed: true,
			},
		},
	}
}

func (r *servicePrincipalResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

func servicePrincipalInput(m servicePrincipalResourceModel) kurraclient.ServicePrincipalInput {
	return kurraclient.ServicePrincipalInput{
		Name:        m.Name.ValueString(),
		Description: m.Description.ValueString(),
		Role:        m.Role.ValueString(),
		Disabled:    m.Disabled.ValueBool(),
	}
}

func (r *servicePrincipalResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan servicePrincipalResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	sp, err := r.client.CreateServicePrincipal(ctx, plan.TenantID.ValueString(), servicePrincipalInput(plan))
	if err != nil {
		if sp != nil {
			// Created but not yet disabled: record it (Terraform taints it
			// because of the error below) instead of orphaning it.
			resp.Diagnostics.Append(resp.State.Set(ctx, servicePrincipalModelFromClient(sp))...)
		}
		addAPIError(&resp.Diagnostics, "Error creating kurra_service_principal", err, servicePrincipalFieldPaths)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, servicePrincipalModelFromClient(sp))...)
}

var servicePrincipalFieldPaths = map[string]path.Path{
	"name":        path.Root("name"),
	"description": path.Root("description"),
	"role":        path.Root("role"),
}

func (r *servicePrincipalResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state servicePrincipalResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	sp, err := r.client.GetServicePrincipal(ctx, state.TenantID.ValueString(), state.ID.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_service_principal", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, servicePrincipalModelFromClient(sp))...)
}

func (r *servicePrincipalResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state servicePrincipalResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	sp, err := r.client.UpdateServicePrincipal(ctx, state.TenantID.ValueString(), state.ID.ValueString(), servicePrincipalInput(plan))
	if err != nil {
		addAPIError(&resp.Diagnostics, "Error updating kurra_service_principal", err, servicePrincipalFieldPaths)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, servicePrincipalModelFromClient(sp))...)
}

func (r *servicePrincipalResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state servicePrincipalResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteServicePrincipal(ctx, state.TenantID.ValueString(), state.ID.ValueString())
	if err != nil && !kurraclient.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting kurra_service_principal", err.Error())
	}
}

func (r *servicePrincipalResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := splitImportID(req.ID, 2)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Import Identifier", `Expected import identifier of the form "tenant_id/service_principal_id", got: `+req.ID)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("tenant_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

func servicePrincipalModelFromClient(sp *kurraclient.ServicePrincipal) servicePrincipalResourceModel {
	return servicePrincipalResourceModel{
		ID:          types.StringValue(sp.ID),
		TenantID:    types.StringValue(sp.TenantID),
		Name:        types.StringValue(sp.Name),
		Description: types.StringValue(sp.Description),
		Role:        types.StringValue(sp.Role),
		Disabled:    types.BoolValue(sp.Disabled),
		TokenCount:  types.Int64Value(int64(sp.TokenCount)),
		CreatedBy:   types.StringValue(sp.CreatedBy),
		CreatedAt:   types.StringValue(sp.CreatedAt),
		UpdatedAt:   types.StringValue(sp.UpdatedAt),
	}
}
