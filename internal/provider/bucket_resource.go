package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ resource.Resource                = &bucketResource{}
	_ resource.ResourceWithConfigure   = &bucketResource{}
	_ resource.ResourceWithImportState = &bucketResource{}
)

// bucketFieldPaths maps kurra's putBucketRequest field names (as they
// appear in a validation_error's FieldError.Field) to this resource's
// schema attribute paths (see addAPIError).
var bucketFieldPaths = map[string]path.Path{
	"bucket":                 path.Root("bucket"),
	"region":                 path.Root("region"),
	"auth_mode":              path.Root("auth_mode"),
	"role_arn":               path.Root("role_arn"),
	"access_key_id":          path.Root("access_key_id"),
	"secret_access_key":      path.Root("secret_access_key"),
	"endpoint":               path.Root("endpoint"),
	"public_endpoint":        path.Root("public_endpoint"),
	"allow_private_endpoint": path.Root("allow_private_endpoint"),
}

func NewBucketResource() resource.Resource {
	return &bucketResource{}
}

type bucketResource struct {
	client *kurraclient.Client
}

type bucketResourceModel struct {
	TenantID             types.String `tfsdk:"tenant_id"`
	Bucket               types.String `tfsdk:"bucket"`
	Region               types.String `tfsdk:"region"`
	AuthMode             types.String `tfsdk:"auth_mode"`
	Endpoint             types.String `tfsdk:"endpoint"`
	ForcePathStyle       types.Bool   `tfsdk:"force_path_style"`
	RoleARN              types.String `tfsdk:"role_arn"`
	ExternalID           types.String `tfsdk:"external_id"`
	AccessKeyID          types.String `tfsdk:"access_key_id"`
	SecretAccessKey      types.String `tfsdk:"secret_access_key"`
	CreatedAt            types.String `tfsdk:"created_at"`
	TrustPolicy          types.String `tfsdk:"trust_policy"`
	BucketPolicy         types.String `tfsdk:"bucket_policy"`
	PublicEndpoint       types.String `tfsdk:"public_endpoint"`
	AllowPrivateEndpoint types.Bool   `tfsdk:"allow_private_endpoint"`
	CanPresign           types.Bool   `tfsdk:"can_presign"`
	HasContent           types.Bool   `tfsdk:"has_content"`
}

func (r *bucketResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_bucket"
}

func (r *bucketResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a tenant's own S3-compatible bucket. One per tenant: " +
			"`tenant_id` is this resource's whole identity, matching kurra's `PUT " +
			"/tenants/{tenant_id}/bucket` idempotent-upsert endpoint. Unlike every other " +
			"resource, this one supports genuine in-place update.\n\n" +
			"`auth_mode = \"static\"` (any S3-compatible endpoint, with a long-lived access key) " +
			"requires `access_key_id`/`secret_access_key`; `auth_mode = \"assume_role\"` (real " +
			"AWS, cross-account STS, no long-lived secret) requires `role_arn` and returns " +
			"`trust_policy`/`bucket_policy` documents to paste into the tenant's own AWS account. " +
			"kurra validates the combination server-side; mismatched fields for the chosen mode " +
			"surface as a Terraform error on the relevant attribute. Requires a " +
			"`provider \"kurra\"` token belonging to this exact tenant.",
		Attributes: map[string]schema.Attribute{
			"tenant_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"bucket": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The bucket's own name.",
			},
			"region": schema.StringAttribute{
				Required: true,
			},
			"auth_mode": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "`static` or `assume_role`.",
				Validators:          []validator.String{stringvalidator.OneOf("static", "assume_role")},
			},
			"endpoint": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "`static` mode only: a custom S3-compatible endpoint " +
					"(MinIO/RustFS/etc.); blank means real AWS.",
			},
			"public_endpoint": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Both auth modes: the address presigned URLs are signed for, " +
					"when clients reach the bucket differently than kurra does (e.g. kurra talks " +
					"to `endpoint` over a private network, but clients use a public URL through an " +
					"ingress that keeps the Host header and path); blank means presign against " +
					"`endpoint` itself (AWS's regional endpoint when that is blank too).",
			},
			"allow_private_endpoint": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
				MarkdownDescription: "`static` mode only, organization-owner permission required: " +
					"permit `endpoint` to resolve to a private (RFC1918) address. kurra rejects a " +
					"private-resolving `endpoint` unless this is set and the caller's token belongs " +
					"to an organization owner.",
			},
			"can_presign": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Whether this storage can mint presigned URLs, which a registry's `delivery_mode = \"redirect\"` needs.",
			},
			"has_content": schema.BoolAttribute{
				Computed: true,
				MarkdownDescription: "Whether the tenant has stored anything yet. Once it has, `bucket` can't " +
					"change and the bucket config can't be deleted.",
			},
			"force_path_style": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "`static` mode only: required by most self-hosted S3-compatible backends.",
			},
			"role_arn": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "`assume_role` mode only: the tenant's own IAM role, pre-created in their AWS account.",
			},
			"external_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`assume_role` mode only: kurra-generated, not caller-supplied.",
				// No UseStateForUnknown: it is null in static mode, and kurra generates it
				// when the bucket switches to assume_role, so the plan must leave it unknown.
			},
			"access_key_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "`static` mode only. Not secret, so safe to read back.",
			},
			"secret_access_key": schema.StringAttribute{
				Optional:            true,
				WriteOnly:           true,
				Sensitive:           true,
				MarkdownDescription: "`static` mode only. Never stored in state or returned by kurra on any read.",
			},
			"created_at": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"trust_policy": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`assume_role` mode only: paste as `role_arn`'s trust policy.",
			},
			"bucket_policy": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`assume_role` mode only: paste as the bucket's own bucket policy.",
			},
		},
	}
}

