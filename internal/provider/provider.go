// Package provider implements the kurra Terraform provider: resources
// and data sources for kurra's own admin/control-plane REST API
// (organizations, tenants, upstreams, credentials, RBAC, ...), not to be
// confused with kurra's separate feature of caching the Terraform
// provider/module registry protocol for `terraform init` (see
// docs/index.md's disambiguation note, kept in sync with this package's
// own doc comments).
package provider

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

// Ensure KurraProvider satisfies the expected interfaces.
var _ provider.Provider = &KurraProvider{}

// tokenPattern matches kurra's bearer-token format ("kurra_" + 64 hex
// chars, per kurra's internal/auth/auth.go). Checked client-side purely
// to turn an obviously-malformed token into a clear config-time warning
// instead of a bare 401 from the server.
var tokenPattern = regexp.MustCompile(`^kurra_[0-9a-f]{64}$`)

// KurraProvider is the kurra Terraform provider implementation.
type KurraProvider struct {
	// version is set to the provider version at release time, or "dev"
	// for local builds, following the standard scaffold convention.
	version string
}

// kurraProviderModel maps the provider configuration block.
type kurraProviderModel struct {
	Endpoint types.String `tfsdk:"endpoint"`
	Token    types.String `tfsdk:"token"`
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &KurraProvider{version: version}
	}
}

func (p *KurraProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "kurra"
	resp.Version = p.version
}

func (p *KurraProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Configures a kurra deployment's own admin API: organizations, " +
			"tenants, upstreams, credentials, and related control-plane resources. This is " +
			"distinct from kurra's separate feature of acting as a Terraform provider/module " +
			"registry mirror for `terraform init`; this provider has nothing to do with that " +
			"pull-through cache, it configures kurra itself.\n\n" +
			"A single `token` only authorizes operations kurra's RBAC grants that token's " +
			"principal: tenant-scoped resources (most resources this provider manages) require " +
			"a token belonging to that exact tenant, while organization-scoped resources " +
			"(`kurra_organization`, `kurra_tenant`, `kurra_org_settings`, and enterprise " +
			"org-level resources) accept any token belonging to a tenant within that " +
			"organization. A Terraform configuration spanning multiple tenants' own resources " +
			"(upstreams, credentials, tenant settings, ...) needs one `provider \"kurra\"` block " +
			"per tenant, each with `alias` and that tenant's own token, since kurra's admin API has " +
			"no single token that can act as every tenant at once.",
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Base URL of the kurra deployment's admin API, e.g. " +
					"`https://kurra.example.com`. Falls back to the `KURRA_ENDPOINT` environment " +
					"variable if unset.",
			},
			"token": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				MarkdownDescription: "Bearer token for kurra's admin API (format `kurra_<64 hex " +
					"chars>`, minted via `POST /api/v1/me/tokens` or printed once " +
					"by a fresh deployment's bootstrap). Falls back to the `KURRA_TOKEN` " +
					"environment variable if unset. See this provider's top-level description for " +
					"which resources a given token's scope can manage.",
			},
		},
	}
}

func (p *KurraProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config kurraProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// A value derived from another resource is unknown during planning. It
	// is not missing, and no client can be built from it, so say so rather
	// than falling through to the "missing" errors below.
	if config.Endpoint.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("endpoint"),
			"Unknown kurra API endpoint",
			"The endpoint is not known until apply, so the provider can't be configured. Set it to a "+
				"static value or the KURRA_ENDPOINT environment variable, or apply the resource it "+
				"is derived from first with -target.",
		)
	}
	if config.Token.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("token"),
			"Unknown kurra API token",
			"The token is not known until apply, so the provider can't be configured. Set it to a "+
				"static value or the KURRA_TOKEN environment variable, or apply the resource it "+
				"is derived from first with -target.",
		)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	endpoint := config.Endpoint.ValueString()
	if endpoint == "" {
		endpoint = os.Getenv("KURRA_ENDPOINT")
	}
	if endpoint == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("endpoint"),
			"Missing kurra API endpoint",
			"Set the endpoint attribute or the KURRA_ENDPOINT environment variable to the base "+
				"URL of your kurra deployment's admin API, e.g. https://kurra.example.com.",
		)
	}

	token := config.Token.ValueString()
	if token == "" {
		token = os.Getenv("KURRA_TOKEN")
	}
	if token == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("token"),
			"Missing kurra API token",
			"Set the token attribute or the KURRA_TOKEN environment variable to a kurra bearer "+
				"token.",
		)
	} else if !tokenPattern.MatchString(token) {
		resp.Diagnostics.AddAttributeWarning(
			path.Root("token"),
			"Unexpected kurra token format",
			fmt.Sprintf("Expected a token of the form kurra_<64 hex characters>; proceeding anyway "+
				"in case kurra's token format has changed since this provider (v%s) was built. "+
				"Requests will fail with a 401 if the token is actually invalid.", p.version),
		)
	}

	if resp.Diagnostics.HasError() {
		return
	}

	c, err := kurraclient.New(endpoint, token)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create kurra API client", err.Error())
		return
	}

	resp.DataSourceData = c
	resp.ResourceData = c
}

