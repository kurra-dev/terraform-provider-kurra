package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ datasource.DataSource              = &blockedArtifactsDataSource{}
	_ datasource.DataSourceWithConfigure = &blockedArtifactsDataSource{}
)

func NewBlockedArtifactsDataSource() datasource.DataSource {
	return &blockedArtifactsDataSource{}
}

type blockedArtifactsDataSource struct {
	client *kurraclient.Client
}

type blockedArtifactsDataSourceModel struct {
	TenantID   types.String           `tfsdk:"tenant_id"`
	Status     types.String           `tfsdk:"status"`
	Gate       types.String           `tfsdk:"gate"`
	Ecosystem  types.String           `tfsdk:"ecosystem"`
	Query      types.String           `tfsdk:"q"`
	Cursor     types.String           `tfsdk:"cursor"`
	Limit      types.Int64            `tfsdk:"limit"`
	Artifacts  []blockedArtifactModel `tfsdk:"artifacts"`
	HasMore    types.Bool             `tfsdk:"has_more"`
	NextCursor types.String           `tfsdk:"next_cursor"`
}

type blockedArtifactModel struct {
	ID             types.String           `tfsdk:"id"`
	Ecosystem      types.String           `tfsdk:"ecosystem"`
	Name           types.String           `tfsdk:"name"`
	Version        types.String           `tfsdk:"version"`
	Path           types.String           `tfsdk:"path"`
	Gate           types.String           `tfsdk:"gate"`
	Status         types.String           `tfsdk:"status"`
	BlockCount     types.Int64            `tfsdk:"block_count"`
	FirstBlockedAt types.String           `tfsdk:"first_blocked_at"`
	LastBlockedAt  types.String           `tfsdk:"last_blocked_at"`
	AvailableAt    types.String           `tfsdk:"available_at"`
	ResolvedAt     types.String           `tfsdk:"resolved_at"`
	Reasons        types.List             `tfsdk:"reasons"`
	References     []blockedReferenceItem `tfsdk:"references"`
}

type blockedReferenceItem struct {
	ID       types.String `tfsdk:"id"`
	Severity types.String `tfsdk:"severity"`
	Title    types.String `tfsdk:"title"`
	URL      types.String `tfsdk:"url"`
}

func (d *blockedArtifactsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_blocked_artifacts"
}

func (d *blockedArtifactsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A page of the artifacts a gate blocked for a tenant, newest first " +
			"(`GET /tenants/{tenant_id}/security/blocked-artifacts`; needs the `governance:read` " +
			"permission): manual governance, advisory checks, license policy, typosquat reputation, " +
			"minimum release age, signatures, attestations and scans, including artifacts never " +
			"cached because the block stopped the first pull. Returns one page; use `cursor`/`limit` " +
			"to fetch further pages and the computed `has_more`/`next_cursor` to know whether more exist. " +
			"`status`, `gate` and `ecosystem` each take a comma-separated list.",
		Attributes: map[string]schema.Attribute{
			"tenant_id": schema.StringAttribute{Required: true},
			"status": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Comma-separated: `active`, `resolved`, `excepted`. kurra rejects any other value.",
			},
			"gate": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Comma-separated: `governance`, `advisory`, `advisory_unavailable`, `license`, " +
					"`reputation`, `min_age`, `signature`, `attestation`, `scan`. kurra rejects any other value.",
			},
			"ecosystem": schema.StringAttribute{Optional: true, MarkdownDescription: "Comma-separated."},
			"q":         schema.StringAttribute{Optional: true, MarkdownDescription: "Substring of the package name."},
			"cursor":    schema.StringAttribute{Optional: true},
			"limit":     schema.Int64Attribute{Optional: true, MarkdownDescription: "Page size; kurra defaults to 50 and allows at most 200."},
			"has_more":  schema.BoolAttribute{Computed: true},
			"next_cursor": schema.StringAttribute{
				Computed: true,
			},
			"artifacts": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":               schema.StringAttribute{Computed: true},
						"ecosystem":        schema.StringAttribute{Computed: true},
						"name":             schema.StringAttribute{Computed: true},
						"version":          schema.StringAttribute{Computed: true},
						"path":             schema.StringAttribute{Computed: true},
						"gate":             schema.StringAttribute{Computed: true, MarkdownDescription: "The gate that blocked it."},
						"status":           schema.StringAttribute{Computed: true, MarkdownDescription: "`active`, `resolved` or `excepted`."},
						"block_count":      schema.Int64Attribute{Computed: true, MarkdownDescription: "Refused downloads."},
						"first_blocked_at": schema.StringAttribute{Computed: true},
						"last_blocked_at":  schema.StringAttribute{Computed: true},
						"available_at":     schema.StringAttribute{Computed: true, MarkdownDescription: "When a minimum-age block lifts; empty otherwise."},
						"resolved_at":      schema.StringAttribute{Computed: true},
						"reasons":          schema.ListAttribute{Computed: true, ElementType: types.StringType},
						"references": schema.ListNestedAttribute{
							Computed:            true,
							MarkdownDescription: "The advisories (or similar) the block cites.",
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"id":       schema.StringAttribute{Computed: true},
									"severity": schema.StringAttribute{Computed: true},
									"title":    schema.StringAttribute{Computed: true},
									"url":      schema.StringAttribute{Computed: true},
								},
							},
						},
					},
				},
			},
		},
	}
}

func (d *blockedArtifactsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureDataSourceClient(req, &resp.Diagnostics)
}

func (d *blockedArtifactsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config blockedArtifactsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	artifacts, meta, err := d.client.ListBlockedArtifacts(ctx, config.TenantID.ValueString(), kurraclient.BlockedArtifactFilter{
		Status:    config.Status.ValueString(),
		Gate:      config.Gate.ValueString(),
		Ecosystem: config.Ecosystem.ValueString(),
		Query:     config.Query.ValueString(),
		Cursor:    config.Cursor.ValueString(),
		Limit:     int(config.Limit.ValueInt64()),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_blocked_artifacts", err.Error())
		return
	}

	model := config
	model.HasMore = types.BoolValue(meta.HasMore)
	model.NextCursor = types.StringValue(meta.NextCursor)
	model.Artifacts = []blockedArtifactModel{}
	for _, a := range artifacts {
		reasons, diags := types.ListValueFrom(ctx, types.StringType, orEmptyStrings(a.Reasons))
		resp.Diagnostics.Append(diags...)
		refs := []blockedReferenceItem{}
		for _, r := range a.References {
			refs = append(refs, blockedReferenceItem{
				ID: types.StringValue(r.ID), Severity: types.StringValue(r.Severity),
				Title: types.StringValue(r.Title), URL: types.StringValue(r.URL),
			})
		}
		model.Artifacts = append(model.Artifacts, blockedArtifactModel{
			ID:             types.StringValue(a.ID),
			Ecosystem:      types.StringValue(a.Ecosystem),
			Name:           types.StringValue(a.Name),
			Version:        types.StringValue(a.Version),
			Path:           types.StringValue(a.Path),
			Gate:           types.StringValue(a.Gate),
			Status:         types.StringValue(a.Status),
			BlockCount:     types.Int64Value(int64(a.BlockCount)),
			FirstBlockedAt: types.StringValue(a.FirstBlockedAt),
			LastBlockedAt:  types.StringValue(a.LastBlockedAt),
			AvailableAt:    types.StringValue(a.AvailableAt),
			ResolvedAt:     types.StringValue(a.ResolvedAt),
			Reasons:        reasons,
			References:     refs,
		})
	}
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}
