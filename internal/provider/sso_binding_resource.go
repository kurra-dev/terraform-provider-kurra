package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ resource.Resource                = &ssoBindingResource{}
	_ resource.ResourceWithConfigure   = &ssoBindingResource{}
	_ resource.ResourceWithImportState = &ssoBindingResource{}
)

func NewSSOBindingResource() resource.Resource {
	return &ssoBindingResource{}
}

type ssoBindingResource struct {
	client *kurraclient.Client
}

type ssoBindingResourceModel struct {
	ID             types.String `tfsdk:"id"`
	OrganizationID types.String `tfsdk:"organization_id"`
	ConnectionID   types.String `tfsdk:"connection_id"`
	TenantID       types.String `tfsdk:"tenant_id"`
	Attribute      types.String `tfsdk:"attribute"`
	Value          types.String `tfsdk:"value"`
	Role           types.String `tfsdk:"role"`
	CatchAll       types.Bool   `tfsdk:"catch_all"`
	Position       types.Int64  `tfsdk:"position"`
	CreatedAt      types.String `tfsdk:"created_at"`
	CreatedBy      types.String `tfsdk:"created_by"`
	UpdatedAt      types.String `tfsdk:"updated_at"`
}

var ssoBindingFieldPaths = map[string]path.Path{
	"targets[0].tenant_id": path.Root("tenant_id"),
	"targets[0].role":      path.Root("role"),
	"role":                 path.Root("role"),
	"attribute":            path.Root("attribute"),
	"value":                path.Root("value"),
}

// replaceOnCatchAllChange forces replacement when attribute or value goes from
// unset to set or back: that turns a catch-all binding into an explicit one
// (or the reverse), which kurra models as a different binding (position 0 vs
// a place in the tenant's order). A change between two set values is in place.
func replaceOnCatchAllChange() planmodifier.String {
	return stringplanmodifier.RequiresReplaceIf(
		func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
			resp.RequiresReplace = req.StateValue.IsNull() != req.PlanValue.IsNull()
		},
		"Changing between a catch-all binding (no attribute or value) and an explicit one forces replacement.",
		"Changing between a catch-all binding (no `attribute` or `value`) and an explicit one forces replacement.",
	)
}

func (r *ssoBindingResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sso_binding"
}

func (r *ssoBindingResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Grants a role in one tenant to the people who sign in through an SSO connection " +
			"(enterprise: needs the `sso` entitlement). With `attribute` and `value`, it applies to people whose " +
			"identity-provider attribute holds that value, for example everyone in the `platform` group becomes " +
			"a `publisher` in `staging`. Without them it is the tenant's catch-all, applied when none of the " +
			"tenant's explicit bindings match; a tenant has at most one. A sign-in matching several of a " +
			"tenant's explicit bindings gets the first, by `position`: each new binding goes last, and the " +
			"order can be changed in kurra. To bind one value in several tenants, use one binding per tenant.\n\n" +
			"`role` and a set `attribute`/`value` change in place: a new role moves the memberships the binding " +
			"granted at once, and a new attribute or value removes them until each person's next sign-in. " +
			"Deleting a binding removes its memberships at once. Memberships whose role was changed by hand, or " +
			"that another connection also grants, are never touched.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: keep,
			},
			"organization_id": schema.StringAttribute{Required: true, PlanModifiers: replace},
			"connection_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The `kurra_sso_connection` this binding belongs to (at most 200 bindings per connection).",
				PlanModifiers:       replace,
			},
			"tenant_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Must belong to `organization_id`.",
				PlanModifiers:       replace,
			},
			"attribute": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "The OIDC claim or SAML attribute to read, such as `groups`. Set with `value`; leave both unset for the tenant's catch-all.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.AlsoRequires(path.MatchRoot("value")),
				},
				PlanModifiers: []planmodifier.String{replaceOnCatchAllChange()},
			},
			"value": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Compared byte for byte with each value `attribute` holds.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.AlsoRequires(path.MatchRoot("attribute")),
				},
				PlanModifiers: []planmodifier.String{replaceOnCatchAllChange()},
			},
			"role": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "A system role or one of the tenant's own custom roles, by name. kurra binds the " +
					"role itself: renaming the role keeps the binding, and deleting the role deletes the binding.",
			},
			"catch_all": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Whether this is the tenant's catch-all (no `attribute` or `value`).",
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"position": schema.Int64Attribute{
				Computed: true,
				MarkdownDescription: "Where the binding sits in the tenant's order of explicit bindings, from 1; " +
					"the first match wins. `0` for the catch-all. Changes when another binding is deleted or the order is changed.",
			},
			"created_at": schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"created_by": schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"updated_at": schema.StringAttribute{Computed: true},
		},
	}
}

