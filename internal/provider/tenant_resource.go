package provider

import (
	"context"
	"strings"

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
	_ resource.Resource                = &tenantResource{}
	_ resource.ResourceWithConfigure   = &tenantResource{}
	_ resource.ResourceWithImportState = &tenantResource{}
)

func NewTenantResource() resource.Resource {
	return &tenantResource{}
}

type tenantResource struct {
	client *kurraclient.Client
}

type tenantResourceModel struct {
	ID             types.String `tfsdk:"id"`
	OrganizationID types.String `tfsdk:"organization_id"`
	Name           types.String `tfsdk:"name"`
	Slug           types.String `tfsdk:"slug"`
	MaxUpstreams   types.Int64  `tfsdk:"max_upstreams"`
	CreatedAt      types.String `tfsdk:"created_at"`
	GrantCreator   types.String `tfsdk:"grant_creator"`
}

func (r *tenantResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tenant"
}

func (r *tenantResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a kurra tenant's lifecycle (create/rename/delete) within " +
			"an organization. Create, Update, and Delete all require a `provider \"kurra\"` " +
			"token belonging to a tenant within `organization_id`, because kurra's plain tenant-scoped " +
			"rename endpoint is gated to a token that already belongs to that exact tenant, " +
			"which doesn't work for creating a tenant that doesn't exist yet, so this resource " +
			"always goes through the organization-scoped endpoints instead. Destroying a tenant is a soft " +
			"delete on kurra: its data is kept and it can be restored through the API, but its tokens and " +
			"sessions stop working at once, and kurra refuses to delete the tenant the calling token itself belongs to.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The id of the organization this tenant belongs to.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The tenant's display name. Mutable in place.",
			},
			"slug": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "The tenant's URL-safe identifier: lowercase letters, digits and inner hyphens, " +
					"at most 63 characters. Omitted, kurra derives one from `name` with a random suffix. " +
					"Immutable after creation; kurra's rename endpoint only ever accepts a new name, never a new slug.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()},
			},
			"grant_creator": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "A system role (`admin`, `security_manager`, `publisher`, `reader` or `auditor`) " +
					"to add the calling user to the new tenant with, in the same request. The caller must hold " +
					"every permission of the role, and the grant counts against the organization's seat limit. " +
					"Only used at creation: changing it later has no effect, and it is not recoverable on import.",
				Validators: []validator.String{stringvalidator.OneOf("admin", "security_manager", "publisher", "reader", "auditor")},
			},
			"max_upstreams": schema.Int64Attribute{
				Computed:            true,
				MarkdownDescription: "The tenant's upstream quota.",
			},
			"created_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "RFC 3339 creation timestamp.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *tenantResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

func (r *tenantResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan tenantResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tenant, err := r.client.CreateTenant(ctx, plan.OrganizationID.ValueString(), plan.Name.ValueString(), plan.Slug.ValueString(), plan.GrantCreator.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error creating kurra_tenant", err.Error())
		return
	}

	model := tenantModelFromClient(tenant)
	model.GrantCreator = plan.GrantCreator // create-only; kurra does not echo it
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *tenantResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state tenantResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tenant, err := r.client.GetTenant(ctx, state.OrganizationID.ValueString(), state.ID.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_tenant", err.Error())
		return
	}

	model := tenantModelFromClient(tenant)
	model.GrantCreator = state.GrantCreator
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *tenantResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan tenantResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tenant, err := r.client.UpdateTenant(ctx, plan.OrganizationID.ValueString(), plan.ID.ValueString(), plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error updating kurra_tenant", err.Error())
		return
	}

	model := tenantModelFromClient(tenant)
	model.GrantCreator = plan.GrantCreator
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *tenantResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state tenantResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteTenant(ctx, state.OrganizationID.ValueString(), state.ID.ValueString())
	if err != nil && !kurraclient.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting kurra_tenant", err.Error())
	}
}

// ImportState accepts "<organization_id>/<tenant_id>": organization_id
// can't be derived from the tenant-scoped GET alone (tenancy.Tenant does
// carry organization_id in its response body, so a future version could
// drop the compound ID, but it is kept explicit for now since it's what Create's
// org-scoped requirement makes unambiguous to a user reading the import
// command).
func (r *tenantResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.SplitN(req.ID, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError(
			"Unexpected Import Identifier",
			`Expected import identifier of the form "organization_id/tenant_id", got: `+req.ID,
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

func tenantModelFromClient(t *kurraclient.Tenant) tenantResourceModel {
	return tenantResourceModel{
		ID:             types.StringValue(t.ID),
		OrganizationID: types.StringValue(t.OrganizationID),
		Name:           types.StringValue(t.Name),
		Slug:           types.StringValue(t.Slug),
		MaxUpstreams:   types.Int64Value(int64(t.MaxUpstreams)),
		CreatedAt:      types.StringValue(t.CreatedAt),
	}
}