func (p *KurraProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewOrganizationResource,
		NewTenantResource,
		NewTenantSettingsResource,
		NewOrgSettingsResource,
		NewRegistryResource,
		NewUpstreamCredentialResource,
		NewTokenResource,
		NewServicePrincipalResource,
		NewServicePrincipalTokenResource,
		NewBucketResource,
		NewRoleResource,
		NewOrgMembershipResource,
		NewSSOConnectionResource,
		NewSSOBindingResource,
		NewSSOBindingOrderResource,
		NewImageAdvisoryExceptionResource,
		NewNetworkAllowlistEntryResource,
		NewRegistryAllowlistEntryResource,
		NewLicensePolicyResource,
		NewWorkloadIdentityTrustPolicyResource,
	}
}

func (p *KurraProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewPermissionsDataSource,
		NewEntitlementsDataSource,
		NewUsageDataSource,
		NewSecurityAdvisoriesDataSource,
		NewAuditEventsDataSource,
		NewArtifactsDataSource,
		NewOCIImageDataSource,
		NewOCIBuildInfoDataSource,
		NewImageAdvisoriesDataSource,
		NewSigningKeysDataSource,
		NewBlockedArtifactsDataSource,
		NewDeliveryCapabilitiesDataSource,
		NewWorkloadIdentityProvidersDataSource,
		NewSSOOrgRoleRulesDataSource,
		NewOrgRolesDataSource,
		NewTenantRolesDataSource,
		NewRegistryHostnameChallengeDataSource,
	}
}

// configureResourceClient extracts the *kurraclient.Client set up by
// Configure from a resource's ConfigureRequest, appending a diagnostic
// (rather than panicking) on the well-known "ProviderData is nil during
// the first partial apply plan" case every scaffold-based resource must
// handle identically.
func configureResourceClient(req resource.ConfigureRequest, diags *diag.Diagnostics) *kurraclient.Client {
	if req.ProviderData == nil {
		return nil
	}
	c, ok := req.ProviderData.(*kurraclient.Client)
	if !ok {
		diags.AddError(
			"Unexpected resource configure type",
			fmt.Sprintf("Expected *client.Client, got: %T. Please report this issue upstream.", req.ProviderData),
		)
		return nil
	}
	return c
}

// configureDataSourceClient is configureResourceClient's data-source
// counterpart; datasource.ConfigureRequest/Response are distinct types
// from their resource.* equivalents, so the two can't share one function
// despite doing the same thing.
func configureDataSourceClient(req datasource.ConfigureRequest, diags *diag.Diagnostics) *kurraclient.Client {
	if req.ProviderData == nil {
		return nil
	}
	c, ok := req.ProviderData.(*kurraclient.Client)
	if !ok {
		diags.AddError(
			"Unexpected data source configure type",
			fmt.Sprintf("Expected *client.Client, got: %T. Please report this issue upstream.", req.ProviderData),
		)
		return nil
	}
	return c
}

// addAPIError appends err to diags. When err is a kurra validation_error
// carrying field-level Details (contributing/api.md §4's FieldError list,
// e.g. kurra_bucket's per-auth-mode required fields), each detail becomes
// its own attribute-scoped diagnostic instead of one opaque summary, so
// Terraform points the user at the actual offending argument. attrs maps
// a kurra field name to the schema attribute path it corresponds to; a
// detail whose field isn't in attrs falls back to a generic AddError.
func addAPIError(diags *diag.Diagnostics, summary string, err error, attrs map[string]path.Path) {
	apiErr, ok := err.(*kurraclient.APIError)
	if !ok || len(apiErr.Details) == 0 {
		diags.AddError(summary, err.Error())
		return
	}
	for _, d := range apiErr.Details {
		if p, ok := attrs[d.Field]; ok {
			diags.AddAttributeError(p, summary, d.Message)
			continue
		}
		diags.AddError(summary, fmt.Sprintf("%s: %s", d.Field, d.Message))
	}
}

// splitImportID splits a "terraform import" id on "/" into exactly n
// non-empty parts, for the compound-key resources throughout this
// provider (e.g. "tenant_id/role_id"). ok is false if the id doesn't
// split into exactly n non-empty parts.
func splitImportID(id string, n int) (parts []string, ok bool) {
	parts = strings.SplitN(id, "/", n)
	if len(parts) != n {
		return nil, false
	}
	for _, p := range parts {
		if p == "" {
			return nil, false
		}
	}
	return parts, true
}

// stringSetElements returns a set's elements, treating null and unknown (an
// Optional+Computed attribute the config left out) as empty.
func stringSetElements(ctx context.Context, set types.Set, diags *diag.Diagnostics) []string {
	if set.IsNull() || set.IsUnknown() {
		return nil
	}
	var out []string
	diags.Append(set.ElementsAs(ctx, &out, false)...)
	return out
}
