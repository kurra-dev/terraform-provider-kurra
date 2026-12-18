package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ datasource.DataSource              = &imageAdvisoriesDataSource{}
	_ datasource.DataSourceWithConfigure = &imageAdvisoriesDataSource{}
)

func NewImageAdvisoriesDataSource() datasource.DataSource {
	return &imageAdvisoriesDataSource{}
}

type imageAdvisoriesDataSource struct {
	client *kurraclient.Client
}

type imageAdvisoriesDataSourceModel struct {
	ID              types.String                    `tfsdk:"id"`
	TenantID        types.String                    `tfsdk:"tenant_id"`
	Name            types.String                    `tfsdk:"name"`
	Digest          types.String                    `tfsdk:"digest"`
	State           types.String                    `tfsdk:"state"`
	Reason          types.String                    `tfsdk:"reason"`
	Mode            types.String                    `tfsdk:"mode"`
	Floor           types.String                    `tfsdk:"floor"`
	EvaluatedAt     types.String                    `tfsdk:"evaluated_at"`
	Awaiting        types.List                      `tfsdk:"awaiting"`
	Summary         *imageAdvisorySummaryModel      `tfsdk:"summary"`
	Vulnerabilities []imageAdvisoryVulnModel        `tfsdk:"vulnerabilities"`
	Unevaluated     []imageAdvisoryUnevaluatedModel `tfsdk:"unevaluated"`
}

type imageAdvisorySummaryModel struct {
	Vulnerabilities types.Int64 `tfsdk:"vulnerabilities"`
	Fixable         types.Int64 `tfsdk:"fixable"`
	Undecided       types.Int64 `tfsdk:"undecided"`
	Components      types.Int64 `tfsdk:"components"`
	Awaiting        types.Int64 `tfsdk:"awaiting"`
	BySeverity      types.Map   `tfsdk:"by_severity"`
	Unevaluated     types.Map   `tfsdk:"unevaluated"`
}

type imageAdvisoryVulnModel struct {
	ID       types.String                `tfsdk:"id"`
	Aliases  types.List                  `tfsdk:"aliases"`
	Severity types.String                `tfsdk:"severity"`
	Summary  types.String                `tfsdk:"summary"`
	Fixable  types.Bool                  `tfsdk:"fixable"`
	Blocks   types.Bool                  `tfsdk:"blocks"`
	Excepted types.Bool                  `tfsdk:"excepted"`
	Packages []imageAdvisoryPackageModel `tfsdk:"packages"`
}

type imageAdvisoryPackageModel struct {
	Purl    types.String `tfsdk:"purl"`
	FixedIn types.String `tfsdk:"fixed_in"`
	Layer   types.String `tfsdk:"layer"`
}

type imageAdvisoryUnevaluatedModel struct {
	Code   types.String `tfsdk:"code"`
	Detail types.String `tfsdk:"detail"`
	Purls  types.List   `tfsdk:"purls"`
}

func (d *imageAdvisoriesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_image_advisories"
}

func (d *imageAdvisoriesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	computed := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{Computed: true, MarkdownDescription: desc}
	}
	count := func(desc string) schema.Int64Attribute {
		return schema.Int64Attribute{Computed: true, MarkdownDescription: desc}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "The advisory evaluation of one mirrored container image " +
			"(`GET /tenants/{tenant_id}/image-advisories`; needs the `sbom:read` permission in " +
			"`tenant_id`): the packages the image's SBOM lists, checked against OSV advisories in " +
			"the background after the image is cached. **`state = \"not_evaluated\"` (with a " +
			"`reason`) means nothing is known yet, never that the image is clean**; `stale` means " +
			"the advisory data changed since and a new evaluation is queued, so the findings are " +
			"the last evaluation's. Packages that cannot be checked are listed in `unevaluated`, " +
			"by reason, and `blocks` marks the vulnerabilities that refuse a later pull in block mode.",
		Attributes: map[string]schema.Attribute{
			"id":        computed("`tenant_id/name/digest`."),
			"tenant_id": schema.StringAttribute{Required: true},
			"name":      schema.StringAttribute{Required: true, MarkdownDescription: "The repository name, e.g. `library/nginx`."},
			"digest":    schema.StringAttribute{Required: true, MarkdownDescription: "The image manifest digest (`sha256:<hex>`)."},
			"state": computed("`not_evaluated`, `pending`, `evaluated` or `stale`. `not_evaluated` means nothing " +
				"is known yet, never that the image is clean; `stale` means the findings are the last " +
				"evaluation's and the advisory data changed since."),
			"reason":       computed("Why the state is `not_evaluated` or `pending`: `no_sbom`, `sbom_pending`, `sbom_failed` or `queued`; empty otherwise."),
			"mode":         computed("The tenant's `advisory_image_mode`: `off`, `report` or `block`."),
			"floor":        computed("The severity at or above which a fixable vulnerability blocks in block mode: `advisory_block_severity`, else `high`."),
			"evaluated_at": computed("When the image was last evaluated; empty when it never was."),
			"awaiting": schema.ListAttribute{
				Computed: true, ElementType: types.StringType,
				MarkdownDescription: "The purls of the packages whose advisory data has not finished syncing, so are not evaluated yet.",
			},
			"summary": schema.SingleNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Counts of the findings; null when the server sent none.",
				Attributes: map[string]schema.Attribute{
					"vulnerabilities": count("Vulnerabilities found, each counted once."),
					"fixable":         count("Vulnerabilities with a fixed release newer than what the image has, for at least one package they affect."),
					"undecided":       count("Records that named a package but whose versions could not be compared with it."),
					"components":      count("Packages that can be evaluated."),
					"awaiting":        count("Packages whose advisory data has not finished syncing, so are not evaluated yet."),
					"by_severity": schema.MapAttribute{
						Computed: true, ElementType: types.Int64Type,
						MarkdownDescription: "Vulnerabilities by severity.",
					},
					"unevaluated": schema.MapAttribute{
						Computed: true, ElementType: types.Int64Type,
						MarkdownDescription: "Packages that cannot be evaluated, by reason.",
					},
				},
			},
			"vulnerabilities": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "The vulnerabilities found, each counted once (by CVE where there is one), most severe first.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": computed("The CVE when its advisories name one, else the advisory's id."),
						"aliases": schema.ListAttribute{
							Computed: true, ElementType: types.StringType,
							MarkdownDescription: "The other ids the vulnerability goes by.",
						},
						"severity": computed("The highest severity any advisory gives."),
						"summary":  computed("A one-line description."),
						"fixable":  schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether a fixed release is newer than what the image has, for at least one package."},
						"blocks":   schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether it refuses a pull of this image in block mode."},
						"excepted": schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether it would block, but exceptions cover every package with a fix."},
						"packages": schema.ListNestedAttribute{
							Computed:            true,
							MarkdownDescription: "The image's packages it affects.",
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"purl":     computed("The package URL."),
									"fixed_in": computed("The fixed release newer than the package's; empty when no advisory gives one."),
									"layer":    computed("The digest of the image layer the package is in; empty when unknown."),
								},
							},
						},
					},
				},
			},
			"unevaluated": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "The packages that cannot be evaluated, grouped by reason.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"code":   computed("`no_advisory_source`, `unmatchable`, `unknown_release`, `generic_binary`, `unparseable_version` or `unparseable_purl`."),
						"detail": computed("What the reason is about (e.g. `amzn`, `redhat`, `python`); empty when nothing more."),
						"purls": schema.ListAttribute{
							Computed: true, ElementType: types.StringType,
							MarkdownDescription: "The packages' URLs.",
						},
					},
				},
			},
		},
	}
}

