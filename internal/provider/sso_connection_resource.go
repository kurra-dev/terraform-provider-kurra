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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ resource.Resource                = &ssoConnectionResource{}
	_ resource.ResourceWithConfigure   = &ssoConnectionResource{}
	_ resource.ResourceWithImportState = &ssoConnectionResource{}
)

func NewSSOConnectionResource() resource.Resource {
	return &ssoConnectionResource{}
}

type ssoConnectionResource struct {
	client *kurraclient.Client
}

type ssoConnectionResourceModel struct {
	ID                      types.String `tfsdk:"id"`
	OrganizationID          types.String `tfsdk:"organization_id"`
	Name                    types.String `tfsdk:"name"`
	Protocol                types.String `tfsdk:"protocol"`
	Enabled                 types.Bool   `tfsdk:"enabled"`
	DefaultTenantID         types.String `tfsdk:"default_tenant_id"`
	DefaultRole             types.String `tfsdk:"default_role"`
	OIDCIssuer              types.String `tfsdk:"oidc_issuer"`
	OIDCClientID            types.String `tfsdk:"oidc_client_id"`
	OIDCClientSecret        types.String `tfsdk:"oidc_client_secret"`
	OIDCClientSecretVersion types.String `tfsdk:"oidc_client_secret_version"`
	OIDCScopes              types.Set    `tfsdk:"oidc_scopes"`
	SAMLIdPSSOURL           types.String `tfsdk:"saml_idp_sso_url"`
	SAMLIdPEntityID         types.String `tfsdk:"saml_idp_entity_id"`
	SAMLIdPCertPEM          types.String `tfsdk:"saml_idp_cert_pem"`
	SAMLIdPMetadataXML      types.String `tfsdk:"saml_idp_metadata_xml"`
	SAMLSPEntityID          types.String `tfsdk:"saml_sp_entity_id"`
	Status                  types.String `tfsdk:"status"`
	HasClientSecret         types.Bool   `tfsdk:"has_client_secret"`
	LoginURL                types.String `tfsdk:"login_url"`
	CallbackURL             types.String `tfsdk:"callback_url"`
	ACSURL                  types.String `tfsdk:"acs_url"`
	MetadataURL             types.String `tfsdk:"metadata_url"`
	SAMLIdPCertExpiresAt    types.String `tfsdk:"saml_idp_cert_expires_at"`
	CreatedAt               types.String `tfsdk:"created_at"`
	UpdatedAt               types.String `tfsdk:"updated_at"`
}

var ssoConnectionFieldPaths = map[string]path.Path{
	"name":               path.Root("name"),
	"default_tenant_id":  path.Root("default_tenant_id"),
	"default_role":       path.Root("default_role"),
	"oidc_issuer":        path.Root("oidc_issuer"),
	"oidc_client_id":     path.Root("oidc_client_id"),
	"oidc_client_secret": path.Root("oidc_client_secret"),
	"oidc_scopes":        path.Root("oidc_scopes"),
	"saml_idp_sso_url":   path.Root("saml_idp_sso_url"),
}

func (r *ssoConnectionResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sso_connection"
}

