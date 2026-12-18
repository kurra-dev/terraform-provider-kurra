package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/float64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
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
	_ resource.Resource                = &upstreamCredentialResource{}
	_ resource.ResourceWithConfigure   = &upstreamCredentialResource{}
	_ resource.ResourceWithImportState = &upstreamCredentialResource{}
)

var upstreamCredentialFieldPaths = map[string]path.Path{
	"name":              path.Root("name"),
	"description":       path.Root("description"),
	"scheme":            path.Root("scheme"),
	"username":          path.Root("username"),
	"secret":            path.Root("secret"),
	"allowed_upstreams": path.Root("allowed_upstreams"),

	"upstream_rate_limit.requests_per_second": path.Root("upstream_rate_limit").AtName("requests_per_second"),
	"upstream_rate_limit.burst":               path.Root("upstream_rate_limit").AtName("burst"),
}

func NewUpstreamCredentialResource() resource.Resource {
	return &upstreamCredentialResource{}
}

type upstreamCredentialResource struct {
	client *kurraclient.Client
}

// upstreamCredentialResourceModel deliberately never populates Secret from
// kurra: it is write-only and refreshed state must keep it null.
type upstreamCredentialResourceModel struct {
	ID            types.String `tfsdk:"id"`
	TenantID      types.String `tfsdk:"tenant_id"`
	Name          types.String `tfsdk:"name"`
	Description   types.String `tfsdk:"description"`
	Scheme        types.String `tfsdk:"scheme"`
	Username      types.String `tfsdk:"username"`
	Secret        types.String `tfsdk:"secret"`
	SecretVersion types.String `tfsdk:"secret_version"`
	// AllowedUpstreams are the upstream URL prefixes the credential may be sent to.
	AllowedUpstreams  types.Set               `tfsdk:"allowed_upstreams"`
	UpstreamRateLimit *upstreamRateLimitModel `tfsdk:"upstream_rate_limit"`
	CreatedAt         types.String            `tfsdk:"created_at"`
	UpdatedAt         types.String            `tfsdk:"updated_at"`
}

type upstreamRateLimitModel struct {
	RequestsPerSecond types.Float64 `tfsdk:"requests_per_second"`
	Burst             types.Int64   `tfsdk:"burst"`
}

// input maps the planned limit; an unknown burst (left to kurra's default)
// is not sent.
func (m *upstreamRateLimitModel) input() *kurraclient.UpstreamRateLimitInput {
	if m == nil {
		return nil
	}
	in := &kurraclient.UpstreamRateLimitInput{RequestsPerSecond: m.RequestsPerSecond.ValueFloat64()}
	if !m.Burst.IsNull() && !m.Burst.IsUnknown() {
		b := int(m.Burst.ValueInt64())
		in.Burst = &b
	}
	return in
}

func (r *upstreamCredentialResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_upstream_credential"
}

func (r *upstreamCredentialResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a named, tenant-wide credential that mirror registries " +
			"(`kurra_registry` with `kind = \"mirror\"`) reference through `upstream_credential_id` " +
			"to authenticate to their upstream. It replaces the per-ecosystem `kurra_credential` " +
			"of earlier kurra versions. kurra never returns a credential's secret on any read " +
			"path, so `secret` is a write-only attribute (requires Terraform CLI >= 1.11) and " +
			"drift on its value can't be detected: to rotate it, change `secret` *and* bump " +
			"`secret_version`. kurra refuses to delete a credential a registry still references. " +
			"Requires a `provider \"kurra\"` token belonging to this exact tenant.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"tenant_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required: true,
			},
			"description": schema.StringAttribute{
				Optional: true,
			},
			"scheme": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "`bearer`, `basic`, or `raw`.",
				Validators:          []validator.String{stringvalidator.OneOf("bearer", "basic", "raw")},
			},
			"username": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "`basic` scheme only.",
			},
			"secret": schema.StringAttribute{
				Required:  true,
				WriteOnly: true,
				Sensitive: true,
				MarkdownDescription: "The bearer token, basic-auth password, or raw auth header " +
					"value, depending on `scheme`. Never stored in state or returned by kurra on any read.",
			},
			"secret_version": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "An arbitrary value (e.g. `\"2\"`) you change whenever you change " +
					"`secret`, since Terraform can't see changes to a write-only attribute. Any change " +
					"here makes the next apply send the current `secret` to kurra.",
			},
			"allowed_upstreams": schema.SetAttribute{
				Required:    true,
				ElementType: types.StringType,
				MarkdownDescription: "The upstream URL prefixes the credential may be sent to (1 to 25; " +
					"`http` or `https`, no user info, query or fragment), e.g. `https://registry.npmjs.org/`. " +
					"kurra refuses to attach the credential to a mirror whose upstream is outside this list.",
				Validators: []validator.Set{setvalidator.SizeBetween(1, 25)},
			},
			"upstream_rate_limit": schema.SingleNestedAttribute{
				Optional: true,
				MarkdownDescription: "Caps the calls kurra makes with this credential, from every mirror that uses it, " +
					"artifact fetches and metadata reads together, for example to stay under an upstream's " +
					"per-account quota. It only lowers what kurra sends. Omitted, the credential has no cap of " +
					"its own; removing it removes the cap.",
				Attributes: map[string]schema.Attribute{
					"requests_per_second": schema.Float64Attribute{
						Required: true,
						MarkdownDescription: "The sustained rate: more than 0, at most 10000, fractions allowed " +
							"(`0.5` is one call every two seconds).",
						Validators: []validator.Float64{float64validator.Between(0.0001, 10000)},
					},
					"burst": schema.Int64Attribute{
						Optional: true,
						Computed: true,
						MarkdownDescription: "How many calls may go at once after a quiet spell, 1 to 10000. " +
							"Omitted, kurra uses `requests_per_second` rounded up.",
						Validators: []validator.Int64{int64validator.Between(1, 10000)},
					},
				},
			},
			"created_at": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_at": schema.StringAttribute{
				Computed: true,
			},
		},
	}
}

