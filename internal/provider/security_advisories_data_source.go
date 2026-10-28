package provider

import (
	"context"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ datasource.DataSource              = &securityAdvisoriesDataSource{}
	_ datasource.DataSourceWithConfigure = &securityAdvisoriesDataSource{}
)

func NewSecurityAdvisoriesDataSource() datasource.DataSource {
	return &securityAdvisoriesDataSource{}
}

type securityAdvisoriesDataSource struct {
	client *kurraclient.Client
}

type securityAdvisoriesDataSourceModel struct {
	TenantID    types.String            `tfsdk:"tenant_id"`
	Ecosystem   []types.String          `tfsdk:"ecosystem"`
	Decision    []types.String          `tfsdk:"decision"`
	MinSeverity types.String            `tfsdk:"min_severity"`
	Cursor      types.String            `tfsdk:"cursor"`
	Limit       types.Int64             `tfsdk:"limit"`
	Advisories  []securityAdvisoryModel `tfsdk:"advisories"`
	HasMore     types.Bool              `tfsdk:"has_more"`
	NextCursor  types.String            `tfsdk:"next_cursor"`
	Total       types.Int64             `tfsdk:"total"`
}

type securityAdvisoryModel struct {
	Ecosystem     types.String                `tfsdk:"ecosystem"`
	Name          types.String                `tfsdk:"name"`
	Version       types.String                `tfsdk:"version"`
	AdvisoryCount types.Int64                 `tfsdk:"advisory_count"`
	WorstSeverity types.String                `tfsdk:"worst_severity"`
	Decision      types.String                `tfsdk:"decision"`
	CheckedAt     types.String                `tfsdk:"checked_at"`
	Advisories    []securityAdvisoryItemModel `tfsdk:"advisories"`
	WorstEPSS     *exploitPredictionModel     `tfsdk:"worst_epss"`
	KEVCount      types.Int64                 `tfsdk:"kev_count"`
	KEVRansomware types.Bool                  `tfsdk:"kev_ransomware"`
	WorstKEV      *knownExploitedModel        `tfsdk:"worst_kev"`
}

type exploitPredictionModel struct {
	CVE         types.String  `tfsdk:"cve"`
	Probability types.Float64 `tfsdk:"probability"`
	Percentile  types.Float64 `tfsdk:"percentile"`
	ScoreDate   types.String  `tfsdk:"score_date"`
	Tier        types.String  `tfsdk:"tier"`
}

type knownExploitedModel struct {
	CVE                types.String   `tfsdk:"cve"`
	VulnerabilityName  types.String   `tfsdk:"vulnerability_name"`
	VendorProject      types.String   `tfsdk:"vendor_project"`
	Product            types.String   `tfsdk:"product"`
	DateAdded          types.String   `tfsdk:"date_added"`
	DueDate            types.String   `tfsdk:"due_date"`
	RequiredAction     types.String   `tfsdk:"required_action"`
	KnownRansomwareUse types.Bool     `tfsdk:"known_ransomware_use"`
	ReferenceURLs      []types.String `tfsdk:"reference_urls"`
}

func exploitPredictionAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"cve":         schema.StringAttribute{Computed: true},
		"probability": schema.Float64Attribute{Computed: true},
		"percentile":  schema.Float64Attribute{Computed: true},
		"score_date":  schema.StringAttribute{Computed: true, MarkdownDescription: "The feed date of the reading (`YYYY-MM-DD`)."},
		"tier":        schema.StringAttribute{Computed: true, MarkdownDescription: "`very_high`, `high`, `moderate`, `low` or `very_low`."},
	}
}

func exploitPredictionModelFrom(e *kurraclient.ExploitPrediction) *exploitPredictionModel {
	if e == nil {
		return nil
	}
	return &exploitPredictionModel{
		CVE:         types.StringValue(e.CVE),
		Probability: types.Float64Value(e.Probability),
		Percentile:  types.Float64Value(e.Percentile),
		ScoreDate:   types.StringValue(e.ScoreDate),
		Tier:        types.StringValue(e.Tier),
	}
}

func knownExploitedModelFrom(k *kurraclient.KnownExploited) *knownExploitedModel {
	if k == nil {
		return nil
	}
	return &knownExploitedModel{
		CVE:                types.StringValue(k.CVE),
		VulnerabilityName:  types.StringValue(k.VulnerabilityName),
		VendorProject:      types.StringValue(k.VendorProject),
		Product:            types.StringValue(k.Product),
		DateAdded:          types.StringValue(k.DateAdded),
		DueDate:            types.StringValue(k.DueDate),
		RequiredAction:     types.StringValue(k.RequiredAction),
		KnownRansomwareUse: types.BoolValue(k.KnownRansomwareUse),
		ReferenceURLs:      tfStringsFrom(k.ReferenceURLs),
	}
}

