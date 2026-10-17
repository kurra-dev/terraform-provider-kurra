package provider

import (
	"context"
	"encoding/json"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ resource.Resource                = &orgSettingsResource{}
	_ resource.ResourceWithConfigure   = &orgSettingsResource{}
	_ resource.ResourceWithImportState = &orgSettingsResource{}
)

func NewOrgSettingsResource() resource.Resource {
	return &orgSettingsResource{}
}

type orgSettingsResource struct {
	client *kurraclient.Client
}

type orgSettingsResourceModel struct {
	OrganizationID types.String `tfsdk:"organization_id"`
	Settings       types.String `tfsdk:"settings"`
}

func (r *orgSettingsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_org_settings"
}

func (r *orgSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an organization's settings as a whole (kurra's " +
			"`PUT /organizations/{org_id}/settings` replaces the entire map, it doesn't merge " +
			"keys). `settings` is a JSON object encoded as a string; build it with " +
			"`jsonencode({...})` in your configuration. There is no delete endpoint for org " +
			"settings; destroying this resource sets the settings map to `{}`.",
		Attributes: map[string]schema.Attribute{
			"organization_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The organization this settings map belongs to.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"settings": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "A JSON object (use `jsonencode(...)`) of the organization's settings.",
			},
		},
	}
}

func (r *orgSettingsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

func (r *orgSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan orgSettingsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	settings, ok := decodeSettingsJSON(plan.Settings.ValueString(), &resp.Diagnostics)
	if !ok {
		return
	}
	if err := r.client.PutOrgSettings(ctx, plan.OrganizationID.ValueString(), settings); err != nil {
		resp.Diagnostics.AddError("Error creating kurra_org_settings", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *orgSettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state orgSettingsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	settings, err := r.client.GetOrgSettings(ctx, state.OrganizationID.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_org_settings", err.Error())
		return
	}

	encoded, err := json.Marshal(settings)
	if err != nil {
		resp.Diagnostics.AddError("Error encoding kurra_org_settings", err.Error())
		return
	}
	state.Settings = types.StringValue(string(encoded))
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *orgSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan orgSettingsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	settings, ok := decodeSettingsJSON(plan.Settings.ValueString(), &resp.Diagnostics)
	if !ok {
		return
	}
	if err := r.client.PutOrgSettings(ctx, plan.OrganizationID.ValueString(), settings); err != nil {
		resp.Diagnostics.AddError("Error updating kurra_org_settings", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *orgSettingsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state orgSettingsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.DeleteOrgSettings(ctx, state.OrganizationID.ValueString()); err != nil && !kurraclient.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting kurra_org_settings", err.Error())
	}
}

func (r *orgSettingsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("organization_id"), req, resp)
}

// decodeSettingsJSON parses a settings attribute's JSON-object string into
// a map, appending a validation diagnostic (rather than returning a bare
// error) on malformed input so it surfaces as a normal Terraform config
// error pointing at the settings attribute.
func decodeSettingsJSON(raw string, diags *diag.Diagnostics) (map[string]any, bool) {
	var settings map[string]any
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		diags.AddError("Invalid settings JSON", "settings must be a JSON object, e.g. produced by jsonencode(...): "+err.Error())
		return nil, false
	}
	return settings, true
}
