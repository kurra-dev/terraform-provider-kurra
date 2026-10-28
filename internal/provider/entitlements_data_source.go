package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ datasource.DataSource              = &entitlementsDataSource{}
	_ datasource.DataSourceWithConfigure = &entitlementsDataSource{}
)

func NewEntitlementsDataSource() datasource.DataSource {
	return &entitlementsDataSource{}
}

type entitlementsDataSource struct {
	client *kurraclient.Client
}

type entitlementsDataSourceModel struct {
	OrganizationID       types.String `tfsdk:"organization_id"`
	AdvancedRBAC         types.Bool   `tfsdk:"advanced_rbac"`
	AdvisoryBlock        types.Bool   `tfsdk:"advisory_block"`
	ArtifactGovernance   types.Bool   `tfsdk:"artifact_governance"`
	AuditExport          types.Bool   `tfsdk:"audit_export"`
	CustomRoles          types.Bool   `tfsdk:"custom_roles"`
	DistributedRuntime   types.Bool   `tfsdk:"distributed_runtime"`
	Edition              types.String `tfsdk:"edition"`
	MaxHostedRegistries  types.Int64  `tfsdk:"max_hosted_registries"`
	MaxMirrors           types.Int64  `tfsdk:"max_mirrors"`
	MaxRegistryHostnames types.Int64  `tfsdk:"max_registry_hostnames"`
	MaxTenants           types.Int64  `tfsdk:"max_tenants"`
	MinimumAge           types.Bool   `tfsdk:"minimum_age"`
	RegistrySignatures   types.Bool   `tfsdk:"registry_signatures"`
	SBOM                 types.Bool   `tfsdk:"sbom"`
	SLSAProvenance       types.Bool   `tfsdk:"slsa_provenance"`
	SSO                  types.Bool   `tfsdk:"sso"`
	TyposquatDetection   types.Bool   `tfsdk:"typosquat_detection"`
	WorkloadIdentity     types.Bool   `tfsdk:"workload_identity"`
}

func (d *entitlementsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_entitlements"
}

func (d *entitlementsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "An organization's licensed enterprise feature set " +
			"(`GET /organizations/{org_id}/entitlements`), covering the flags this provider's other " +
			"enterprise resources depend on (e.g. `kurra_role` needs `custom_roles`, " +
			"`kurra_sso_connection` needs `sso`). Useful for gating `count`/`for_each` on " +
			"enterprise resources in a mixed OSS/enterprise configuration.",
		Attributes: map[string]schema.Attribute{
			"organization_id": schema.StringAttribute{Required: true},
			"advanced_rbac":   schema.BoolAttribute{Computed: true},
			"advisory_block":  schema.BoolAttribute{Computed: true},
			"edition": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The build serving the API: `oss`, `enterprise` (self-hosted with the enterprise code) or `saas` (kurra's hosted service). Tells a feature that is not licensed from one this edition cannot offer.",
			},
			"minimum_age":         schema.BoolAttribute{Computed: true},
			"registry_signatures": schema.BoolAttribute{Computed: true},
			"artifact_governance": schema.BoolAttribute{Computed: true},
			"audit_export":        schema.BoolAttribute{Computed: true},
			"custom_roles":        schema.BoolAttribute{Computed: true},
			"distributed_runtime": schema.BoolAttribute{Computed: true},
			"max_hosted_registries": schema.Int64Attribute{
				Computed:            true,
				MarkdownDescription: "The active hosted registries each tenant may hold. 0 means unlimited.",
			},
			"max_mirrors": schema.Int64Attribute{
				Computed:            true,
				MarkdownDescription: "The active mirrors each tenant may hold, the default ones included.",
			},
			"max_registry_hostnames": schema.Int64Attribute{
				Computed:            true,
				MarkdownDescription: "The custom hostnames each hostname-addressed registry may hold. 0 means unlimited.",
			},
			"max_tenants": schema.Int64Attribute{
				Computed:            true,
				MarkdownDescription: "The live tenants the organization may hold.",
			},
			"sbom":                schema.BoolAttribute{Computed: true},
			"slsa_provenance":     schema.BoolAttribute{Computed: true},
			"sso":                 schema.BoolAttribute{Computed: true},
			"typosquat_detection": schema.BoolAttribute{Computed: true},
			"workload_identity":   schema.BoolAttribute{Computed: true},
		},
	}
}

func (d *entitlementsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureDataSourceClient(req, &resp.Diagnostics)
}

func (d *entitlementsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config entitlementsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	e, err := d.client.GetEntitlements(ctx, config.OrganizationID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_entitlements", err.Error())
		return
	}

	model := entitlementsDataSourceModel{
		OrganizationID:       config.OrganizationID,
		AdvancedRBAC:         types.BoolValue(e.AdvancedRBAC),
		AdvisoryBlock:        types.BoolValue(e.AdvisoryBlock),
		Edition:              types.StringValue(e.Edition),
		MinimumAge:           types.BoolValue(e.MinimumAge),
		RegistrySignatures:   types.BoolValue(e.RegistrySignatures),
		ArtifactGovernance:   types.BoolValue(e.ArtifactGovernance),
		AuditExport:          types.BoolValue(e.AuditExport),
		CustomRoles:          types.BoolValue(e.CustomRoles),
		DistributedRuntime:   types.BoolValue(e.DistributedRuntime),
		MaxHostedRegistries:  types.Int64Value(int64(e.MaxHostedRegistries)),
		MaxMirrors:           types.Int64Value(int64(e.MaxMirrors)),
		MaxRegistryHostnames: types.Int64Value(int64(e.MaxRegistryHostnames)),
		MaxTenants:           types.Int64Value(int64(e.MaxTenants)),
		SBOM:                 types.BoolValue(e.SBOM),
		SLSAProvenance:       types.BoolValue(e.SLSAProvenance),
		SSO:                  types.BoolValue(e.SSO),
		TyposquatDetection:   types.BoolValue(e.TyposquatDetection),
		WorkloadIdentity:     types.BoolValue(e.WorkloadIdentity),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}