type securityAdvisoryItemModel struct {
	ID                 types.String            `tfsdk:"id"`
	Title              types.String            `tfsdk:"title"`
	URL                types.String            `tfsdk:"url"`
	Severity           types.String            `tfsdk:"severity"`
	Aliases            []types.String          `tfsdk:"aliases"`
	CWEs               []types.String          `tfsdk:"cwes"`
	Published          types.String            `tfsdk:"published"`
	Modified           types.String            `tfsdk:"modified"`
	VulnerableVersions types.String            `tfsdk:"vulnerable_versions"`
	PatchedVersions    types.String            `tfsdk:"patched_versions"`
	CVSSVector         types.String            `tfsdk:"cvss_vector"`
	CVSSVersion        types.String            `tfsdk:"cvss_version"`
	CVSSScore          types.Float64           `tfsdk:"cvss_score"`
	EPSS               *exploitPredictionModel `tfsdk:"epss"`
}

func (d *securityAdvisoriesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_security_advisories"
}

func (d *securityAdvisoriesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A tenant's cached-package OSV advisory summary list " +
			"(`GET /tenants/{tenant_id}/security/advisories`), the console's tenant-wide " +
			"\"Security advisories\" list, ungated by any entitlement. Returns one page; use " +
			"`cursor`/`limit` (mirroring the API's own pagination) to fetch further pages, and " +
			"the computed `has_more`/`next_cursor` to know whether more exist. `ecosystem` and " +
			"`decision` are IN filters: kurra matches a row if it has any of the given values. " +
			"`total` counts every row matching the filters independent of the cursor, and is " +
			"null when the server couldn't compute it (a decision-filtered scan beyond its row cap).",
		Attributes: map[string]schema.Attribute{
			"tenant_id": schema.StringAttribute{Required: true},
			"ecosystem": schema.ListAttribute{
				ElementType: types.StringType,
				Optional:    true,
			},
			"decision": schema.ListAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Filter by decision: `allow`, `block`, or `not_evaluated` (rows without a decision, e.g. when the organization is not licensed for advisory blocking).",
			},
			"min_severity": schema.StringAttribute{Optional: true},
			"cursor":       schema.StringAttribute{Optional: true},
			"limit":        schema.Int64Attribute{Optional: true},
			"has_more":     schema.BoolAttribute{Computed: true},
			"next_cursor":  schema.StringAttribute{Computed: true},
			"total":        schema.Int64Attribute{Computed: true},
			"advisories": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"ecosystem":      schema.StringAttribute{Computed: true},
						"name":           schema.StringAttribute{Computed: true},
						"version":        schema.StringAttribute{Computed: true},
						"advisory_count": schema.Int64Attribute{Computed: true},
						"worst_severity": schema.StringAttribute{Computed: true},
						"decision":       schema.StringAttribute{Computed: true},
						"checked_at":     schema.StringAttribute{Computed: true},
						"advisories": schema.ListNestedAttribute{
							Computed:            true,
							MarkdownDescription: "Up to 10 of this row's advisories, worst severity first; `advisory_count` above the list length means it was truncated.",
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"id":       schema.StringAttribute{Computed: true},
									"title":    schema.StringAttribute{Computed: true},
									"url":      schema.StringAttribute{Computed: true},
									"severity": schema.StringAttribute{Computed: true},
									"aliases": schema.ListAttribute{
										ElementType: types.StringType,
										Computed:    true,
									},
									"cwes": schema.ListAttribute{
										ElementType: types.StringType,
										Computed:    true,
									},
									"published":           schema.StringAttribute{Computed: true},
									"modified":            schema.StringAttribute{Computed: true},
									"vulnerable_versions": schema.StringAttribute{Computed: true},
									"patched_versions":    schema.StringAttribute{Computed: true},
									"cvss_vector":         schema.StringAttribute{Computed: true},
									"cvss_version":        schema.StringAttribute{Computed: true},
									"cvss_score":          schema.Float64Attribute{Computed: true},
									"epss": schema.SingleNestedAttribute{
										Computed:            true,
										MarkdownDescription: "The EPSS exploit-likelihood reading of the advisory's CVE; null when it has no CVE or none is scored.",
										Attributes:          exploitPredictionAttributes(),
									},
								},
							},
						},
						"worst_epss": schema.SingleNestedAttribute{
							Computed: true,
							MarkdownDescription: "The highest-probability EPSS reading among all of the row's advisories, " +
								"not only the listed ones; null when none is scored.",
							Attributes: exploitPredictionAttributes(),
						},
						"kev_count": schema.Int64Attribute{
							Computed: true,
							MarkdownDescription: "How many of the row's advisories are on CISA's Known Exploited " +
								"Vulnerabilities list; null when the catalogue was unavailable or no advisory resolved to a CVE.",
						},
						"kev_ransomware": schema.BoolAttribute{
							Computed:            true,
							MarkdownDescription: "Whether any of those entries is linked to ransomware; null under the same conditions as `kev_count`.",
						},
						"worst_kev": schema.SingleNestedAttribute{
							Computed:            true,
							MarkdownDescription: "The most significant Known Exploited Vulnerabilities entry among the row's advisories; null when none.",
							Attributes: map[string]schema.Attribute{
								"cve":                  schema.StringAttribute{Computed: true},
								"vulnerability_name":   schema.StringAttribute{Computed: true},
								"vendor_project":       schema.StringAttribute{Computed: true},
								"product":              schema.StringAttribute{Computed: true},
								"date_added":           schema.StringAttribute{Computed: true, MarkdownDescription: "When CISA listed the CVE (`YYYY-MM-DD`)."},
								"due_date":             schema.StringAttribute{Computed: true, MarkdownDescription: "CISA's remediation due date for US federal civilian agencies; not a deadline for anyone else. Empty when the catalogue gives none."},
								"required_action":      schema.StringAttribute{Computed: true, MarkdownDescription: "CISA's text, verbatim."},
								"known_ransomware_use": schema.BoolAttribute{Computed: true},
								"reference_urls": schema.ListAttribute{
									ElementType:         types.StringType,
									Computed:            true,
									MarkdownDescription: "Links from the catalogue's notes: some are CISA's own, the rest belong to other sites.",
								},
							},
						},
					},
				},
			},
		},
	}
}

