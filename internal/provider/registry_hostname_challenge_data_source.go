package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ datasource.DataSource              = &registryHostnameChallengeDataSource{}
	_ datasource.DataSourceWithConfigure = &registryHostnameChallengeDataSource{}
)

func NewRegistryHostnameChallengeDataSource() datasource.DataSource {
	return &registryHostnameChallengeDataSource{}
}

type registryHostnameChallengeDataSource struct {
	client *kurraclient.Client
}

type registryHostnameChallengeDataSourceModel struct {
	TenantID    types.String `tfsdk:"tenant_id"`
	RecordLabel types.String `tfsdk:"record_label"`
	RecordValue types.String `tfsdk:"record_value"`
}

func (d *registryHostnameChallengeDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_registry_hostname_challenge"
}

func (d *registryHostnameChallengeDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The TXT record that shows a custom registry hostname is claimed by this tenant " +
			"(`GET /tenants/{tenant_id}/registry-hostnames/challenge`; needs `registries:read`). kurra asks for " +
			"it, next to a CNAME to the registry's platform host, before it accepts a `hostname` of a " +
			"`kurra_registry` outside the registry base domain. It is the same for every hostname of the " +
			"tenant and never changes.",
		Attributes: map[string]schema.Attribute{
			"tenant_id": schema.StringAttribute{Required: true},
			"record_label": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Goes in front of the hostname to make the record's name: `<record_label>.docker.example.com`.",
			},
			"record_value": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The content of the TXT record.",
			},
		},
	}
}

func (d *registryHostnameChallengeDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureDataSourceClient(req, &resp.Diagnostics)
}

func (d *registryHostnameChallengeDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var model registryHostnameChallengeDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &model)...)
	if resp.Diagnostics.HasError() {
		return
	}

	challenge, err := d.client.GetRegistryHostnameChallenge(ctx, model.TenantID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_registry_hostname_challenge", err.Error())
		return
	}
	model.RecordLabel = types.StringValue(challenge.RecordLabel)
	model.RecordValue = types.StringValue(challenge.RecordValue)
	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}
