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
	_ resource.Resource                = &networkAllowlistEntryResource{}
	_ resource.ResourceWithConfigure   = &networkAllowlistEntryResource{}
	_ resource.ResourceWithImportState = &networkAllowlistEntryResource{}
)

func NewNetworkAllowlistEntryResource() resource.Resource {
	return &networkAllowlistEntryResource{}
}

type networkAllowlistEntryResource struct {
	client *kurraclient.Client
}

type networkAllowlistEntryResourceModel struct {
	ID             types.String `tfsdk:"id"`
	OrganizationID types.String `tfsdk:"organization_id"`
	Prefix         types.String `tfsdk:"prefix"`
	Description    types.String `tfsdk:"description"`
	CreatedBy      types.String `tfsdk:"created_by"`
	CreatedAt      types.String `tfsdk:"created_at"`
}

func (r *networkAllowlistEntryResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network_allowlist_entry"
}

func (r *networkAllowlistEntryResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Allows an org-wide private/loopback/link-local upstream target that " +
			"would otherwise be rejected as an SSRF risk (enterprise: the " +
			"`private_network_allowlist` entitlement gates enforcement; entries can be managed " +
			"on an unlicensed org, they just won't be honored). `prefix` is a CIDR (a bare IP is " +
			"normalized to /32 or /128) or a hostname pattern (`exact-host` or `*.domain`); " +
			"kurra rejects anything overlapping the cloud-metadata address. There is no update endpoint, so " +
			"every attribute forces replacement.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"prefix": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"description": schema.StringAttribute{
				Optional:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"created_by": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created_at": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *networkAllowlistEntryResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

func (r *networkAllowlistEntryResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan networkAllowlistEntryResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	e, err := r.client.CreateNetworkAllowlistEntry(ctx, plan.OrganizationID.ValueString(), plan.Prefix.ValueString(), plan.Description.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error creating kurra_network_allowlist_entry", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, networkAllowlistEntryModelFromClient(e))...)
}

func (r *networkAllowlistEntryResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state networkAllowlistEntryResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	e, err := r.client.GetNetworkAllowlistEntry(ctx, state.OrganizationID.ValueString(), state.ID.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_network_allowlist_entry", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, networkAllowlistEntryModelFromClient(e))...)
}

func (r *networkAllowlistEntryResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError(
		"kurra_network_allowlist_entry does not support in-place update",
		"every attribute forces resource replacement, so this codepath should be unreachable; please report this as a bug.",
	)
}

func (r *networkAllowlistEntryResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state networkAllowlistEntryResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteNetworkAllowlistEntry(ctx, state.OrganizationID.ValueString(), state.ID.ValueString())
	if err != nil && !kurraclient.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting kurra_network_allowlist_entry", err.Error())
	}
}

func (r *networkAllowlistEntryResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := splitImportID(req.ID, 2)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Import Identifier", `Expected import identifier of the form "organization_id/entry_id", got: `+req.ID)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

func networkAllowlistEntryModelFromClient(e *kurraclient.NetworkAllowlistEntry) networkAllowlistEntryResourceModel {
	model := networkAllowlistEntryResourceModel{
		ID:             types.StringValue(e.ID),
		OrganizationID: types.StringValue(e.OrganizationID),
		Prefix:         types.StringValue(e.Prefix),
		CreatedBy:      types.StringValue(e.CreatedBy),
		CreatedAt:      types.StringValue(e.CreatedAt),
	}
	if e.Description != "" {
		model.Description = types.StringValue(e.Description)
	}
	return model
}
