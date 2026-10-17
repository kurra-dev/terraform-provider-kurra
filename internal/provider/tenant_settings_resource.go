package provider

import (
	"context"
	"encoding/json"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ resource.Resource                = &tenantSettingsResource{}
	_ resource.ResourceWithConfigure   = &tenantSettingsResource{}
	_ resource.ResourceWithImportState = &tenantSettingsResource{}
)

func NewTenantSettingsResource() resource.Resource {
	return &tenantSettingsResource{}
}

type tenantSettingsResource struct {
	client *kurraclient.Client
}

type tenantSettingsResourceModel struct {
	TenantID types.String `tfsdk:"tenant_id"`
	Settings types.String `tfsdk:"settings"`
}

func (r *tenantSettingsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tenant_settings"
}

func (r *tenantSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a tenant's own settings overrides (kurra's " +
			"`PUT /tenants/{tenant_id}/settings` replaces the tenant's own override map " +
			"wholesale; it does not touch inherited organization defaults). `settings` is a " +
			"JSON object encoded as a string; build it with `jsonencode({...})`.\n\n" +
			"Read uses `GET /tenants/{tenant_id}/settings?include=own` to fetch exactly the " +
			"tenant's own override map (never values inherited from the organization), so " +
			"drift detection reflects the tenant's overrides precisely rather than projecting " +
			"them out of the merged view. Requires a `provider \"kurra\"` token belonging to " +
			"this exact tenant, since kurra's tenant-settings endpoints are gated to the " +
			"caller's own tenant, with no organization-level bypass. There is no delete " +
			"endpoint; destroying this resource clears the tenant's own override map back to `{}`.",
		Attributes: map[string]schema.Attribute{
			"tenant_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The tenant this settings map belongs to.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"settings": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "A JSON object (use `jsonencode(...)`) of the tenant's own setting overrides.",
			},
		},
	}
}

func (r *tenantSettingsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

func (r *tenantSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan tenantSettingsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	settings, ok := decodeSettingsJSON(plan.Settings.ValueString(), &resp.Diagnostics)
	if !ok {
		return
	}
	if err := r.client.PutTenantSettings(ctx, plan.TenantID.ValueString(), settings); err != nil {
		resp.Diagnostics.AddError("Error creating kurra_tenant_settings", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// Read fetches the tenant's own override map directly via
// GetTenantOwnSettings (include=own), so state reflects exactly what
// PutTenantSettings last wrote — including any out-of-band change or
// clear — rather than a projection of the merged effective view.
func (r *tenantSettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state tenantSettingsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	own, err := r.client.GetTenantOwnSettings(ctx, state.TenantID.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_tenant_settings", err.Error())
		return
	}

	encoded, err := json.Marshal(own)
	if err != nil {
		resp.Diagnostics.AddError("Error encoding kurra_tenant_settings", err.Error())
		return
	}
	state.Settings = types.StringValue(string(encoded))
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *tenantSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan tenantSettingsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	settings, ok := decodeSettingsJSON(plan.Settings.ValueString(), &resp.Diagnostics)
	if !ok {
		return
	}
	if err := r.client.PutTenantSettings(ctx, plan.TenantID.ValueString(), settings); err != nil {
		resp.Diagnostics.AddError("Error updating kurra_tenant_settings", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *tenantSettingsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state tenantSettingsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.DeleteTenantSettings(ctx, state.TenantID.ValueString()); err != nil && !kurraclient.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting kurra_tenant_settings", err.Error())
	}
}

func (r *tenantSettingsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("tenant_id"), req, resp)
}