func (r *ssoConnectionResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	computedURL := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: desc,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an organization's SSO connection (enterprise: every operation on a " +
			"connection needs the `sso` entitlement). Set `protocol = \"oidc\"` and the `oidc_*` attributes, " +
			"or `protocol = \"saml\"` and the `saml_*` attributes; kurra validates the combination " +
			"server-side. Everything but `protocol` can be changed in place. Who gets what on login is " +
			"decided by the optional default mapping (`default_tenant_id` + `default_role`) and by " +
			"`kurra_sso_mapping_rule`s; with neither, a login is refused. `oidc_client_secret` is " +
			"write-only (requires Terraform >= 1.11) and kurra never returns it on any read: to rotate it, " +
			"change the secret *and* bump `oidc_client_secret_version`. The computed URLs are the values to " +
			"enter at the identity provider.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Display name shown on the sign-in page.",
			},
			"protocol": schema.StringAttribute{
				Required:      true,
				Validators:    []validator.String{stringvalidator.OneOf("oidc", "saml")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"enabled": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
				MarkdownDescription: "A disabled connection keeps its configuration but can't be used to sign in.",
			},
			"default_tenant_id": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "With `default_role`, the default mapping granted when no mapping rule matches. " +
					"Must belong to `organization_id`. Leave both unset for no default (then no match means no access).",
				Validators: []validator.String{stringvalidator.AlsoRequires(path.MatchRoot("default_role"))},
			},
			"default_role": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "A system role name or a `kurra_role` custom role name, resolved against " +
					"`default_tenant_id`. The caller must hold every permission of the role.",
				Validators: []validator.String{stringvalidator.AlsoRequires(path.MatchRoot("default_tenant_id"))},
			},
			"oidc_issuer": schema.StringAttribute{
				Optional: true,
			},
			"oidc_client_id": schema.StringAttribute{
				Optional: true,
			},
			"oidc_client_secret": schema.StringAttribute{
				Optional:            true,
				WriteOnly:           true,
				Sensitive:           true,
				MarkdownDescription: "`oidc` protocol only, required at creation. Never stored in state or returned by kurra on any read.",
			},
			"oidc_client_secret_version": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "An arbitrary value (e.g. `\"2\"`) you change whenever you change `oidc_client_secret`, " +
					"since Terraform can't see changes to a write-only attribute. Any change here makes the next " +
					"apply rotate the secret on kurra to the current `oidc_client_secret`.",
			},
			"oidc_scopes": schema.SetAttribute{
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "`oidc` protocol only: scopes requested at sign-in. Omitted, kurra applies its defaults.",
				PlanModifiers:       []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
			},
			"saml_idp_sso_url": schema.StringAttribute{
				Optional: true, Computed: true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"saml_idp_entity_id": schema.StringAttribute{
				Optional: true, Computed: true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"saml_idp_cert_pem": schema.StringAttribute{
				Optional: true, Computed: true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"saml_idp_metadata_xml": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "`saml` protocol only: the identity provider's metadata document, from which kurra " +
					"takes the sign-in URL, entity id and certificate. Not returned by kurra, so it is kept from " +
					"configuration and drift in it can't be detected.",
			},
			"saml_sp_entity_id": schema.StringAttribute{
				Optional: true, Computed: true,
				MarkdownDescription: "`saml` protocol only: the entity id kurra presents. Omitted, kurra uses the metadata URL.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"status": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`active`, or `disabled` when `enabled` is false.",
			},
			"has_client_secret": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Whether kurra holds a client secret for this (oidc) connection.",
			},
			"login_url":                computedURL("The sign-in URL users start from."),
			"callback_url":             computedURL("`oidc` protocol: the redirect URI to register at the identity provider."),
			"acs_url":                  computedURL("`saml` protocol: the assertion consumer service URL to register at the identity provider."),
			"metadata_url":             computedURL("`saml` protocol: kurra's service provider metadata URL."),
			"saml_idp_cert_expires_at": schema.StringAttribute{Computed: true, MarkdownDescription: "`saml` protocol: when the identity provider certificate expires."},
			"created_at": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_at": schema.StringAttribute{Computed: true},
		},
	}
}

func (r *ssoConnectionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureResourceClient(req, &resp.Diagnostics)
}

func ssoConnectionInput(ctx context.Context, m ssoConnectionResourceModel, diags *diag.Diagnostics) kurraclient.SSOConnectionInput {
	return kurraclient.SSOConnectionInput{
		Name:               m.Name.ValueString(),
		Enabled:            m.Enabled.ValueBool(),
		DefaultTenantID:    m.DefaultTenantID.ValueString(),
		DefaultRole:        m.DefaultRole.ValueString(),
		OIDCIssuer:         m.OIDCIssuer.ValueString(),
		OIDCClientID:       m.OIDCClientID.ValueString(),
		OIDCScopes:         stringSetElements(ctx, m.OIDCScopes, diags),
		SAMLIdPSSOURL:      m.SAMLIdPSSOURL.ValueString(),
		SAMLIdPEntityID:    m.SAMLIdPEntityID.ValueString(),
		SAMLIdPCertPEM:     m.SAMLIdPCertPEM.ValueString(),
		SAMLIdPMetadataXML: m.SAMLIdPMetadataXML.ValueString(),
		SAMLSPEntityID:     m.SAMLSPEntityID.ValueString(),
	}
}

