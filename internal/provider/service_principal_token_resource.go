package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ resource.Resource                = &servicePrincipalTokenResource{}
	_ resource.ResourceWithConfigure   = &servicePrincipalTokenResource{}
	_ resource.ResourceWithImportState = &servicePrincipalTokenResource{}
)

func NewServicePrincipalTokenResource() resource.Resource {
	return &servicePrincipalTokenResource{}
}

type servicePrincipalTokenResource struct {
	client *kurraclient.Client
}

type servicePrincipalTokenResourceModel struct {
	ID                 types.String `tfsdk:"id"`
	TenantID           types.String `tfsdk:"tenant_id"`
	ServicePrincipalID types.String `tfsdk:"service_principal_id"`
	Name               types.String `tfsdk:"name"`
	Permissions        types.Set    `tfsdk:"permissions"`
	RegistryScope      types.String `tfsdk:"registry_scope"`
	RegistryIDs        types.Set    `tfsdk:"registry_ids"`
	ExpiresInDays      types.Int64  `tfsdk:"expires_in_days"`
	NeverExpires       types.Bool   `tfsdk:"never_expires"`
	ExpiresAt          types.String `tfsdk:"expires_at"`
	Plaintext          types.String `tfsdk:"plaintext"`
	CreatedAt          types.String `tfsdk:"created_at"`
}

func (r *servicePrincipalTokenResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_service_principal_token"
}

func (r *servicePrincipalTokenResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Mints a token owned by a `kurra_service_principal`. Like `kurra_token`, " +
			"`plaintext` is returned exactly once, at creation, and can't be recovered by import or refresh; " +
			"every attribute forces replacement. The token is bounded at every request by the principal's live " +
			"role, stops working when the principal is disabled or deleted, and can only hold registry permissions.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"tenant_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"service_principal_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"permissions": schema.SetAttribute{
				Required:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Registry permission keys the token holds; each must be held by the caller and granted by the principal's role.",
				PlanModifiers:       []planmodifier.Set{setplanmodifier.RequiresReplace()},
			},
			"registry_scope": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "`all` (every registry of the tenant, including later ones) or `selected` (only `registry_ids`).",
				Validators:          []validator.String{stringvalidator.OneOf("all", "selected")},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"registry_ids": schema.SetAttribute{
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Registries the token reaches when `registry_scope` is `selected`.",
				PlanModifiers:       []planmodifier.Set{setplanmodifier.RequiresReplace(), setplanmodifier.UseStateForUnknown()},
			},
			"expires_in_days": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Lifetime in days; omitted, kurra uses 90 days or the maximum token lifetime when lower. Not returned by kurra; see `expires_at`.",
				Validators: []validator.Int64{
					int64validator.AtLeast(1),
					int64validator.ConflictsWith(path.MatchRoot("never_expires")),
				},
				PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"never_expires": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "Mint a token that does not expire. Refused while a maximum token lifetime is set.",
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
			},
			"expires_at": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"plaintext": schema.StringAttribute{
				Computed:            true,
				Sensitive:           true,
				MarkdownDescription: "The bearer token value. Only ever populated by create; blank on refresh or import.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created_at": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *servicePrincipalTokenResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

func (r *servicePrincipalTokenResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan servicePrincipalTokenResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in := kurraclient.ServicePrincipalTokenInput{
		Name:          plan.Name.ValueString(),
		RegistryScope: plan.RegistryScope.ValueString(),
		ExpiresInDays: int(plan.ExpiresInDays.ValueInt64()),
		NeverExpires:  plan.NeverExpires.ValueBool(),
	}
	in.Permissions = stringSetElements(ctx, plan.Permissions, &resp.Diagnostics)
	in.RegistryIDs = stringSetElements(ctx, plan.RegistryIDs, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	tok, err := r.client.CreateServicePrincipalToken(ctx, plan.TenantID.ValueString(), plan.ServicePrincipalID.ValueString(), in)
	if err != nil {
		resp.Diagnostics.AddError("Error creating kurra_service_principal_token", err.Error())
		return
	}

	model, diags := servicePrincipalTokenModelFromClient(plan.ServicePrincipalID.ValueString(), tok)
	resp.Diagnostics.Append(diags...)
	model.ExpiresInDays = plan.ExpiresInDays
	model.NeverExpires = plan.NeverExpires
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *servicePrincipalTokenResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state servicePrincipalTokenResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tok, err := r.client.GetServicePrincipalToken(ctx, state.TenantID.ValueString(), state.ServicePrincipalID.ValueString(), state.ID.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_service_principal_token", err.Error())
		return
	}

	model, diags := servicePrincipalTokenModelFromClient(state.ServicePrincipalID.ValueString(), tok)
	resp.Diagnostics.Append(diags...)
	model.ExpiresInDays = state.ExpiresInDays
	model.NeverExpires = state.NeverExpires
	model.Plaintext = state.Plaintext
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *servicePrincipalTokenResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError(
		"kurra_service_principal_token does not support in-place update",
		"every attribute forces resource replacement, so this codepath should be unreachable; please report this as a bug.",
	)
}

func (r *servicePrincipalTokenResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state servicePrincipalTokenResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteServicePrincipalToken(ctx, state.TenantID.ValueString(), state.ServicePrincipalID.ValueString(), state.ID.ValueString())
	if err != nil && !kurraclient.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting kurra_service_principal_token", err.Error())
	}
}

// ImportState cannot recover Plaintext; use ImportStateVerifyIgnore for it in tests.
func (r *servicePrincipalTokenResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := splitImportID(req.ID, 3)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Import Identifier", `Expected import identifier of the form "tenant_id/service_principal_id/token_id", got: `+req.ID)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("tenant_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("service_principal_id"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[2])...)
}

func servicePrincipalTokenModelFromClient(principalID string, t *kurraclient.Token) (servicePrincipalTokenResourceModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	permissions, d := types.SetValueFrom(context.Background(), types.StringType, t.Permissions)
	diags.Append(d...)
	registryIDs, d := types.SetValueFrom(context.Background(), types.StringType, t.RegistryIDs)
	diags.Append(d...)
	model := servicePrincipalTokenResourceModel{
		ID:                 types.StringValue(t.ID),
		TenantID:           types.StringValue(t.TenantID),
		ServicePrincipalID: types.StringValue(principalID),
		Name:               types.StringValue(t.Name),
		Permissions:        permissions,
		RegistryScope:      types.StringValue(t.RegistryScope),
		RegistryIDs:        registryIDs,
		ExpiresAt:          types.StringValue(t.ExpiresAt),
		CreatedAt:          types.StringValue(t.CreatedAt),
	}
	if t.Plaintext != "" {
		model.Plaintext = types.StringValue(t.Plaintext)
	}
	return model, diags
}
