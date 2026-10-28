package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ resource.Resource                = &licensePolicyResource{}
	_ resource.ResourceWithConfigure   = &licensePolicyResource{}
	_ resource.ResourceWithImportState = &licensePolicyResource{}
)

func NewLicensePolicyResource() resource.Resource {
	return &licensePolicyResource{}
}

type licensePolicyResource struct {
	client *kurraclient.Client
}

type licensePolicyResourceModel struct {
	TenantID    types.String `tfsdk:"tenant_id"`
	Mode        types.String `tfsdk:"mode"`
	Expressions types.Set    `tfsdk:"expressions"`
	// UnknownAction is what happens to a package whose license cannot be read.
	UnknownAction types.String `tfsdk:"unknown_action"`
	UpdatedBy     types.String `tfsdk:"updated_by"`
	UpdatedAt     types.String `tfsdk:"updated_at"`
}

func (r *licensePolicyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_license_policy"
}

func (r *licensePolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a tenant's SPDX license allow/deny policy (enterprise: " +
			"the `license_compliance` entitlement gates enforcement; fails open when unlicensed). " +
			"One per tenant (a `PUT`/`GET`/`DELETE` singleton), same shape as " +
			"`kurra_tenant_settings`/`kurra_org_settings` but with a typed schema instead of a " +
			"raw JSON map. Each entry in `expressions` must be a real SPDX license expression " +
			"string, validated server-side.",
		Attributes: map[string]schema.Attribute{
			"tenant_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"mode": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "`allow` (only `expressions` are permitted) or `deny` (only `expressions` are blocked).",
				Validators:          []validator.String{stringvalidator.OneOf("allow", "deny")},
			},
			"expressions": schema.SetAttribute{
				Required:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "SPDX license expressions, e.g. `\"MIT\"`, `\"GPL-3.0-only\"`. One license per item (no `AND`/`OR`); matching ignores letter case.",
			},
			"unknown_action": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString("block"),
				MarkdownDescription: "What happens to a package whose license cannot be read or is not a license kurra " +
					"understands: `block` (the default) or `allow`.",
				Validators: []validator.String{stringvalidator.OneOf("block", "allow")},
			},
			"updated_by": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Id of the user who last set this policy; empty if not attributed.",
			},
			"updated_at": schema.StringAttribute{
				Computed: true,
			},
		},
	}
}

func (r *licensePolicyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

func (r *licensePolicyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.upsert(ctx, req.Plan, &resp.State, &resp.Diagnostics, "Error creating kurra_license_policy")
}

func (r *licensePolicyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.upsert(ctx, req.Plan, &resp.State, &resp.Diagnostics, "Error updating kurra_license_policy")
}

// upsert backs both Create and Update: kurra's PUT is a true idempotent
// upsert, same reasoning as kurra_bucket's shared implementation.
func (r *licensePolicyResource) upsert(ctx context.Context, plan tfsdk.Plan, state *tfsdk.State, diags *diag.Diagnostics, errSummary string) {
	var planModel licensePolicyResourceModel
	diags.Append(plan.Get(ctx, &planModel)...)
	if diags.HasError() {
		return
	}

	var expressions []string
	diags.Append(planModel.Expressions.ElementsAs(ctx, &expressions, false)...)
	if diags.HasError() {
		return
	}

	p, err := r.client.SetLicensePolicy(ctx, planModel.TenantID.ValueString(), planModel.Mode.ValueString(), planModel.UnknownAction.ValueString(), expressions)
	if err != nil {
		diags.AddError(errSummary, err.Error())
		return
	}

	model, modelDiags := licensePolicyModelFromClient(ctx, p)
	diags.Append(modelDiags...)
	if diags.HasError() {
		return
	}
	diags.Append(state.Set(ctx, model)...)
}

func (r *licensePolicyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state licensePolicyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	p, err := r.client.GetLicensePolicy(ctx, state.TenantID.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_license_policy", err.Error())
		return
	}

	model, diags := licensePolicyModelFromClient(ctx, p)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *licensePolicyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state licensePolicyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteLicensePolicy(ctx, state.TenantID.ValueString())
	if err != nil && !kurraclient.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting kurra_license_policy", err.Error())
	}
}

func (r *licensePolicyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("tenant_id"), req, resp)
}

func licensePolicyModelFromClient(ctx context.Context, p *kurraclient.LicensePolicy) (licensePolicyResourceModel, diag.Diagnostics) {
	expressions, diags := types.SetValueFrom(ctx, types.StringType, p.Expressions)
	model := licensePolicyResourceModel{
		TenantID:      types.StringValue(p.TenantID),
		Mode:          types.StringValue(p.Mode),
		Expressions:   expressions,
		UnknownAction: types.StringValue(p.UnknownAction),
		UpdatedAt:     types.StringValue(p.UpdatedAt),
	}
	if p.UpdatedBy != "" {
		model.UpdatedBy = types.StringValue(p.UpdatedBy)
	}
	return model, diags
}
