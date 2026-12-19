package provider

import (
	"context"
	"encoding/json"
	"reflect"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ resource.Resource                = &registryResource{}
	_ resource.ResourceWithConfigure   = &registryResource{}
	_ resource.ResourceWithImportState = &registryResource{}
)

var registryEcosystems = []string{
	"npm", "pypi", "maven", "nuget", "go", "cargo", "rubygems", "composer",
	"terraform", "apt", "rpm", "apk", "docker", "helm",
}

// registryFieldPaths maps kurra's createRegistryRequest/updateRegistryRequest
// field names (as they appear in a validation_error's FieldError.Field) to
// this resource's attribute paths (see addAPIError).
var registryFieldPaths = map[string]path.Path{
	"ecosystem":              path.Root("ecosystem"),
	"kind":                   path.Root("kind"),
	"slug":                   path.Root("slug"),
	"hostname":               path.Root("hostname"),
	"display_name":           path.Root("display_name"),
	"upstream_url":           path.Root("upstream_url"),
	"upstream_credential_id": path.Root("upstream_credential_id"),
	"retention_days":         path.Root("retention_days"),
	"settings":               path.Root("settings"),
	"strict_mode":            path.Root("strict_mode"),
}

func NewRegistryResource() resource.Resource {
	return &registryResource{}
}

type registryResource struct {
	client *kurraclient.Client
}

type registryResourceModel struct {
	ID                    types.String `tfsdk:"id"`
	TenantID              types.String `tfsdk:"tenant_id"`
	Ecosystem             types.String `tfsdk:"ecosystem"`
	Kind                  types.String `tfsdk:"kind"`
	Slug                  types.String `tfsdk:"slug"`
	DisplayName           types.String `tfsdk:"display_name"`
	UpstreamURL           types.String `tfsdk:"upstream_url"`
	UpstreamCredentialID  types.String `tfsdk:"upstream_credential_id"`
	StrictMode            types.Bool   `tfsdk:"strict_mode"`
	RetentionDays         types.Int64  `tfsdk:"retention_days"`
	Settings              types.String `tfsdk:"settings"`
	Addressing            types.String `tfsdk:"addressing"`
	Hostname              types.String `tfsdk:"hostname"`
	Hostnames             types.List   `tfsdk:"hostnames"`
	State                 types.String `tfsdk:"state"`
	Warnings              types.List   `tfsdk:"warnings"`
	CredentialRecommended types.Bool   `tfsdk:"credential_recommended"`
	CreatedAt             types.String `tfsdk:"created_at"`
	UpdatedAt             types.String `tfsdk:"updated_at"`
}

func (r *registryResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_registry"
}

