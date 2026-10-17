package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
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
	_ resource.Resource                = &orgMembershipResource{}
	_ resource.ResourceWithConfigure   = &orgMembershipResource{}
	_ resource.ResourceWithImportState = &orgMembershipResource{}
)

func NewOrgMembershipResource() resource.Resource {
	return &orgMembershipResource{}
}

type orgMembershipResource struct {
	client *kurraclient.Client
}

type orgMembershipResourceModel struct {
	OrganizationID types.String `tfsdk:"organization_id"`
	UserID         types.String `tfsdk:"user_id"`
	Role           types.String `tfsdk:"role"`
	CreatedAt      types.String `tfsdk:"created_at"`
}

func (r *orgMembershipResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_org_membership"
}

func (r *orgMembershipResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Grants a user an organization-level role (enterprise: requires " +
			"the `advanced_rbac` entitlement to actually enforce; on an unlicensed org any org " +
			"member can manage memberships). There is no update endpoint, so changing `role` replaces the " +
			"membership (remove + re-add). Distinct from the OSS tenant-user-membership grant " +
			"(`orgs.POST(\"/tenants/{tenant_id}/members\")`), which this provider doesn't manage.",
		Attributes: map[string]schema.Attribute{
			"organization_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"user_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"role": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "`owner`, `auditor`, or `viewer`.",
				Validators:          []validator.String{stringvalidator.OneOf("owner", "auditor", "viewer")},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"created_at": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *orgMembershipResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

func (r *orgMembershipResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan orgMembershipResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	m, err := r.client.CreateOrgMembership(ctx, plan.OrganizationID.ValueString(), plan.UserID.ValueString(), plan.Role.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error creating kurra_org_membership", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, orgMembershipModelFromClient(m))...)
}

func (r *orgMembershipResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state orgMembershipResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	m, err := r.client.GetOrgMembership(ctx, state.OrganizationID.ValueString(), state.UserID.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_org_membership", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, orgMembershipModelFromClient(m))...)
}

func (r *orgMembershipResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError(
		"kurra_org_membership does not support in-place update",
		"every attribute forces resource replacement, so this codepath should be unreachable; please report this as a bug.",
	)
}

func (r *orgMembershipResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state orgMembershipResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteOrgMembership(ctx, state.OrganizationID.ValueString(), state.UserID.ValueString())
	if err != nil && !kurraclient.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting kurra_org_membership", err.Error())
	}
}

func (r *orgMembershipResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := splitImportID(req.ID, 2)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Import Identifier", `Expected import identifier of the form "organization_id/user_id", got: `+req.ID)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("user_id"), parts[1])...)
}

func orgMembershipModelFromClient(m *kurraclient.OrgMembership) orgMembershipResourceModel {
	return orgMembershipResourceModel{
		OrganizationID: types.StringValue(m.OrganizationID),
		UserID:         types.StringValue(m.UserID),
		Role:           types.StringValue(m.Role),
		CreatedAt:      types.StringValue(m.CreatedAt),
	}
}