// Create reads OIDCClientSecret from req.Config, not req.Plan, using the same
// write-only handling as kurra_upstream_credential's Create.
func (r *ssoConnectionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config ssoConnectionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in := ssoConnectionInput(ctx, plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	conn, err := r.client.CreateSSOConnection(ctx, plan.OrganizationID.ValueString(), plan.Protocol.ValueString(), config.OIDCClientSecret.ValueString(), in)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Error creating kurra_sso_connection", err, ssoConnectionFieldPaths)
		return
	}

	model, diags := ssoConnectionModelFromClient(ctx, conn)
	resp.Diagnostics.Append(diags...)
	model.OIDCClientSecretVersion = plan.OIDCClientSecretVersion
	model.SAMLIdPMetadataXML = plan.SAMLIdPMetadataXML
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

// Read must never populate OIDCClientSecret in the model it writes to
// state; see kurra_upstream_credential's Read for the same reasoning.
func (r *ssoConnectionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ssoConnectionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	conn, err := r.client.GetSSOConnection(ctx, state.OrganizationID.ValueString(), state.ID.ValueString())
	if kurraclient.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_sso_connection", err.Error())
		return
	}

	model, diags := ssoConnectionModelFromClient(ctx, conn)
	resp.Diagnostics.Append(diags...)
	model.OIDCClientSecretVersion = state.OIDCClientSecretVersion
	model.SAMLIdPMetadataXML = state.SAMLIdPMetadataXML
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *ssoConnectionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config ssoConnectionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	orgID, id := state.OrganizationID.ValueString(), state.ID.ValueString()
	in := ssoConnectionInput(ctx, plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	conn, err := r.client.UpdateSSOConnection(ctx, orgID, id, in)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Error updating kurra_sso_connection", err, ssoConnectionFieldPaths)
		return
	}

	// Rotate only when the version changed. If this fails the other changes
	// are already applied, so record them (with the old version, so the next
	// apply retries the rotation) alongside the error.
	var rotateErr error
	if plan.OIDCClientSecretVersion.ValueString() != state.OIDCClientSecretVersion.ValueString() && config.OIDCClientSecret.ValueString() != "" {
		rotateErr = r.client.RotateSSOClientSecret(ctx, orgID, id, config.OIDCClientSecret.ValueString())
	}

	model, diags := ssoConnectionModelFromClient(ctx, conn)
	resp.Diagnostics.Append(diags...)
	model.SAMLIdPMetadataXML = plan.SAMLIdPMetadataXML
	model.OIDCClientSecretVersion = plan.OIDCClientSecretVersion
	if rotateErr != nil {
		model.OIDCClientSecretVersion = state.OIDCClientSecretVersion
		addAPIError(&resp.Diagnostics, "Error rotating kurra_sso_connection client secret", rotateErr, ssoConnectionFieldPaths)
	} else {
		model.HasClientSecret = types.BoolValue(conn.HasClientSecret || config.OIDCClientSecret.ValueString() != "")
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *ssoConnectionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ssoConnectionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteSSOConnection(ctx, state.OrganizationID.ValueString(), state.ID.ValueString())
	if err != nil && !kurraclient.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting kurra_sso_connection", err.Error())
	}
}

func (r *ssoConnectionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := splitImportID(req.ID, 2)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Import Identifier", `Expected import identifier of the form "organization_id/connection_id", got: `+req.ID)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

func strOrNull(s string) types.String {
	if s == "" {
		return types.StringNull()
	}
	return types.StringValue(s)
}

func ssoConnectionModelFromClient(ctx context.Context, conn *kurraclient.SSOConnection) (ssoConnectionResourceModel, diag.Diagnostics) {
	scopes, diags := types.SetValueFrom(ctx, types.StringType, conn.OIDCScopes)
	if conn.OIDCScopes == nil {
		scopes = types.SetValueMust(types.StringType, nil)
	}
	return ssoConnectionResourceModel{
		ID:                   types.StringValue(conn.ID),
		OrganizationID:       types.StringValue(conn.OrganizationID),
		Name:                 types.StringValue(conn.Name),
		Protocol:             types.StringValue(conn.Protocol),
		Enabled:              types.BoolValue(conn.Enabled),
		DefaultTenantID:      strOrNull(conn.DefaultTenantID),
		DefaultRole:          strOrNull(conn.DefaultRole),
		OIDCIssuer:           strOrNull(conn.OIDCIssuer),
		OIDCClientID:         strOrNull(conn.OIDCClientID),
		OIDCScopes:           scopes,
		SAMLIdPSSOURL:        types.StringValue(conn.SAMLIdPSSOURL),
		SAMLIdPEntityID:      types.StringValue(conn.SAMLIdPEntityID),
		SAMLIdPCertPEM:       types.StringValue(conn.SAMLIdPCertPEM),
		SAMLSPEntityID:       types.StringValue(conn.SAMLSPEntityID),
		Status:               types.StringValue(conn.Status),
		HasClientSecret:      types.BoolValue(conn.HasClientSecret),
		LoginURL:             types.StringValue(conn.LoginURL),
		CallbackURL:          types.StringValue(conn.CallbackURL),
		ACSURL:               types.StringValue(conn.ACSURL),
		MetadataURL:          types.StringValue(conn.MetadataURL),
		SAMLIdPCertExpiresAt: types.StringValue(conn.SAMLIdPCertExpiresAt),
		CreatedAt:            types.StringValue(conn.CreatedAt),
		UpdatedAt:            types.StringValue(conn.UpdatedAt),
	}, diags
}