func (r *bucketResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

func (r *bucketResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.upsert(ctx, req.Plan, req.Config, &resp.State, &resp.Diagnostics, "Error creating kurra_bucket")
}

func (r *bucketResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.upsert(ctx, req.Plan, req.Config, &resp.State, &resp.Diagnostics, "Error updating kurra_bucket")
}

// upsert backs both Create and Update: kurra's PUT is a true idempotent
// upsert, so both resource lifecycle steps are the same API call. plan
// and config share the identical tfsdk.Plan/tfsdk.Config types across
// resource.CreateRequest and resource.UpdateRequest, which is what makes
// a single shared implementation possible here.
func (r *bucketResource) upsert(ctx context.Context, plan tfsdk.Plan, config tfsdk.Config, state *tfsdk.State, diags *diag.Diagnostics, errSummary string) {
	var planModel bucketResourceModel
	diags.Append(plan.Get(ctx, &planModel)...)
	if diags.HasError() {
		return
	}

	// secret_access_key is write-only: its planned value is always null,
	// only the raw config carries it at apply time (same reasoning as
	// credential_resource.go's Create).
	var configModel bucketResourceModel
	diags.Append(config.Get(ctx, &configModel)...)
	if diags.HasError() {
		return
	}

	b, err := r.client.SetBucket(ctx, planModel.TenantID.ValueString(), kurraclient.SetBucketInput{
		Bucket:               planModel.Bucket.ValueString(),
		Region:               planModel.Region.ValueString(),
		AuthMode:             planModel.AuthMode.ValueString(),
		Endpoint:             planModel.Endpoint.ValueString(),
		ForcePathStyle:       planModel.ForcePathStyle.ValueBool(),
		RoleARN:              planModel.RoleARN.ValueString(),
		AccessKeyID:          planModel.AccessKeyID.ValueString(),
		SecretAccessKey:      configModel.SecretAccessKey.ValueString(),
		PublicEndpoint:       planModel.PublicEndpoint.ValueString(),
		AllowPrivateEndpoint: planModel.AllowPrivateEndpoint.ValueBool(),
	})
	if err != nil {
		addAPIError(diags, errSummary, err, bucketFieldPaths)
		return
	}

	model := bucketModelFromClient(b)
	model.SecretAccessKey = types.StringNull() // write-only: never persisted, see schema description
	diags.Append(state.Set(ctx, model)...)
}

func (r *bucketResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state bucketResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	b, err := r.client.GetBucket(ctx, state.TenantID.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_bucket", err.Error())
		return
	}

	model := bucketModelFromClient(b)
	model.SecretAccessKey = types.StringNull()
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *bucketResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state bucketResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteBucket(ctx, state.TenantID.ValueString())
	if err != nil && !kurraclient.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting kurra_bucket", err.Error())
	}
}

func (r *bucketResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("tenant_id"), req, resp)
}

func bucketModelFromClient(b *kurraclient.Bucket) bucketResourceModel {
	model := bucketResourceModel{
		TenantID:             types.StringValue(b.TenantID),
		Bucket:               types.StringValue(b.Bucket),
		Region:               types.StringValue(b.Region),
		AuthMode:             types.StringValue(b.AuthMode),
		ForcePathStyle:       types.BoolValue(b.ForcePathStyle),
		CreatedAt:            types.StringValue(b.CreatedAt),
		AllowPrivateEndpoint: types.BoolValue(b.AllowPrivateEndpoint),
		CanPresign:           types.BoolValue(b.CanPresign),
		HasContent:           types.BoolValue(b.HasContent),
	}
	if b.Endpoint != "" {
		model.Endpoint = types.StringValue(b.Endpoint)
	}
	if b.PublicEndpoint != "" {
		model.PublicEndpoint = types.StringValue(b.PublicEndpoint)
	}
	if b.RoleARN != "" {
		model.RoleARN = types.StringValue(b.RoleARN)
	}
	if b.ExternalID != "" {
		model.ExternalID = types.StringValue(b.ExternalID)
	}
	if b.AccessKeyID != "" {
		model.AccessKeyID = types.StringValue(b.AccessKeyID)
	}
	model.TrustPolicy = types.StringValue(b.TrustPolicy)
	model.BucketPolicy = types.StringValue(b.BucketPolicy)
	return model
}
