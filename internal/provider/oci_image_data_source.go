package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ datasource.DataSource              = &ociImageDataSource{}
	_ datasource.DataSourceWithConfigure = &ociImageDataSource{}
)

func NewOCIImageDataSource() datasource.DataSource {
	return &ociImageDataSource{}
}

type ociImageDataSource struct {
	client *kurraclient.Client
}

type ociImageDataSourceModel struct {
	TenantID   types.String  `tfsdk:"tenant_id"`
	Ecosystem  types.String  `tfsdk:"ecosystem"`
	Name       types.String  `tfsdk:"name"`
	Cursor     types.String  `tfsdk:"cursor"`
	Limit      types.Int64   `tfsdk:"limit"`
	Tags       []ociTagModel `tfsdk:"tags"`
	HasMore    types.Bool    `tfsdk:"has_more"`
	NextCursor types.String  `tfsdk:"next_cursor"`
}

type ociTagModel struct {
	Tag            types.String `tfsdk:"tag"`
	ManifestDigest types.String `tfsdk:"manifest_digest"`
	MediaType      types.String `tfsdk:"media_type"`
	ResolvedAt     types.String `tfsdk:"resolved_at"`
}

func (d *ociImageDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_oci_image"
}

func (d *ociImageDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the tags resolved for one cached OCI image " +
			"(`GET /tenants/{tenant_id}/oci-images/tags`), where `ecosystem` is `\"docker\"` or " +
			"`\"helm\"`, `name` the image path (e.g. `\"library/nginx\"`). This covers the tag " +
			"list only; the manifest/history/chart-metadata breakdowns behind the console's " +
			"package-detail Layers panel are out of scope for this data source. Returns one " +
			"page; use `cursor`/`limit` (mirroring the API's own pagination) to fetch further " +
			"pages, and the computed `has_more`/`next_cursor` to know whether more exist.",
		Attributes: map[string]schema.Attribute{
			"tenant_id":   schema.StringAttribute{Required: true},
			"ecosystem":   schema.StringAttribute{Required: true},
			"name":        schema.StringAttribute{Required: true},
			"cursor":      schema.StringAttribute{Optional: true},
			"limit":       schema.Int64Attribute{Optional: true},
			"has_more":    schema.BoolAttribute{Computed: true},
			"next_cursor": schema.StringAttribute{Computed: true},
			"tags": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"tag":             schema.StringAttribute{Computed: true},
						"manifest_digest": schema.StringAttribute{Computed: true},
						"media_type":      schema.StringAttribute{Computed: true},
						"resolved_at":     schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *ociImageDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureDataSourceClient(req, &resp.Diagnostics)
}

func (d *ociImageDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config ociImageDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tags, meta, err := d.client.ListOCIImageTags(ctx, config.TenantID.ValueString(), config.Ecosystem.ValueString(), config.Name.ValueString(), kurraclient.OCIImageTagFilter{
		Cursor: config.Cursor.ValueString(),
		Limit:  int(config.Limit.ValueInt64()),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_oci_image", err.Error())
		return
	}

	model := config
	model.HasMore = types.BoolValue(meta.HasMore)
	model.NextCursor = types.StringValue(meta.NextCursor)
	model.Tags = nil
	for _, t := range tags {
		model.Tags = append(model.Tags, ociTagModel{
			Tag:            types.StringValue(t.Tag),
			ManifestDigest: types.StringValue(t.ManifestDigest),
			MediaType:      types.StringValue(t.MediaType),
			ResolvedAt:     types.StringValue(t.ResolvedAt),
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}
