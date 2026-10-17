package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ datasource.DataSource              = &artifactsDataSource{}
	_ datasource.DataSourceWithConfigure = &artifactsDataSource{}
)

func NewArtifactsDataSource() datasource.DataSource {
	return &artifactsDataSource{}
}

type artifactsDataSource struct {
	client *kurraclient.Client
}

type artifactsDataSourceModel struct {
	TenantID         types.String           `tfsdk:"tenant_id"`
	Ecosystem        types.String           `tfsdk:"ecosystem"`
	NotEcosystem     types.String           `tfsdk:"not_ecosystem"`
	Name             types.String           `tfsdk:"name"`
	NotName          types.String           `tfsdk:"not_name"`
	Version          types.String           `tfsdk:"version"`
	NotVersion       types.String           `tfsdk:"not_version"`
	Platform         types.String           `tfsdk:"platform"`
	NotPlatform      types.String           `tfsdk:"not_platform"`
	Path             types.String           `tfsdk:"path"`
	NotPath          types.String           `tfsdk:"not_path"`
	Upstream         types.String           `tfsdk:"upstream"`
	NotUpstream      types.String           `tfsdk:"not_upstream"`
	SHA256           types.String           `tfsdk:"sha256"`
	SHA1             types.String           `tfsdk:"sha1"`
	SHA              types.String           `tfsdk:"sha"`
	MinSizeBytes     types.Int64            `tfsdk:"min_size_bytes"`
	MaxSizeBytes     types.Int64            `tfsdk:"max_size_bytes"`
	MinDownloadCount types.Int64            `tfsdk:"min_download_count"`
	MaxDownloadCount types.Int64            `tfsdk:"max_download_count"`
	CachedAfter      types.String           `tfsdk:"cached_after"`
	CachedBefore     types.String           `tfsdk:"cached_before"`
	AccessedAfter    types.String           `tfsdk:"accessed_after"`
	AccessedBefore   types.String           `tfsdk:"accessed_before"`
	Cursor           types.String           `tfsdk:"cursor"`
	Limit            types.Int64            `tfsdk:"limit"`
	Packages         []artifactSummaryModel `tfsdk:"packages"`
	HasMore          types.Bool             `tfsdk:"has_more"`
	NextCursor       types.String           `tfsdk:"next_cursor"`
}

type artifactSummaryModel struct {
	Name           types.String `tfsdk:"name"`
	Ecosystem      types.String `tfsdk:"ecosystem"`
	VersionCount   types.Int64  `tfsdk:"version_count"`
	DownloadCount  types.Int64  `tfsdk:"download_count"`
	LastAccessedAt types.String `tfsdk:"last_accessed_at"`
	Hosted         types.Bool   `tfsdk:"hosted"`
}

func (d *artifactsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_artifacts"
}