func (r *ssoBindingResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

func (r *ssoBindingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ssoBindingResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	b, err := r.client.CreateSSOBinding(ctx, plan.OrganizationID.ValueString(), plan.ConnectionID.ValueString(),
		plan.Attribute.ValueString(), plan.Value.ValueString(), plan.TenantID.ValueString(), plan.Role.ValueString())
	if err != nil {
		addAPIError(&resp.Diagnostics, "Error creating kurra_sso_binding", err, ssoBindingFieldPaths)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, ssoBindingModelFromClient(plan.OrganizationID.ValueString(), b))...)
}

func (r *ssoBindingResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ssoBindingResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	b, err := r.client.GetSSOBinding(ctx, state.OrganizationID.ValueString(), state.ConnectionID.ValueString(), state.ID.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_sso_binding", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, ssoBindingModelFromClient(state.OrganizationID.ValueString(), b))...)
}

// Update sends only what changed. Attribute and value only reach here when
// both stay set (replaceOnCatchAllChange replaces otherwise), and kurra
// checks them as a pair, so a change to either sends both.
func (r *ssoBindingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state ssoBindingResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var attribute, value, role *string
	if !plan.Attribute.Equal(state.Attribute) || !plan.Value.Equal(state.Value) {
		attribute = plan.Attribute.ValueStringPointer()
		value = plan.Value.ValueStringPointer()
	}
	if !plan.Role.Equal(state.Role) {
		role = plan.Role.ValueStringPointer()
	}

	b, err := r.client.UpdateSSOBinding(ctx, state.OrganizationID.ValueString(), state.ConnectionID.ValueString(), state.ID.ValueString(),
		attribute, value, role)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Error updating kurra_sso_binding", err, ssoBindingFieldPaths)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, ssoBindingModelFromClient(state.OrganizationID.ValueString(), b))...)
}

func (r *ssoBindingResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ssoBindingResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteSSOBinding(ctx, state.OrganizationID.ValueString(), state.ConnectionID.ValueString(), state.ID.ValueString())
	if err != nil && !kurraclient.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting kurra_sso_binding", err.Error())
	}
}

func (r *ssoBindingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := splitImportID(req.ID, 3)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Import Identifier", `Expected import identifier of the form "organization_id/connection_id/binding_id", got: `+req.ID)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("connection_id"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[2])...)
}

// ssoBindingModelFromClient takes orgID from configuration or state: kurra's
// binding does not carry its organization.
func ssoBindingModelFromClient(orgID string, b *kurraclient.SSOBinding) ssoBindingResourceModel {
	return ssoBindingResourceModel{
		ID:             types.StringValue(b.ID),
		OrganizationID: types.StringValue(orgID),
		ConnectionID:   types.StringValue(b.ConnectionID),
		TenantID:       types.StringValue(b.TenantID),
		Attribute:      strOrNull(b.Attribute),
		Value:          strOrNull(b.Value),
		Role:           types.StringValue(b.Role),
		CatchAll:       types.BoolValue(b.CatchAll),
		Position:       types.Int64Value(int64(b.Position)),
		CreatedAt:      types.StringValue(b.CreatedAt),
		CreatedBy:      types.StringValue(b.CreatedBy),
		UpdatedAt:      types.StringValue(b.UpdatedAt),
	}
}
