package provider

import (
	"context"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ resource.Resource                = &ssoBindingOrderResource{}
	_ resource.ResourceWithConfigure   = &ssoBindingOrderResource{}
	_ resource.ResourceWithImportState = &ssoBindingOrderResource{}
)

func NewSSOBindingOrderResource() resource.Resource {
	return &ssoBindingOrderResource{}
}

type ssoBindingOrderResource struct {
	client *kurraclient.Client
}

type ssoBindingOrderResourceModel struct {
	ID             types.String `tfsdk:"id"`
	OrganizationID types.String `tfsdk:"organization_id"`
	ConnectionID   types.String `tfsdk:"connection_id"`
	TenantID       types.String `tfsdk:"tenant_id"`
	BindingIDs     types.List   `tfsdk:"binding_ids"`
}

var ssoBindingOrderFieldPaths = map[string]path.Path{
	"binding_ids": path.Root("binding_ids"),
}

func (r *ssoBindingOrderResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sso_binding_order"
}

func (r *ssoBindingOrderResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Orders one tenant's explicit `kurra_sso_binding`s on an SSO connection (enterprise: needs " +
			"the `sso` entitlement and the `sso_connections:write` permission). A sign-in matching several of the " +
			"tenant's bindings gets the role of the first one listed; the tenant's catch-all always comes last and is " +
			"not listed. Without this resource each new binding goes last.\n\n" +
			"`binding_ids` must list every explicit binding the tenant has on the connection, exactly once, so " +
			"reference them (`[kurra_sso_binding.a.id, kurra_sso_binding.b.id]`) to keep them in step: adding or " +
			"removing a binding means adding or removing it here too, or kurra refuses the order (422). kurra does " +
			"not keep identity-provider attributes, so a new order takes effect at each person's next sign-in. " +
			"Destroying this resource leaves the current order in place.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`<organization_id>/<connection_id>/<tenant_id>`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization_id": schema.StringAttribute{Required: true, PlanModifiers: replace},
			"connection_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The `kurra_sso_connection` the bindings belong to.",
				PlanModifiers:       replace,
			},
			"tenant_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The tenant whose bindings are ordered.",
				PlanModifiers:       replace,
			},
			"binding_ids": schema.ListAttribute{
				Required:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Every explicit binding of the tenant on the connection, first match first.",
				Validators: []validator.List{
					listvalidator.SizeAtLeast(1),
					listvalidator.UniqueValues(),
				},
			},
		},
	}
}

func (r *ssoBindingOrderResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

// set sends plan's order and records what kurra answers in plan.
func (r *ssoBindingOrderResource) set(ctx context.Context, plan *ssoBindingOrderResourceModel, title string, diags *diag.Diagnostics) bool {
	var ids []string
	diags.Append(plan.BindingIDs.ElementsAs(ctx, &ids, false)...)
	if diags.HasError() {
		return false
	}
	bindings, err := r.client.SetSSOBindingOrder(ctx, plan.OrganizationID.ValueString(), plan.ConnectionID.ValueString(), plan.TenantID.ValueString(), ids)
	if err != nil {
		addAPIError(diags, title, err, ssoBindingOrderFieldPaths)
		return false
	}
	plan.ID = types.StringValue(plan.OrganizationID.ValueString() + "/" + plan.ConnectionID.ValueString() + "/" + plan.TenantID.ValueString())
	order, d := types.ListValueFrom(ctx, types.StringType, explicitBindingOrder(bindings, plan.TenantID.ValueString()))
	diags.Append(d...)
	plan.BindingIDs = order
	return !diags.HasError()
}

func (r *ssoBindingOrderResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ssoBindingOrderResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.set(ctx, &plan, "Error creating kurra_sso_binding_order", &resp.Diagnostics) {
		resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	}
}

func (r *ssoBindingOrderResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ssoBindingOrderResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	bindings, err := r.client.ListSSOBindings(ctx, state.OrganizationID.ValueString(), state.ConnectionID.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_sso_binding_order", err.Error())
		return
	}
	order, diags := types.ListValueFrom(ctx, types.StringType, explicitBindingOrder(bindings, state.TenantID.ValueString()))
	resp.Diagnostics.Append(diags...)
	state.BindingIDs = order
	state.ID = types.StringValue(state.OrganizationID.ValueString() + "/" + state.ConnectionID.ValueString() + "/" + state.TenantID.ValueString())
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *ssoBindingOrderResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan ssoBindingOrderResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.set(ctx, &plan, "Error updating kurra_sso_binding_order", &resp.Diagnostics) {
		resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	}
}

// Delete only forgets the resource: kurra has no "unordered" state, and the
// bindings keep the order they have.
func (r *ssoBindingOrderResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
}

func (r *ssoBindingOrderResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := splitImportID(req.ID, 3)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Import Identifier", `Expected import identifier of the form "organization_id/connection_id/tenant_id", got: `+req.ID)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("connection_id"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("tenant_id"), parts[2])...)
}

// explicitBindingOrder is tenantID's explicit (non-catch-all) bindings, by
// position.
func explicitBindingOrder(bindings []kurraclient.SSOBinding, tenantID string) []string {
	var mine []kurraclient.SSOBinding
	for _, b := range bindings {
		if b.TenantID == tenantID && !b.CatchAll {
			mine = append(mine, b)
		}
	}
	sort.SliceStable(mine, func(i, j int) bool { return mine[i].Position < mine[j].Position })
	ids := make([]string, 0, len(mine))
	for _, b := range mine {
		ids = append(ids, b.ID)
	}
	return ids
}