func (d *artifactsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	optStr := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{Optional: true, MarkdownDescription: desc}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Searches a tenant's cached-artifact catalog " +
			"(`GET /tenants/{tenant_id}/artifacts`), returning one row per package (ecosystem+name), not " +
			"per version. Mirrors every filter the search endpoint supports; a `not_*` filter " +
			"excludes rather than matches. Returns one page; use `cursor`/`limit` (mirroring the " +
			"API's own pagination) to fetch further pages, and the computed " +
			"`has_more`/`next_cursor` to know whether more exist.",
		Attributes: map[string]schema.Attribute{
			"tenant_id":          schema.StringAttribute{Required: true},
			"ecosystem":          optStr("Comma-separated to OR."),
			"not_ecosystem":      optStr("Comma-separated to exclude."),
			"name":               optStr("Substring match, comma-separated to OR."),
			"not_name":           optStr("Substring match, comma-separated to exclude."),
			"version":            optStr("Substring match, comma-separated to OR."),
			"not_version":        optStr("Substring match, comma-separated to exclude."),
			"platform":           optStr("Terraform provider archives only. Comma-separated to OR."),
			"not_platform":       optStr("Terraform provider archives only. Comma-separated to exclude."),
			"path":               optStr("Substring match, comma-separated to OR."),
			"not_path":           optStr("Substring match, comma-separated to exclude."),
			"upstream":           optStr("The tenant's configured upstream name (docker/helm only). Comma-separated to OR."),
			"not_upstream":       optStr("Comma-separated to exclude."),
			"sha256":             optStr("Exact SHA-256 digest match."),
			"sha1":               optStr("Exact SHA-1 digest match."),
			"sha":                optStr("Exact digest match against sha256, sha1, or sri."),
			"min_size_bytes":     schema.Int64Attribute{Optional: true, MarkdownDescription: "Inclusive."},
			"max_size_bytes":     schema.Int64Attribute{Optional: true, MarkdownDescription: "Inclusive."},
			"min_download_count": schema.Int64Attribute{Optional: true, MarkdownDescription: "Inclusive."},
			"max_download_count": schema.Int64Attribute{Optional: true, MarkdownDescription: "Inclusive."},
			"cached_after":       optStr("RFC 3339 timestamp."),
			"cached_before":      optStr("RFC 3339 timestamp."),
			"accessed_after":     optStr("RFC 3339 timestamp."),
			"accessed_before":    optStr("RFC 3339 timestamp."),
			"cursor":             schema.StringAttribute{Optional: true},
			"limit":              schema.Int64Attribute{Optional: true},
			"has_more":           schema.BoolAttribute{Computed: true},
			"next_cursor":        schema.StringAttribute{Computed: true},
			"packages": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name":             schema.StringAttribute{Computed: true},
						"ecosystem":        schema.StringAttribute{Computed: true},
						"version_count":    schema.Int64Attribute{Computed: true},
						"download_count":   schema.Int64Attribute{Computed: true},
						"last_accessed_at": schema.StringAttribute{Computed: true},
						"hosted": schema.BoolAttribute{
							Computed:            true,
							MarkdownDescription: "True for a package published to one of the tenant's hosted registries rather than cached from an upstream.",
						},
					},
				},
			},
		},
	}
}

func (d *artifactsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureDataSourceClient(req, &resp.Diagnostics)
}

func (d *artifactsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config artifactsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	packages, meta, err := d.client.ListArtifacts(ctx, config.TenantID.ValueString(), kurraclient.ArtifactFilter{
		Ecosystem:        config.Ecosystem.ValueString(),
		NotEcosystem:     config.NotEcosystem.ValueString(),
		Name:             config.Name.ValueString(),
		NotName:          config.NotName.ValueString(),
		Version:          config.Version.ValueString(),
		NotVersion:       config.NotVersion.ValueString(),
		Platform:         config.Platform.ValueString(),
		NotPlatform:      config.NotPlatform.ValueString(),
		Path:             config.Path.ValueString(),
		NotPath:          config.NotPath.ValueString(),
		Upstream:         config.Upstream.ValueString(),
		NotUpstream:      config.NotUpstream.ValueString(),
		SHA256:           config.SHA256.ValueString(),
		SHA1:             config.SHA1.ValueString(),
		SHA:              config.SHA.ValueString(),
		MinSizeBytes:     int(config.MinSizeBytes.ValueInt64()),
		MaxSizeBytes:     int(config.MaxSizeBytes.ValueInt64()),
		MinDownloadCount: int(config.MinDownloadCount.ValueInt64()),
		MaxDownloadCount: int(config.MaxDownloadCount.ValueInt64()),
		CachedAfter:      config.CachedAfter.ValueString(),
		CachedBefore:     config.CachedBefore.ValueString(),
		AccessedAfter:    config.AccessedAfter.ValueString(),
		AccessedBefore:   config.AccessedBefore.ValueString(),
		Cursor:           config.Cursor.ValueString(),
		Limit:            int(config.Limit.ValueInt64()),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_artifacts", err.Error())
		return
	}

	model := config
	model.HasMore = types.BoolValue(meta.HasMore)
	model.NextCursor = types.StringValue(meta.NextCursor)
	model.Packages = nil
	for _, p := range packages {
		model.Packages = append(model.Packages, artifactSummaryModel{
			Name:           types.StringValue(p.Name),
			Ecosystem:      types.StringValue(p.Ecosystem),
			VersionCount:   types.Int64Value(int64(p.VersionCount)),
			DownloadCount:  types.Int64Value(int64(p.DownloadCount)),
			LastAccessedAt: types.StringValue(p.LastAccessedAt),
			Hosted:         types.BoolValue(p.Hosted),
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}