func (r *registryResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages one of a tenant's package registries: either a `mirror` " +
			"(a pull-through cache of an upstream) or a `hosted` registry (kurra as the origin of " +
			"the tenant's own packages; needs a license that includes hosted registries). This " +
			"one resource covers every ecosystem and replaces the per-ecosystem upstream and " +
			"Helm-registry resources earlier kurra versions exposed.\n\n" +
			"`tenant_id`, `ecosystem`, `kind` and `slug` are immutable: changing any of them " +
			"replaces the registry. kurra never reuses a slug, even after the registry is " +
			"removed, so destroying a `kurra_registry` only *removes* it (a soft delete: it " +
			"stops serving and stays restorable for `retention_days`) and creating a new " +
			"registry with the same slug afterwards fails with a conflict. kurra also creates " +
			"default mirror registries for every tenant; adopt one with `terraform import`. " +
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
			"ecosystem": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "One of " + "`npm`, `pypi`, `maven`, `nuget`, `go`, `cargo`, `rubygems`, `composer`, `terraform`, `apt`, `rpm`, `apk`, `docker`, `helm`.",
				Validators:          []validator.String{stringvalidator.OneOf(registryEcosystems...)},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"kind": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "`mirror` or `hosted`.",
				Validators:          []validator.String{stringvalidator.OneOf("mirror", "hosted")},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"slug": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "The registry's URL-safe name; it appears in its path or " +
					"hostname. Immutable and never reused, even after the registry is removed. " +
					"Required unless `hostname` is given, which derives it (the hostname with its " +
					"dots turned to hyphens).",
				Validators: []validator.String{stringvalidator.AtLeastOneOf(path.MatchRoot("hostname"))},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
			},
			"display_name": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Human-readable name; defaults to the slug.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"upstream_url": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Required for a `mirror`, not allowed for a `hosted` registry. " +
					"Checked against kurra's private-network rules (see `kurra_network_allowlist_entry`).",
			},
			"upstream_credential_id": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "A `kurra_upstream_credential` id the mirror authenticates " +
					"upstream with. Unsetting it detaches the credential.",
			},
			"strict_mode": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "`hosted` registries only; null for a mirror. When true (kurra's " +
					"default), only names covered by a reservation of this registry can be published.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"retention_days": schema.Int64Attribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "How long the registry stays restorable after it is removed, " +
					"1 to 3650. kurra defaults to 30.",
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"settings": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "A JSON object (use `jsonencode(...)`) of kind- and " +
					"ecosystem-specific settings, e.g. `{ attestations = \"require-valid\" }` for a " +
					"hosted PyPI registry, `{ blob_fetch_mode = \"direct\" }` for a Docker mirror, or " +
					"`{ oci = true }` for a Helm registry; every registry also accepts `delivery_mode` (`proxy` or `redirect`, which needs a tenant bucket that `can_presign`). Replaces the whole settings object on " +
					"update. See kurra's API reference for the full list; kurra validates it server-side.",
			},
			"addressing": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`path` or `hostname`: how clients reach the registry (decided by `ecosystem` and `settings`).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"hostname": schema.StringAttribute{
				Optional: true,
				Computed: true,
				MarkdownDescription: "The primary public host of a hostname-addressed registry (docker, terraform, " +
					"OCI helm); empty otherwise. Set at creation, it becomes the primary host and the platform " +
					"host `<slug>.<registry base domain>` keeps serving. A name under the registry base domain " +
					"must be one label; any other name must be one the deployment can verify (a CNAME to the " +
					"platform host and the TXT record of `data.kurra_registry_hostname_challenge`, both in place " +
					"before it is set) and counts against the registry's custom hostname limit (see " +
					"`max_registry_hostnames` in `data.kurra_entitlements`). Changing it later makes the new " +
					"host the primary (adding it first if needed); the previous primary keeps serving, since " +
					"clients and lockfiles record the address.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"hostnames": schema.ListAttribute{
				Computed:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Every host the registry is served on, the primary first.",
			},
			"state": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`active`, `removed` or `purged`. A registry that is no longer `active` is dropped from Terraform state on refresh.",
			},
			"warnings": schema.ListAttribute{
				Computed:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Conditions kurra thinks an admin should know about, e.g. an unauthenticated Docker Hub mirror.",
			},
			"credential_recommended": schema.BoolAttribute{
				Computed: true,
				MarkdownDescription: "True for a Docker Hub mirror with no upstream credential: it still " +
					"works, but on the anonymous pull limit shared by every anonymous caller of the same egress address.",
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

func (r *registryResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

func (r *registryResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan registryResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in := kurraclient.CreateRegistryInput{
		Ecosystem:            plan.Ecosystem.ValueString(),
		Kind:                 plan.Kind.ValueString(),
		Slug:                 plan.Slug.ValueString(),
		Hostname:             plan.Hostname.ValueString(),
		DisplayName:          plan.DisplayName.ValueString(),
		UpstreamURL:          plan.UpstreamURL.ValueString(),
		UpstreamCredentialID: plan.UpstreamCredentialID.ValueString(),
		RetentionDays:        int(plan.RetentionDays.ValueInt64()),
	}
	if !plan.StrictMode.IsNull() && !plan.StrictMode.IsUnknown() {
		in.StrictMode = plan.StrictMode.ValueBoolPointer()
	}
	if !plan.Settings.IsNull() && !plan.Settings.IsUnknown() {
		settings, ok := decodeSettingsJSON(plan.Settings.ValueString(), &resp.Diagnostics)
		if !ok {
			return
		}
		in.Settings = settings
	}

	reg, err := r.client.CreateRegistry(ctx, plan.TenantID.ValueString(), in)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Error creating kurra_registry", err, registryFieldPaths)
		return
	}

	model, diags := registryModelFromClient(ctx, reg, plan.Settings)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *registryResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state registryResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	reg, err := r.client.GetRegistry(ctx, state.TenantID.ValueString(), state.ID.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_registry", err.Error())
		return
	}
	if reg.State != "" && reg.State != "active" {
		resp.State.RemoveResource(ctx)
		return
	}

	model, diags := registryModelFromClient(ctx, reg, state.Settings)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *registryResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state registryResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in := kurraclient.UpdateRegistryInput{}
	if !plan.DisplayName.IsNull() && !plan.DisplayName.IsUnknown() {
		in.DisplayName = plan.DisplayName.ValueStringPointer()
	}
	if !plan.UpstreamURL.IsNull() {
		in.UpstreamURL = plan.UpstreamURL.ValueStringPointer()
	}
	switch {
	case !plan.UpstreamCredentialID.IsNull():
		in.UpstreamCredentialID = plan.UpstreamCredentialID.ValueStringPointer()
	case !state.UpstreamCredentialID.IsNull():
		detach := ""
		in.UpstreamCredentialID = &detach
	}
	if !plan.StrictMode.IsNull() && !plan.StrictMode.IsUnknown() {
		in.StrictMode = plan.StrictMode.ValueBoolPointer()
	}
	if !plan.RetentionDays.IsNull() && !plan.RetentionDays.IsUnknown() {
		days := int(plan.RetentionDays.ValueInt64())
		in.RetentionDays = &days
	}
	if plan.Settings.IsNull() {
		in.Settings = map[string]any{}
	} else {
		settings, ok := decodeSettingsJSON(plan.Settings.ValueString(), &resp.Diagnostics)
		if !ok {
			return
		}
		in.Settings = settings
	}

	reg, err := r.client.UpdateRegistry(ctx, plan.TenantID.ValueString(), plan.ID.ValueString(), in)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Error updating kurra_registry", err, registryFieldPaths)
		return
	}
	// A primary-hostname change must be the only field of its request, so it
	// is a second call after the rest of the update.
	if h := plan.Hostname; !h.IsNull() && !h.IsUnknown() && h.ValueString() != "" && h.ValueString() != reg.Hostname {
		reg, err = r.client.SetRegistryPrimaryHostname(ctx, plan.TenantID.ValueString(), plan.ID.ValueString(), h.ValueString())
		if err != nil {
			addAPIError(&resp.Diagnostics, "Error changing the primary hostname of kurra_registry", err, registryFieldPaths)
			return
		}
	}

	model, diags := registryModelFromClient(ctx, reg, plan.Settings)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

// Delete removes the registry (kurra's soft delete); see the schema
// description for why the slug stays claimed afterwards.
func (r *registryResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state registryResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteRegistry(ctx, state.TenantID.ValueString(), state.ID.ValueString())
	if err != nil && !kurraclient.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting kurra_registry", err.Error())
	}
}

