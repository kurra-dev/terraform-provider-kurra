package provider

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ resource.Resource                = &imageAdvisoryExceptionResource{}
	_ resource.ResourceWithConfigure   = &imageAdvisoryExceptionResource{}
	_ resource.ResourceWithImportState = &imageAdvisoryExceptionResource{}
)

func NewImageAdvisoryExceptionResource() resource.Resource {
	return &imageAdvisoryExceptionResource{}
}

type imageAdvisoryExceptionResource struct {
	client *kurraclient.Client
}

type imageAdvisoryExceptionResourceModel struct {
	ID              types.String `tfsdk:"id"`
	TenantID        types.String `tfsdk:"tenant_id"`
	VulnerabilityID types.String `tfsdk:"vulnerability_id"`
	Digest          types.String `tfsdk:"digest"`
	Component       types.String `tfsdk:"component"`
	Reason          types.String `tfsdk:"reason"`
	ExpiresAt       types.String `tfsdk:"expires_at"`
	CreatedAt       types.String `tfsdk:"created_at"`
	CreatedBy       types.String `tfsdk:"created_by"`
}

var imageAdvisoryExceptionFieldPaths = map[string]path.Path{
	"vulnerability_id": path.Root("vulnerability_id"),
	"digest":           path.Root("digest"),
	"component":        path.Root("component"),
	"reason":           path.Root("reason"),
	"expires_at":       path.Root("expires_at"),
}

func (r *imageAdvisoryExceptionResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_image_advisory_exception"
}

func (r *imageAdvisoryExceptionResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lets container image pulls through despite one vulnerability that would otherwise " +
			"refuse them when the tenant's image advisory checks run in block mode (requires the " +
			"`governance:write` permission on `tenant_id`). It applies until `expires_at`, to every image or " +
			"only `digest`, and to every package or only `component`. See `data.kurra_image_advisories` for an " +
			"image's vulnerabilities and which of them block. kurra has no update, so every change replaces the " +
			"exception. An expired exception stays (it no longer lets anything through) until it is destroyed.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"tenant_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: replace,
			},
			"vulnerability_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "A CVE or any id an advisory goes by (GHSA, DSA, GO-...).",
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers:       replace,
			},
			"digest": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString(""),
				MarkdownDescription: "Narrows the exception to one image manifest digest (`sha256:...`). Empty, the default, covers every image.",
				PlanModifiers:       replace,
			},
			"component": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString(""),
				MarkdownDescription: "Narrows the exception to one package: a purl without its version " +
					"(`pkg:deb/debian/openssl`). Empty, the default, covers every package.",
				PlanModifiers: replace,
			},
			"reason": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Why the vulnerability is accepted; shown with the exception and audited.",
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers:       replace,
			},
			"expires_at": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "When the exception stops applying, as an RFC 3339 timestamp at most a year ahead (e.g. `2027-06-30T00:00:00Z`).",
				Validators:          []validator.String{rfc3339Validator{}},
				PlanModifiers:       replace,
			},
			"created_at": schema.StringAttribute{Computed: true, PlanModifiers: keep},
			"created_by": schema.StringAttribute{Computed: true, PlanModifiers: keep},
		},
	}
}

func (r *imageAdvisoryExceptionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

func (r *imageAdvisoryExceptionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan imageAdvisoryExceptionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	e, err := r.client.CreateImageAdvisoryException(ctx, plan.TenantID.ValueString(), kurraclient.ImageAdvisoryExceptionInput{
		VulnerabilityID: plan.VulnerabilityID.ValueString(),
		Digest:          plan.Digest.ValueString(),
		Component:       plan.Component.ValueString(),
		Reason:          plan.Reason.ValueString(),
		ExpiresAt:       plan.ExpiresAt.ValueString(),
	})
	if err != nil {
		addAPIError(&resp.Diagnostics, "Error creating kurra_image_advisory_exception", err, imageAdvisoryExceptionFieldPaths)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, imageAdvisoryExceptionModelFromClient(e, plan.ExpiresAt))...)
}

func (r *imageAdvisoryExceptionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state imageAdvisoryExceptionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	e, err := r.client.GetImageAdvisoryException(ctx, state.TenantID.ValueString(), state.ID.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_image_advisory_exception", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, imageAdvisoryExceptionModelFromClient(e, state.ExpiresAt))...)
}

func (r *imageAdvisoryExceptionResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError(
		"kurra_image_advisory_exception does not support in-place update",
		"every attribute forces resource replacement, so this codepath should be unreachable; please report this as a bug.",
	)
}

func (r *imageAdvisoryExceptionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state imageAdvisoryExceptionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteImageAdvisoryException(ctx, state.TenantID.ValueString(), state.ID.ValueString())
	if err != nil && !kurraclient.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting kurra_image_advisory_exception", err.Error())
	}
}

func (r *imageAdvisoryExceptionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := splitImportID(req.ID, 2)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Import Identifier", `Expected import identifier of the form "tenant_id/exception_id", got: `+req.ID)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("tenant_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

// imageAdvisoryExceptionModelFromClient keeps the configured expires_at when
// kurra's value is the same instant written differently (kurra stores UTC),
// so "2027-01-01T12:00:00+12:00" does not plan a replacement forever.
func imageAdvisoryExceptionModelFromClient(e *kurraclient.ImageAdvisoryException, configured types.String) imageAdvisoryExceptionResourceModel {
	expires := types.StringValue(e.ExpiresAt)
	if sameInstant(configured.ValueString(), e.ExpiresAt) {
		expires = configured
	}
	return imageAdvisoryExceptionResourceModel{
		ID:              types.StringValue(e.ID),
		TenantID:        types.StringValue(e.TenantID),
		VulnerabilityID: types.StringValue(e.VulnerabilityID),
		Digest:          types.StringValue(e.Digest),
		Component:       types.StringValue(e.Component),
		Reason:          types.StringValue(e.Reason),
		ExpiresAt:       expires,
		CreatedAt:       types.StringValue(e.CreatedAt),
		CreatedBy:       types.StringValue(e.CreatedBy),
	}
}

// sameInstant reports whether a and b are RFC 3339 timestamps of the same
// instant.
func sameInstant(a, b string) bool {
	ta, errA := time.Parse(time.RFC3339Nano, a)
	tb, errB := time.Parse(time.RFC3339Nano, b)
	return errA == nil && errB == nil && ta.Equal(tb)
}

// rfc3339Validator checks a string is an RFC 3339 timestamp.
type rfc3339Validator struct{}

func (rfc3339Validator) Description(context.Context) string {
	return "value must be an RFC 3339 timestamp"
}

func (v rfc3339Validator) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (v rfc3339Validator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if _, err := time.Parse(time.RFC3339Nano, req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid timestamp", v.Description(ctx)+", got: "+req.ConfigValue.ValueString())
	}
}
