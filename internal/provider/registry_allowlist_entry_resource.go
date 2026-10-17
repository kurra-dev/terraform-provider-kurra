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
	_ resource.Resource                = &registryAllowlistEntryResource{}
	_ resource.ResourceWithConfigure   = &registryAllowlistEntryResource{}
	_ resource.ResourceWithImportState = &registryAllowlistEntryResource{}
)

func NewRegistryAllowlistEntryResource() resource.Resource {
	return &registryAllowlistEntryResource{}
}

type registryAllowlistEntryResource struct {
	client *kurraclient.Client
}

// registryAllowlistEntryResourceModel has no id attribute at all; kurra
// assigns this resource no synthetic id; it's keyed entirely by
// (tenant_id, registry_id, cidr), matching the client wrapper.
type registryAllowlistEntryResourceModel struct {
	TenantID   types.String `tfsdk:"tenant_id"`
	RegistryID types.String `tfsdk:"registry_id"`
	CIDR       types.String `tfsdk:"cidr"`
}

func (r *registryAllowlistEntryResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_registry_allowlist_entry"
}

func (r *registryAllowlistEntryResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Restricts which client CIDRs may reach a specific mirror registry " +
			"(enterprise: the `advanced_rbac` entitlement gates enforcement; fails open when " +
			"unlicensed). kurra assigns this resource no id; it's keyed by " +
			"`(tenant_id, registry_id, cidr)`, and delete sends `cidr` as a query parameter " +
			"rather than a path segment (a CIDR contains a literal `/`). There is no update endpoint, so " +
			"every attribute forces replacement. `registry_id` is a `kurra_registry` id.",
		Attributes: map[string]schema.Attribute{
			"tenant_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"registry_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"cidr": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
		},
	}
}

func (r *registryAllowlistEntryResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

func (r *registryAllowlistEntryResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan registryAllowlistEntryResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	e, err := r.client.CreateRegistryAllowlistEntry(ctx, plan.TenantID.ValueString(), plan.RegistryID.ValueString(), plan.CIDR.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error creating kurra_registry_allowlist_entry", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, registryAllowlistEntryModelFromClient(e))...)
}

func (r *registryAllowlistEntryResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state registryAllowlistEntryResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	e, err := r.client.GetRegistryAllowlistEntry(ctx, state.TenantID.ValueString(), state.RegistryID.ValueString(), state.CIDR.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_registry_allowlist_entry", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, registryAllowlistEntryModelFromClient(e))...)
}

func (r *registryAllowlistEntryResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError(
		"kurra_registry_allowlist_entry does not support in-place update",
		"every attribute forces resource replacement, so this codepath should be unreachable; please report this as a bug.",
	)
}

func (r *registryAllowlistEntryResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state registryAllowlistEntryResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteRegistryAllowlistEntry(ctx, state.TenantID.ValueString(), state.RegistryID.ValueString(), state.CIDR.ValueString())
	if err != nil && !kurraclient.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting kurra_registry_allowlist_entry", err.Error())
	}
}

func (r *registryAllowlistEntryResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := splitImportID(req.ID, 3)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Import Identifier", `Expected import identifier of the form "tenant_id/registry_id/cidr", got: `+req.ID)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("tenant_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("registry_id"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("cidr"), parts[2])...)
}

func registryAllowlistEntryModelFromClient(e *kurraclient.RegistryAllowlistEntry) registryAllowlistEntryResourceModel {
	return registryAllowlistEntryResourceModel{
		TenantID:   types.StringValue(e.TenantID),
		RegistryID: types.StringValue(e.RegistryID),
		CIDR:       types.StringValue(e.CIDR),
	}
}