func (r *upstreamCredentialResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

// Create and Update read Secret from req.Config, not req.Plan: a
// write-only attribute's planned value is always null.
func (r *upstreamCredentialResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config upstreamCredentialResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	allowed := stringSetElements(ctx, plan.AllowedUpstreams, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	cred, err := r.client.CreateUpstreamCredential(ctx, plan.TenantID.ValueString(), kurraclient.CreateUpstreamCredentialInput{
		Name:              plan.Name.ValueString(),
		Description:       plan.Description.ValueString(),
		Scheme:            plan.Scheme.ValueString(),
		Username:          plan.Username.ValueString(),
		Secret:            config.Secret.ValueString(),
		AllowedUpstreams:  allowed,
		UpstreamRateLimit: plan.UpstreamRateLimit.input(),
	})
	if err != nil {
		addAPIError(&resp.Diagnostics, "Error creating kurra_upstream_credential", err, upstreamCredentialFieldPaths)
		return
	}

	model, diags := upstreamCredentialModelFromClient(ctx, cred)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	model.SecretVersion = plan.SecretVersion
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *upstreamCredentialResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state upstreamCredentialResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	cred, err := r.client.GetUpstreamCredential(ctx, state.TenantID.ValueString(), state.ID.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_upstream_credential", err.Error())
		return
	}

	model, diags := upstreamCredentialModelFromClient(ctx, cred)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	model.SecretVersion = state.SecretVersion
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *upstreamCredentialResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, config upstreamCredentialResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// PATCH leaves nil fields alone, so an attribute removed from the
	// config is cleared by sending an explicit empty string. The secret is
	// always re-sent: it is write-only, so the config is the only source,
	// and sending the same value again changes nothing.
	description := plan.Description.ValueString()
	username := plan.Username.ValueString()
	allowed := stringSetElements(ctx, plan.AllowedUpstreams, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	cred, err := r.client.UpdateUpstreamCredential(ctx, plan.TenantID.ValueString(), plan.ID.ValueString(), kurraclient.UpdateUpstreamCredentialInput{
		Name:             plan.Name.ValueStringPointer(),
		Description:      &description,
		Scheme:           plan.Scheme.ValueStringPointer(),
		Username:         &username,
		Secret:           config.Secret.ValueStringPointer(),
		AllowedUpstreams: &allowed,
		// Always sent, like every other field: a removed block clears the cap.
		UpstreamRateLimit:      plan.UpstreamRateLimit.input(),
		ClearUpstreamRateLimit: plan.UpstreamRateLimit == nil,
	})
	if err != nil {
		addAPIError(&resp.Diagnostics, "Error updating kurra_upstream_credential", err, upstreamCredentialFieldPaths)
		return
	}

	model, diags := upstreamCredentialModelFromClient(ctx, cred)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	model.SecretVersion = plan.SecretVersion
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *upstreamCredentialResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state upstreamCredentialResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteUpstreamCredential(ctx, state.TenantID.ValueString(), state.ID.ValueString())
	if err != nil && !kurraclient.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting kurra_upstream_credential", err.Error())
	}
}

// ImportState cannot recover Secret; acceptance tests for this resource
// must use ImportStateVerifyIgnore: []string{"secret", "secret_version"}.
func (r *upstreamCredentialResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := splitImportID(req.ID, 2)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Import Identifier", `Expected import identifier of the form "tenant_id/credential_id", got: `+req.ID)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("tenant_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

func upstreamCredentialModelFromClient(ctx context.Context, cr *kurraclient.UpstreamCredential) (upstreamCredentialResourceModel, diag.Diagnostics) {
	allowed, diags := types.SetValueFrom(ctx, types.StringType, cr.AllowedUpstreams)
	model := upstreamCredentialResourceModel{
		ID:               types.StringValue(cr.ID),
		TenantID:         types.StringValue(cr.TenantID),
		Name:             types.StringValue(cr.Name),
		Scheme:           types.StringValue(cr.Scheme),
		Secret:           types.StringNull(),
		AllowedUpstreams: allowed,
		CreatedAt:        types.StringValue(cr.CreatedAt),
		UpdatedAt:        types.StringValue(cr.UpdatedAt),
	}
	if cr.Description != "" {
		model.Description = types.StringValue(cr.Description)
	}
	if cr.Username != "" {
		model.Username = types.StringValue(cr.Username)
	}
	if l := cr.UpstreamRateLimit; l != nil {
		model.UpstreamRateLimit = &upstreamRateLimitModel{
			RequestsPerSecond: types.Float64Value(l.RequestsPerSecond),
			Burst:             types.Int64Value(int64(l.Burst)),
		}
	}
	return model, diags
}