func (r *registryResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := splitImportID(req.ID, 2)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Import Identifier", `Expected import identifier of the form "tenant_id/registry_id", got: `+req.ID)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("tenant_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

// registryModelFromClient maps kurra's registry to the resource model.
// priorSettings is the settings string already in plan/state: it is kept
// verbatim when it decodes to the same JSON object kurra returned, so
// formatting or key-order differences never show up as drift.
func registryModelFromClient(ctx context.Context, r *kurraclient.Registry, priorSettings types.String) (registryResourceModel, diag.Diagnostics) {
	warnings, diags := types.ListValueFrom(ctx, types.StringType, r.Warnings)
	hostnames, hostDiags := types.ListValueFrom(ctx, types.StringType, r.Hostnames)
	diags.Append(hostDiags...)
	model := registryResourceModel{
		Hostnames:             hostnames,
		ID:                    types.StringValue(r.ID),
		TenantID:              types.StringValue(r.TenantID),
		Ecosystem:             types.StringValue(r.Ecosystem),
		Kind:                  types.StringValue(r.Kind),
		Slug:                  types.StringValue(r.Slug),
		DisplayName:           types.StringValue(r.DisplayName),
		RetentionDays:         types.Int64Value(int64(r.RetentionDays)),
		Addressing:            types.StringValue(r.Addressing),
		Hostname:              types.StringValue(r.Hostname),
		State:                 types.StringValue(r.State),
		Warnings:              warnings,
		CredentialRecommended: types.BoolValue(r.CredentialRecommended),
		CreatedAt:             types.StringValue(r.CreatedAt),
		UpdatedAt:             types.StringValue(r.UpdatedAt),
		StrictMode:            types.BoolPointerValue(r.StrictMode),
		Settings:              types.StringNull(),
	}
	if r.UpstreamURL != "" {
		model.UpstreamURL = types.StringValue(r.UpstreamURL)
	}
	if r.UpstreamCredentialID != "" {
		model.UpstreamCredentialID = types.StringValue(r.UpstreamCredentialID)
	}
	model.Settings = settingsString(r.Settings, priorSettings)
	return model, diags
}

func settingsString(server map[string]any, prior types.String) types.String {
	if !prior.IsNull() && !prior.IsUnknown() {
		var priorMap map[string]any
		if json.Unmarshal([]byte(prior.ValueString()), &priorMap) == nil &&
			(reflect.DeepEqual(priorMap, server) || (len(priorMap) == 0 && len(server) == 0)) {
			return prior
		}
	}
	if len(server) == 0 {
		return types.StringNull()
	}
	encoded, err := json.Marshal(server)
	if err != nil {
		return types.StringNull()
	}
	return types.StringValue(string(encoded))
}
