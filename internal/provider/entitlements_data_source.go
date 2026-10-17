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
	OrganizationID          types.String `tfsdk:"organization_id"`
	AdvancedRBAC            types.Bool   `tfsdk:"advanced_rbac"`
	AdvisoryBlock           types.Bool   `tfsdk:"advisory_block"`
	ArtifactGovernance      types.Bool   `tfsdk:"artifact_governance"`
	AuditExport             types.Bool   `tfsdk:"audit_export"`
	CustomRoles             types.Bool   `tfsdk:"custom_roles"`
	DistributedRuntime      types.Bool   `tfsdk:"distributed_runtime"`
	Edition                 types.String `tfsdk:"edition"`
	HostedRegistry          types.Bool   `tfsdk:"hosted_registry"`
	MaxTenants              types.Int64  `tfsdk:"max_tenants"`
	MaxUpstreams            types.Int64  `tfsdk:"max_upstreams"`
	MinimumAge              types.Bool   `tfsdk:"minimum_age"`
	OSVProactiveSync        types.Bool   `tfsdk:"osv_proactive_sync"`
	PrivateNetworkAllowlist types.Bool   `tfsdk:"private_network_allowlist"`
	PrivateRegistry         types.Bool   `tfsdk:"private_registry"`
	RegistrySignatures      types.Bool   `tfsdk:"registry_signatures"`
	SBOM                    types.Bool   `tfsdk:"sbom"`
	SLSAProvenance          types.Bool   `tfsdk:"slsa_provenance"`
	SSO                     types.Bool   `tfsdk:"sso"`
	TyposquatDetection      types.Bool   `tfsdk:"typosquat_detection"`
	WorkloadIdentity        types.Bool   `tfsdk:"workload_identity"`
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
			"hosted_registry": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Gates creating a hosted registry (kurra as the origin of a tenant's own packages) and publishing to or deleting from one.",
			},
			"max_tenants":               schema.Int64Attribute{Computed: true},
			"max_upstreams":             schema.Int64Attribute{Computed: true},
			"osv_proactive_sync":        schema.BoolAttribute{Computed: true},
			"private_network_allowlist": schema.BoolAttribute{Computed: true},
			"private_registry":          schema.BoolAttribute{Computed: true},
			"sbom":                      schema.BoolAttribute{Computed: true},
			"slsa_provenance":           schema.BoolAttribute{Computed: true},
			"sso":                       schema.BoolAttribute{Computed: true},
			"typosquat_detection":       schema.BoolAttribute{Computed: true},
			"workload_identity":         schema.BoolAttribute{Computed: true},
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
		OrganizationID:          config.OrganizationID,
		AdvancedRBAC:            types.BoolValue(e.AdvancedRBAC),
		AdvisoryBlock:           types.BoolValue(e.AdvisoryBlock),
		Edition:                 types.StringValue(e.Edition),
		MinimumAge:              types.BoolValue(e.MinimumAge),
		RegistrySignatures:      types.BoolValue(e.RegistrySignatures),
		ArtifactGovernance:      types.BoolValue(e.ArtifactGovernance),
		AuditExport:             types.BoolValue(e.AuditExport),
		CustomRoles:             types.BoolValue(e.CustomRoles),
		DistributedRuntime:      types.BoolValue(e.DistributedRuntime),
		HostedRegistry:          types.BoolValue(e.HostedRegistry),
		MaxTenants:              types.Int64Value(int64(e.MaxTenants)),
		MaxUpstreams:            types.Int64Value(int64(e.MaxUpstreams)),
		OSVProactiveSync:        types.BoolValue(e.OSVProactiveSync),
		PrivateNetworkAllowlist: types.BoolValue(e.PrivateNetworkAllowlist),
		PrivateRegistry:         types.BoolValue(e.PrivateRegistry),
		SBOM:                    types.BoolValue(e.SBOM),
		SLSAProvenance:          types.BoolValue(e.SLSAProvenance),
		SSO:                     types.BoolValue(e.SSO),
		TyposquatDetection:      types.BoolValue(e.TyposquatDetection),
		WorkloadIdentity:        types.BoolValue(e.WorkloadIdentity),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}
