package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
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
	_ resource.Resource                = &tokenResource{}
	_ resource.ResourceWithConfigure   = &tokenResource{}
	_ resource.ResourceWithImportState = &tokenResource{}
)

func NewTokenResource() resource.Resource {
	return &tokenResource{}
}

type tokenResource struct {
	client *kurraclient.Client
}

type tokenResourceModel struct {
	ID            types.String `tfsdk:"id"`
	TenantID      types.String `tfsdk:"tenant_id"`
	Name          types.String `tfsdk:"name"`
	Role          types.String `tfsdk:"role"`
	Permissions   types.Set    `tfsdk:"permissions"`
	RegistryIDs   types.Set    `tfsdk:"registry_ids"`
	ExpiresInDays types.Int64  `tfsdk:"expires_in_days"`
	NeverExpires  types.Bool   `tfsdk:"never_expires"`
	ExpiresAt     types.String `tfsdk:"expires_at"`
	Plaintext     types.String `tfsdk:"plaintext"`
	CreatedAt     types.String `tfsdk:"created_at"`
	CreatedBy     types.String `tfsdk:"created_by"`
}

func (r *tokenResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_token"
}

func (r *tokenResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Mints a personal kurra API token for the user the provider's own token is " +
			"attributed to, in that token's current tenant (kurra's `POST /me/tokens`). For a machine " +
			"identity that outlives any person, use `kurra_service_principal_token` instead. The calling " +
			"token needs the `tokens:write` permission, and may only grant permissions it holds itself. " +
			"`plaintext` is returned exactly once, in the response to the create call that mints it; kurra " +
			"never persists it and no read path can recover it afterward, including `terraform import` and " +
			"drift refresh. `plaintext` is deliberately a plain `Sensitive` attribute rather than " +
			"`WriteOnly`: `WriteOnly` models a config-supplied secret Terraform never stores, but this value " +
			"is server-generated and *does* need to reach state once, at creation, for the caller to " +
			"actually use it. kurra has no update/rotate endpoint, so every attribute forces replacement.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"tenant_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The tenant the token was minted in: the calling token's current tenant.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"role": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The role the token's owner holds in its tenant. Informational: the token holds exactly `permissions`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"permissions": schema.SetAttribute{
				Required:    true,
				ElementType: types.StringType,
				MarkdownDescription: "Permission keys the token holds (see `data.kurra_permissions`): at least one, and " +
					"each must be held by the caller. Effective access is also bounded by the owner's live permissions.",
				Validators:    []validator.Set{setvalidator.SizeAtLeast(1)},
				PlanModifiers: []planmodifier.Set{setplanmodifier.RequiresReplace()},
			},
			"registry_ids": schema.SetAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				MarkdownDescription: "Limits the token to these registries, which then may only be given registry " +
					"permissions. Empty means every registry of the tenant, including ones created later.",
				PlanModifiers: []planmodifier.Set{setplanmodifier.RequiresReplace(), setplanmodifier.UseStateForUnknown()},
			},
			"expires_in_days": schema.Int64Attribute{
				Optional: true,
				MarkdownDescription: "Lifetime in days, at most the effective maximum token lifetime when one is set. " +
					"Omitted (and without `never_expires`), kurra uses 90 days or the maximum when lower. Not returned " +
					"by kurra; see `expires_at`.",
				Validators: []validator.Int64{
					int64validator.AtLeast(1),
					int64validator.ConflictsWith(path.MatchRoot("never_expires")),
				},
				PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"never_expires": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "Mint a token that does not expire. Refused while a maximum token lifetime is set. Not returned by kurra.",
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
			},
			"expires_at": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"plaintext": schema.StringAttribute{
				Computed:            true,
				Sensitive:           true,
				MarkdownDescription: "The bearer token value. Only ever populated by this resource's create; blank on refresh or import.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created_at": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created_by": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *tokenResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

func (r *tokenResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan tokenResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in := kurraclient.CreateTokenInput{
		Name:          plan.Name.ValueString(),
		ExpiresInDays: int(plan.ExpiresInDays.ValueInt64()),
		NeverExpires:  plan.NeverExpires.ValueBool(),
		Permissions:   stringSetElements(ctx, plan.Permissions, &resp.Diagnostics),
		RegistryIDs:   stringSetElements(ctx, plan.RegistryIDs, &resp.Diagnostics),
	}
	if resp.Diagnostics.HasError() {
		return
	}

	tok, err := r.client.CreateToken(ctx, in)
	if err != nil {
		resp.Diagnostics.AddError("Error creating kurra_token", err.Error())
		return
	}

	model, diags := tokenModelFromClient(tok)
	resp.Diagnostics.Append(diags...)
	// kurra never echoes the requested lifetime inputs back; keep the configured values.
	model.ExpiresInDays = plan.ExpiresInDays
	model.NeverExpires = plan.NeverExpires
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

// Read leaves Plaintext untouched from prior state (via
// tokenModelFromClient never setting it, because GetToken's result never carries
// it; see internal/client/token.go) rather than blanking it, so a token
// created by this same apply keeps its plaintext visible in state for the
// rest of that run; a token picked up by `terraform import`, by contrast,
// starts with an empty plaintext and stays that way, which is correct, as
// there is no way to recover it after the fact.
func (r *tokenResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state tokenResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tok, err := r.client.GetToken(ctx, state.ID.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_token", err.Error())
		return
	}

	model, diags := tokenModelFromClient(tok)
	resp.Diagnostics.Append(diags...)
	model.ExpiresInDays = state.ExpiresInDays
	model.NeverExpires = state.NeverExpires
	model.Plaintext = state.Plaintext
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *tokenResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError(
		"kurra_token does not support in-place update",
		"every attribute forces resource replacement, so this codepath should be unreachable; please report this as a bug.",
	)
}

func (r *tokenResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state tokenResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteToken(ctx, state.ID.ValueString())
	if err != nil && !kurraclient.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting kurra_token", err.Error())
	}
}

// ImportState takes the token's id and cannot recover Plaintext (see this
// resource's schema description). testacc for this resource must use
// ImportStateVerifyIgnore: []string{"plaintext"}, a structural API
// limitation, not a test gap to close.
func (r *tokenResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func tokenModelFromClient(t *kurraclient.Token) (tokenResourceModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	permissions, d := types.SetValueFrom(context.Background(), types.StringType, t.Permissions)
	diags.Append(d...)
	registryIDs, d := types.SetValueFrom(context.Background(), types.StringType, t.RegistryIDs)
	diags.Append(d...)
	model := tokenResourceModel{
		ID:          types.StringValue(t.ID),
		TenantID:    types.StringValue(t.TenantID),
		Name:        types.StringValue(t.Name),
		Role:        types.StringValue(t.Role),
		CreatedAt:   types.StringValue(t.CreatedAt),
		Permissions: permissions,
		RegistryIDs: registryIDs,
		ExpiresAt:   types.StringValue(t.ExpiresAt),
	}
	if t.Plaintext != "" {
		model.Plaintext = types.StringValue(t.Plaintext)
	}
	if t.CreatedBy != "" {
		model.CreatedBy = types.StringValue(t.CreatedBy)
	}
	return model, diags
}