func (d *securityAdvisoriesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureDataSourceClient(req, &resp.Diagnostics)
}

func (d *securityAdvisoriesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config securityAdvisoriesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	advisories, meta, err := d.client.ListSecurityAdvisories(ctx, config.TenantID.ValueString(), kurraclient.SecurityAdvisoryFilter{
		Ecosystem:   stringsFromTF(config.Ecosystem),
		Decision:    stringsFromTF(config.Decision),
		MinSeverity: config.MinSeverity.ValueString(),
		Cursor:      config.Cursor.ValueString(),
		Limit:       int(config.Limit.ValueInt64()),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_security_advisories", err.Error())
		return
	}

	model := config
	model.HasMore = types.BoolValue(meta.HasMore)
	model.NextCursor = types.StringValue(meta.NextCursor)
	model.Total = types.Int64Null()
	if meta.Total != nil {
		model.Total = types.Int64Value(int64(*meta.Total))
	}
	model.Advisories = nil
	for _, a := range advisories {
		row := securityAdvisoryModel{
			Ecosystem:     types.StringValue(a.Ecosystem),
			Name:          types.StringValue(a.Name),
			Version:       types.StringValue(a.Version),
			AdvisoryCount: types.Int64Value(int64(a.AdvisoryCount)),
			WorstSeverity: types.StringValue(a.WorstSeverity),
			Decision:      types.StringValue(a.Decision),
			CheckedAt:     types.StringValue(a.CheckedAt),
			WorstEPSS:     exploitPredictionModelFrom(a.WorstEPSS),
			KEVCount:      types.Int64Null(),
			KEVRansomware: types.BoolPointerValue(a.KEVRansomware),
			WorstKEV:      knownExploitedModelFrom(a.WorstKEV),
		}
		if a.KEVCount != nil {
			row.KEVCount = types.Int64Value(int64(*a.KEVCount))
		}
		for _, item := range a.Advisories {
			var score types.Float64
			if item.CVSSScore != nil {
				// The generated client decodes the score as float32; widening it
				// directly would surface 9.8 as 9.800000190734863.
				parsed, err := strconv.ParseFloat(strconv.FormatFloat(float64(*item.CVSSScore), 'g', -1, 32), 64)
				if err != nil {
					parsed = float64(*item.CVSSScore)
				}
				score = types.Float64Value(parsed)
			} else {
				score = types.Float64Null()
			}
			row.Advisories = append(row.Advisories, securityAdvisoryItemModel{
				ID:                 types.StringValue(item.ID),
				Title:              types.StringValue(item.Title),
				URL:                types.StringValue(item.URL),
				Severity:           types.StringValue(item.Severity),
				Aliases:            tfStringsFrom(item.Aliases),
				CWEs:               tfStringsFrom(item.CWEs),
				Published:          types.StringValue(item.Published),
				Modified:           types.StringValue(item.Modified),
				VulnerableVersions: types.StringValue(item.VulnerableVersions),
				PatchedVersions:    types.StringValue(item.PatchedVersions),
				CVSSVector:         types.StringValue(item.CVSSVector),
				CVSSVersion:        types.StringValue(item.CVSSVersion),
				CVSSScore:          score,
				EPSS:               exploitPredictionModelFrom(item.EPSS),
			})
		}
		model.Advisories = append(model.Advisories, row)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

// stringsFromTF converts an optional []types.String config attribute into
// a plain []string, dropping unknown/null elements; nil in means nil out.
func stringsFromTF(in []types.String) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, v := range in {
		out = append(out, v.ValueString())
	}
	return out
}

// tfStringsFrom is stringsFromTF's inverse, used for computed attributes.
func tfStringsFrom(in []string) []types.String {
	if len(in) == 0 {
		return nil
	}
	out := make([]types.String, 0, len(in))
	for _, v := range in {
		out = append(out, types.StringValue(v))
	}
	return out
}
