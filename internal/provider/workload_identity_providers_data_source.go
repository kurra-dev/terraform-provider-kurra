package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ datasource.DataSource              = &workloadIdentityProvidersDataSource{}
	_ datasource.DataSourceWithConfigure = &workloadIdentityProvidersDataSource{}
)

func NewWorkloadIdentityProvidersDataSource() datasource.DataSource {
	return &workloadIdentityProvidersDataSource{}
}

type workloadIdentityProvidersDataSource struct {
	client *kurraclient.Client
}

type workloadIdentityProvidersDataSourceModel struct {
	TenantID  types.String                    `tfsdk:"tenant_id"`
	Providers []workloadIdentityProviderModel `tfsdk:"providers"`
}

type workloadIdentityProviderModel struct {
	ID                 types.String `tfsdk:"id"`
	DisplayName        types.String `tfsdk:"display_name"`
	Issuer             types.String `tfsdk:"issuer"`
	IssuerIsPattern    types.Bool   `tfsdk:"issuer_is_pattern"`
	Audience           types.String `tfsdk:"audience"`
	ImmutableIDs       types.Bool   `tfsdk:"immutable_ids"`
	ExampleSubject     types.String `tfsdk:"example_subject"`
	RepositoryClaim    types.String `tfsdk:"repository_claim"`
	RepositoryLabel    types.String `tfsdk:"repository_label"`
	RepositoryExample  types.String `tfsdk:"repository_example"`
	RefClaim           types.String `tfsdk:"ref_claim"`
	RefLabel           types.String `tfsdk:"ref_label"`
	RefExample         types.String `tfsdk:"ref_example"`
	EnvironmentClaim   types.String `tfsdk:"environment_claim"`
	EnvironmentLabel   types.String `tfsdk:"environment_label"`
	EnvironmentExample types.String `tfsdk:"environment_example"`
}

func (d *workloadIdentityProvidersDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_workload_identity_providers"
}

func (d *workloadIdentityProvidersDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	computed := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{Computed: true, MarkdownDescription: desc}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "The CI providers this kurra server has registered, i.e. the values " +
			"`provider_name` of a `kurra_workload_identity_trust_policy` may take " +
			"(`GET /tenants/{tenant_id}/workload-identity/providers`; enterprise: needs the " +
			"`workload_identity` entitlement and the `workload_identity:read` permission in `tenant_id`, which must be the calling token's current tenant). Each entry " +
			"carries the issuer, the audience every token must be requested with, and what the " +
			"policy's `repository`, `ref` and `environment` mean for that provider.",
		Attributes: map[string]schema.Attribute{
			"tenant_id": schema.StringAttribute{Required: true},
			"providers": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":                  computed("The value to use as `provider_name`, e.g. `github_actions`."),
						"display_name":        computed("Human-readable name."),
						"issuer":              computed("The OIDC issuer the provider's tokens come from."),
						"issuer_is_pattern":   schema.BoolAttribute{Computed: true, MarkdownDescription: "True when `issuer` is a pattern (for example one issuer per account of the CI system) rather than a single URL."},
						"audience":            computed("The audience every token must be requested with."),
						"immutable_ids":       schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the provider's tokens carry immutable ids a policy can bind to with `repository_id` and `repository_owner_id`."},
						"example_subject":     computed("An example `sub` claim."),
						"repository_claim":    computed("The OIDC claim a policy's `repository` is matched against."),
						"repository_label":    computed("What `repository` is called for this provider (e.g. project, repository)."),
						"repository_example":  computed("An example `repository` value."),
						"ref_claim":           computed("The OIDC claim a policy's `ref` is matched against."),
						"ref_label":           computed("What `ref` is called for this provider."),
						"ref_example":         computed("An example `ref` value."),
						"environment_claim":   computed("The OIDC claim a policy's `environment` is matched against; empty when the provider has no environments."),
						"environment_label":   computed("What `environment` is called for this provider."),
						"environment_example": computed("An example `environment` value."),
					},
				},
			},
		},
	}
}

func (d *workloadIdentityProvidersDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureDataSourceClient(req, &resp.Diagnostics)
}

func (d *workloadIdentityProvidersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config workloadIdentityProvidersDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	providers, err := d.client.ListWorkloadIdentityProviders(ctx, config.TenantID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_workload_identity_providers", err.Error())
		return
	}

	model := config
	model.Providers = []workloadIdentityProviderModel{}
	for _, p := range providers {
		model.Providers = append(model.Providers, workloadIdentityProviderModel{
			ID:                 types.StringValue(p.ID),
			DisplayName:        types.StringValue(p.DisplayName),
			Issuer:             types.StringValue(p.Issuer),
			IssuerIsPattern:    types.BoolValue(p.IssuerIsPattern),
			Audience:           types.StringValue(p.Audience),
			ImmutableIDs:       types.BoolValue(p.ImmutableIDs),
			ExampleSubject:     types.StringValue(p.ExampleSubject),
			RepositoryClaim:    types.StringValue(p.Repository.Claim),
			RepositoryLabel:    types.StringValue(p.Repository.Label),
			RepositoryExample:  types.StringValue(p.Repository.Example),
			RefClaim:           types.StringValue(p.Ref.Claim),
			RefLabel:           types.StringValue(p.Ref.Label),
			RefExample:         types.StringValue(p.Ref.Example),
			EnvironmentClaim:   types.StringValue(p.Environment.Claim),
			EnvironmentLabel:   types.StringValue(p.Environment.Label),
			EnvironmentExample: types.StringValue(p.Environment.Example),
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}
