package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ datasource.DataSource              = &usageDataSource{}
	_ datasource.DataSourceWithConfigure = &usageDataSource{}
)

func NewUsageDataSource() datasource.DataSource {
	return &usageDataSource{}
}

type usageDataSource struct {
	client *kurraclient.Client
}

type usageDataSourceModel struct {
	TenantID types.String     `tfsdk:"tenant_id"`
	Usage    []usageItemModel `tfsdk:"usage"`
}

type usageItemModel struct {
	Ecosystem       types.String `tfsdk:"ecosystem"`
	RequestCount    types.Int64  `tfsdk:"request_count"`
	CacheHitCount   types.Int64  `tfsdk:"cache_hit_count"`
	BytesServed     types.Int64  `tfsdk:"bytes_served"`
	BytesRedirected types.Int64  `tfsdk:"bytes_redirected"`
}

func (d *usageDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_usage"
}

func (d *usageDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A tenant's per-ecosystem request/cache/bytes-served counters " +
			"(`GET /tenants/{tenant_id}/usage`), the same data backing the console's Usage page. " +
			"Unpaginated: one row per ecosystem the tenant has ever served traffic for.",
		Attributes: map[string]schema.Attribute{
			"tenant_id": schema.StringAttribute{Required: true},
			"usage": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"ecosystem":        schema.StringAttribute{Computed: true},
						"request_count":    schema.Int64Attribute{Computed: true},
						"cache_hit_count":  schema.Int64Attribute{Computed: true},
						"bytes_served":     schema.Int64Attribute{Computed: true, MarkdownDescription: "Bytes kurra streamed to clients."},
						"bytes_redirected": schema.Int64Attribute{Computed: true, MarkdownDescription: "Bytes clients downloaded from the tenant's storage after kurra redirected them there."},
					},
				},
			},
		},
	}
}

func (d *usageDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureDataSourceClient(req, &resp.Diagnostics)
}

func (d *usageDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config usageDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	counters, err := d.client.GetUsage(ctx, config.TenantID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_usage", err.Error())
		return
	}

	model := usageDataSourceModel{TenantID: config.TenantID}
	for _, u := range counters {
		model.Usage = append(model.Usage, usageItemModel{
			Ecosystem:       types.StringValue(u.Ecosystem),
			RequestCount:    types.Int64Value(int64(u.RequestCount)),
			CacheHitCount:   types.Int64Value(int64(u.CacheHitCount)),
			BytesServed:     types.Int64Value(int64(u.BytesServed)),
			BytesRedirected: types.Int64Value(int64(u.BytesRedirected)),
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}
