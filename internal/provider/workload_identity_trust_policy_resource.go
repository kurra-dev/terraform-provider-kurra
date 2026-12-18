package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ resource.Resource                = &workloadIdentityTrustPolicyResource{}
	_ resource.ResourceWithConfigure   = &workloadIdentityTrustPolicyResource{}
	_ resource.ResourceWithImportState = &workloadIdentityTrustPolicyResource{}
	_ resource.ResourceWithModifyPlan  = &workloadIdentityTrustPolicyResource{}
)

func NewWorkloadIdentityTrustPolicyResource() resource.Resource {
	return &workloadIdentityTrustPolicyResource{}
}

type workloadIdentityTrustPolicyResource struct {
	client *kurraclient.Client
}

type workloadIdentityTrustPolicyResourceModel struct {
	ID             types.String `tfsdk:"id"`
	OrganizationID types.String `tfsdk:"organization_id"`
	Provider       types.String `tfsdk:"provider_name"`
	Repository     types.String `tfsdk:"repository"`
	Ref            types.String `tfsdk:"ref"`
	Environment    types.String `tfsdk:"environment"`
	TenantID       types.String `tfsdk:"tenant_id"`
	CreatedBy      types.String `tfsdk:"created_by"`
	CreatedAt      types.String `tfsdk:"created_at"`

	RepositoryID            types.String `tfsdk:"repository_id"`
	RepositoryOwnerID       types.String `tfsdk:"repository_owner_id"`
	ServicePrincipalID      types.String `tfsdk:"service_principal_id"`
	Permissions             types.Set    `tfsdk:"permissions"`
	RegistryScope           types.String `tfsdk:"registry_scope"`
	RegistryIDs             types.Set    `tfsdk:"registry_ids"`
	ServicePrincipalDeleted types.Bool   `tfsdk:"service_principal_deleted"`
}

func (r *workloadIdentityTrustPolicyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_workload_identity_trust_policy"
}

func (r *workloadIdentityTrustPolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lets a CI workload exchange its OIDC identity token for a short-lived " +
			"kurra API token, with no long-lived secret stored in CI (enterprise: requires the " +
			"`workload_identity` entitlement; management calls return 403 when unlicensed). A " +
			"trust policy maps a workload identity (`provider_name` + `repository`/`ref`/" +
			"`environment`) to a `kurra_service_principal` of one tenant: every token the " +
			"policy mints is owned by that principal, holds `permissions` (registry permissions " +
			"only, within the principal's role) and is limited by `registry_scope`/`registry_ids`. `repository` and `ref` accept an exact " +
			"string or a glob (`*`/`?`, `path.Match` syntax, never crossing a `/`); `environment` " +
			"is exact-match only. kurra rejects a policy identical to, or ambiguously overlapping " +
			"with, an existing one (409). The exchange endpoint itself is called by CI, not " +
			"Terraform, so it isn't modeled here. Everything but `provider_name` and `tenant_id` can be " +
			"changed in place; the scope fields are checked against the escalation rules again when one of " +
			"them changes. Requires the `workload_identity:write` and `service_principals:write` permissions " +
			"in `tenant_id`, which must be the calling token's current tenant (the `admin` tenant role holds both). " +
			"Overlap is checked across every tenant of the organization, since an exchange matches across it.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The organization `tenant_id` belongs to.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"provider_name": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "The CI provider whose OIDC tokens this policy trusts, e.g. " +
					"`github_actions`, `gitlab_ci`, `bitbucket_pipelines`, `buildkite`, `circleci`. " +
					"kurra validates it against its registered providers. (Named `provider_name` " +
					"because `provider` is reserved by Terraform for resource meta-arguments.)",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"repository": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Repository/project the workload runs in. Exact string or glob.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"ref": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Git ref the workload runs on, e.g. `refs/heads/main`. Exact string or glob.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"environment": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Deployment environment (GitHub Actions `environment:`). Exact match only; empty means unconstrained.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"tenant_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The tenant that holds the policy and that the minted token is scoped to. Must be the calling token's current tenant.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"service_principal_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The service principal (of `tenant_id`) that owns every token the policy mints.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"permissions": schema.SetAttribute{
				Required:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Registry permission keys every minted token holds; each must be held by the caller and granted by the service principal's role.",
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
				MarkdownDescription: "Registries the minted tokens reach when `registry_scope` is `selected`.",
				PlanModifiers:       []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
			},
			"repository_id": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "GitHub Actions only: the repository's immutable numeric id. Left empty, an " +
					"exact-repository policy records it on first use.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"repository_owner_id": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "GitHub Actions only: the repository owner's immutable numeric id.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"service_principal_deleted": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "True once the service principal has been deleted; the policy then never matches and can only be deleted.",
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

func (r *workloadIdentityTrustPolicyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

func (r *workloadIdentityTrustPolicyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan workloadIdentityTrustPolicyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in := kurraclient.WorkloadIdentityTrustPolicyInput{
		Provider:           plan.Provider.ValueString(),
		Repository:         plan.Repository.ValueString(),
		Ref:                plan.Ref.ValueString(),
		Environment:        plan.Environment.ValueString(),
		RepositoryID:       plan.RepositoryID.ValueString(),
		RepositoryOwnerID:  plan.RepositoryOwnerID.ValueString(),
		TenantID:           plan.TenantID.ValueString(),
		ServicePrincipalID: plan.ServicePrincipalID.ValueString(),
		RegistryScope:      plan.RegistryScope.ValueString(),
	}
	in.Permissions = stringSetElements(ctx, plan.Permissions, &resp.Diagnostics)
	in.RegistryIDs = stringSetElements(ctx, plan.RegistryIDs, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	p, err := r.client.CreateWorkloadIdentityTrustPolicy(ctx, in)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Error creating kurra_workload_identity_trust_policy", err, map[string]path.Path{
			"provider": path.Root("provider_name"),
		})
		return
	}

	model, diags := workloadIdentityTrustPolicyModelFromClient(p)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *workloadIdentityTrustPolicyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state workloadIdentityTrustPolicyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	p, err := r.client.GetWorkloadIdentityTrustPolicy(ctx, state.TenantID.ValueString(), state.ID.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_workload_identity_trust_policy", err.Error())
		return
	}

	model, diags := workloadIdentityTrustPolicyModelFromClient(p)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

// ModifyPlan: kurra drops the repository/owner id binding when the repository
// changes and the ids are not sent (they belong to the old repository), and
// an exact-repository policy records new ones on first use. So when the
// repository changes and the configuration does not pin the ids, plan them as
// unknown rather than carrying the old ones forward.
func (r *workloadIdentityTrustPolicyResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var plan, state, config workloadIdentityTrustPolicyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || plan.Repository.Equal(state.Repository) {
		return
	}
	if config.RepositoryID.IsNull() {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("repository_id"), types.StringUnknown())...)
	}
	if config.RepositoryOwnerID.IsNull() {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("repository_owner_id"), types.StringUnknown())...)
	}
}

func (r *workloadIdentityTrustPolicyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state workloadIdentityTrustPolicyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in := kurraclient.WorkloadIdentityTrustPolicyUpdate{
		Repository:         plan.Repository.ValueString(),
		Ref:                plan.Ref.ValueString(),
		Environment:        plan.Environment.ValueString(),
		RepositoryID:       plan.RepositoryID.ValueString(), // unknown (a repository change) sends "": unbind
		RepositoryOwnerID:  plan.RepositoryOwnerID.ValueString(),
		ServicePrincipalID: plan.ServicePrincipalID.ValueString(),
		RegistryScope:      plan.RegistryScope.ValueString(),
		Permissions:        stringSetElements(ctx, plan.Permissions, &resp.Diagnostics),
		RegistryIDs:        stringSetElements(ctx, plan.RegistryIDs, &resp.Diagnostics),
	}
	if resp.Diagnostics.HasError() {
		return
	}

	p, err := r.client.UpdateWorkloadIdentityTrustPolicy(ctx, state.TenantID.ValueString(), state.ID.ValueString(), in)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Error updating kurra_workload_identity_trust_policy", err, map[string]path.Path{
			"service_principal_id": path.Root("service_principal_id"),
		})
		return
	}

	model, diags := workloadIdentityTrustPolicyModelFromClient(p)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *workloadIdentityTrustPolicyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state workloadIdentityTrustPolicyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteWorkloadIdentityTrustPolicy(ctx, state.TenantID.ValueString(), state.ID.ValueString())
	if err != nil && !kurraclient.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting kurra_workload_identity_trust_policy", err.Error())
	}
}

func (r *workloadIdentityTrustPolicyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := splitImportID(req.ID, 2)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Import Identifier", `Expected import identifier of the form "tenant_id/policy_id", got: `+req.ID)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("tenant_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

func workloadIdentityTrustPolicyModelFromClient(p *kurraclient.WorkloadIdentityTrustPolicy) (workloadIdentityTrustPolicyResourceModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	permissions, d := types.SetValueFrom(context.Background(), types.StringType, p.Permissions)
	diags.Append(d...)
	registryIDs, d := types.SetValueFrom(context.Background(), types.StringType, p.RegistryIDs)
	diags.Append(d...)
	return workloadIdentityTrustPolicyResourceModel{
		ID:                      types.StringValue(p.ID),
		OrganizationID:          types.StringValue(p.OrganizationID),
		Provider:                types.StringValue(p.Provider),
		Repository:              types.StringValue(p.Repository),
		Ref:                     types.StringValue(p.Ref),
		Environment:             types.StringValue(p.Environment),
		TenantID:                types.StringValue(p.TenantID),
		RepositoryID:            types.StringValue(p.RepositoryID),
		RepositoryOwnerID:       types.StringValue(p.RepositoryOwnerID),
		ServicePrincipalID:      types.StringValue(p.ServicePrincipalID),
		Permissions:             permissions,
		RegistryScope:           types.StringValue(p.RegistryScope),
		RegistryIDs:             registryIDs,
		ServicePrincipalDeleted: types.BoolValue(p.ServicePrincipalDeleted),
		CreatedBy:               types.StringValue(p.CreatedBy),
		CreatedAt:               types.StringValue(p.CreatedAt),
	}, diags
}