func (d *imageAdvisoriesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureDataSourceClient(req, &resp.Diagnostics)
}

func (d *imageAdvisoriesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config imageAdvisoriesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	r, err := d.client.GetImageAdvisories(ctx, config.TenantID.ValueString(), config.Name.ValueString(), config.Digest.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_image_advisories", err.Error())
		return
	}

	model := config
	model.ID = types.StringValue(config.TenantID.ValueString() + "/" + config.Name.ValueString() + "/" + config.Digest.ValueString())
	model.State = types.StringValue(r.State)
	model.Reason = types.StringValue(r.Reason)
	model.Mode = types.StringValue(r.Mode)
	model.Floor = types.StringValue(r.Floor)
	model.EvaluatedAt = types.StringValue(r.EvaluatedAt)
	model.Awaiting = stringList(ctx, r.Awaiting, &resp.Diagnostics)
	model.Summary = nil
	if s := r.Summary; s != nil {
		model.Summary = &imageAdvisorySummaryModel{
			Vulnerabilities: types.Int64Value(int64(s.Vulnerabilities)),
			Fixable:         types.Int64Value(int64(s.Fixable)),
			Undecided:       types.Int64Value(int64(s.Undecided)),
			Components:      types.Int64Value(int64(s.Components)),
			Awaiting:        types.Int64Value(int64(s.Awaiting)),
			BySeverity:      int64Map(ctx, s.BySeverity, &resp.Diagnostics),
			Unevaluated:     int64Map(ctx, s.Unevaluated, &resp.Diagnostics),
		}
	}
	model.Vulnerabilities = []imageAdvisoryVulnModel{}
	for _, v := range r.Vulnerabilities {
		vm := imageAdvisoryVulnModel{
			ID:       types.StringValue(v.ID),
			Aliases:  stringList(ctx, v.Aliases, &resp.Diagnostics),
			Severity: types.StringValue(v.Severity),
			Summary:  types.StringValue(v.Summary),
			Fixable:  types.BoolValue(v.Fixable),
			Blocks:   types.BoolValue(v.Blocks),
			Excepted: types.BoolValue(v.Excepted),
			Packages: []imageAdvisoryPackageModel{},
		}
		for _, p := range v.Packages {
			vm.Packages = append(vm.Packages, imageAdvisoryPackageModel{
				Purl:    types.StringValue(p.Purl),
				FixedIn: types.StringValue(p.FixedIn),
				Layer:   types.StringValue(p.Layer),
			})
		}
		model.Vulnerabilities = append(model.Vulnerabilities, vm)
	}
	model.Unevaluated = []imageAdvisoryUnevaluatedModel{}
	for _, u := range r.Unevaluated {
		model.Unevaluated = append(model.Unevaluated, imageAdvisoryUnevaluatedModel{
			Code:   types.StringValue(u.Code),
			Detail: types.StringValue(u.Detail),
			Purls:  stringList(ctx, u.Purls, &resp.Diagnostics),
		})
	}
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

// stringList converts s to a list value, nil to an empty (not null) list.
func stringList(ctx context.Context, s []string, diags *diag.Diagnostics) types.List {
	l, d := types.ListValueFrom(ctx, types.StringType, orEmptyStrings(s))
	diags.Append(d...)
	return l
}

// int64Map converts m to a map(number) value, nil to an empty (not null) map.
func int64Map(ctx context.Context, m map[string]int, diags *diag.Diagnostics) types.Map {
	out := make(map[string]int64, len(m))
	for k, v := range m {
		out[k] = int64(v)
	}
	mv, d := types.MapValueFrom(ctx, types.Int64Type, out)
	diags.Append(d...)
	return mv
}
