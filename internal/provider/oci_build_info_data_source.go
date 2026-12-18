package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ datasource.DataSource              = &ociBuildInfoDataSource{}
	_ datasource.DataSourceWithConfigure = &ociBuildInfoDataSource{}
)

func NewOCIBuildInfoDataSource() datasource.DataSource {
	return &ociBuildInfoDataSource{}
}

type ociBuildInfoDataSource struct {
	client *kurraclient.Client
}

type ociBuildInfoDataSourceModel struct {
	ID         types.String        `tfsdk:"id"`
	TenantID   types.String        `tfsdk:"tenant_id"`
	Name       types.String        `tfsdk:"name"`
	Digest     types.String        `tfsdk:"digest"`
	RegistryID types.String        `tfsdk:"registry_id"`
	Builds     []ociBuildInfoModel `tfsdk:"builds"`
}

type ociBuildInfoModel struct {
	RegistryID  types.String              `tfsdk:"registry_id"`
	State       types.String              `tfsdk:"state"`
	Mode        types.String              `tfsdk:"mode"`
	Reason      types.String              `tfsdk:"reason"`
	ReportedBy  types.String              `tfsdk:"reported_by"`
	CheckedAt   types.String              `tfsdk:"checked_at"`
	Annotations ociBuildAnnotationsModel  `tfsdk:"annotations"`
	Attestation *ociBuildAttestationModel `tfsdk:"attestation"`
}

type ociBuildAnnotationsModel struct {
	BaseName   types.String `tfsdk:"base_name"`
	BaseDigest types.String `tfsdk:"base_digest"`
	Source     types.String `tfsdk:"source"`
	Revision   types.String `tfsdk:"revision"`
}

type ociBuildAttestationModel struct {
	PredicateType       types.String            `tfsdk:"predicate_type"`
	BuilderID           types.String            `tfsdk:"builder_id"`
	SourceRepository    types.String            `tfsdk:"source_repository"`
	SourceRef           types.String            `tfsdk:"source_ref"`
	SourcePath          types.String            `tfsdk:"source_path"`
	Dockerfile          types.String            `tfsdk:"dockerfile"`
	DockerfileTruncated types.Bool              `tfsdk:"dockerfile_truncated"`
	SubjectMatches      types.Bool              `tfsdk:"subject_matches"`
	AttestationDigest   types.String            `tfsdk:"attestation_digest"`
	StatementDigest     types.String            `tfsdk:"statement_digest"`
	Materials           []ociBuildMaterialModel `tfsdk:"materials"`
}

type ociBuildMaterialModel struct {
	Ref      types.String `tfsdk:"ref"`
	Digest   types.String `tfsdk:"digest"`
	Platform types.String `tfsdk:"platform"`
	Frontend types.Bool   `tfsdk:"frontend"`
}

func (d *ociBuildInfoDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_oci_build_info"
}

func (d *ociBuildInfoDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	computed := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{Computed: true, MarkdownDescription: desc}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "The build information of one platform image pulled through a Docker mirror " +
			"(`GET /tenants/{tenant_id}/oci-images/build-info`; needs the `oci_images:read` permission " +
			"in `tenant_id`): its base image, source and revision annotations, and what its BuildKit " +
			"SLSA provenance says (builder, source, the images the build pulled in, the Dockerfile). " +
			"One entry in `builds` per mirror the image was pulled through, leaving out any the caller " +
			"may not reach. **The upstream reports all of it and none of it is verified.** `builds` is " +
			"empty, not an error, for an image no Docker mirror has recorded.",
		Attributes: map[string]schema.Attribute{
			"id":          computed("`tenant_id/name/digest`, with `/registry_id` appended when set."),
			"tenant_id":   schema.StringAttribute{Required: true},
			"name":        schema.StringAttribute{Required: true, MarkdownDescription: "The repository name, e.g. `library/nginx`."},
			"digest":      schema.StringAttribute{Required: true, MarkdownDescription: "The platform manifest digest (`sha256:<hex>`)."},
			"registry_id": schema.StringAttribute{Optional: true, MarkdownDescription: "Only this mirror registry's entry."},
			"builds": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "One entry per mirror the image was pulled through; empty when none recorded it.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"registry_id": computed("The mirror registry."),
						"state": computed("Where reading the provenance stands: `fetched`, `none`, `pending`, `not_cached`, " +
							"`skipped`, `unsupported`, `unlinked`, `too_large`, `malformed` or `error`."),
						"mode":        computed("The mirror's `build_info` setting with `auto` resolved: `fetch`, `cache` or `off`."),
						"reason":      computed("Why the provenance was not read, when it was not; empty otherwise."),
						"reported_by": computed("The upstream registry host the information came from."),
						"checked_at":  computed("When the provenance was last checked; empty when never."),
						"annotations": schema.SingleNestedAttribute{
							Computed:            true,
							MarkdownDescription: "The image's OCI annotations; each empty when absent.",
							Attributes: map[string]schema.Attribute{
								"base_name":   computed("The base image (`org.opencontainers.image.base.name`)."),
								"base_digest": computed("The base image's digest (`org.opencontainers.image.base.digest`)."),
								"source":      computed("The source repository (`org.opencontainers.image.source`)."),
								"revision":    computed("The source revision (`org.opencontainers.image.revision`)."),
							},
						},
						"attestation": schema.SingleNestedAttribute{
							Computed:            true,
							MarkdownDescription: "What the BuildKit SLSA provenance says; null when there is none.",
							Attributes: map[string]schema.Attribute{
								"predicate_type":       computed("The provenance predicate type."),
								"builder_id":           computed("The builder; empty when not given."),
								"source_repository":    computed("The source repository; empty when not given."),
								"source_ref":           computed("The source ref; empty when not given."),
								"source_path":          computed("The path of the build definition in the source; empty when not given."),
								"dockerfile":           computed("The Dockerfile text the build embedded; empty when the provenance carries none."),
								"dockerfile_truncated": schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether `dockerfile` was cut short."},
								"subject_matches":      schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the provenance names this image's digest as its subject."},
								"attestation_digest":   computed("The digest of the attestation manifest."),
								"statement_digest":     computed("The digest of the in-toto statement."),
								"materials": schema.ListNestedAttribute{
									Computed:            true,
									MarkdownDescription: "The images the build pulled in.",
									NestedObject: schema.NestedAttributeObject{
										Attributes: map[string]schema.Attribute{
											"ref":      computed("The image reference."),
											"digest":   computed("Its digest; empty when not given."),
											"platform": computed("Its platform; empty when not given."),
											"frontend": schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether it is the BuildKit frontend (the Dockerfile syntax) image."},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

func (d *ociBuildInfoDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureDataSourceClient(req, &resp.Diagnostics)
}

func (d *ociBuildInfoDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config ociBuildInfoDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	builds, err := d.client.GetOCIBuildInfo(ctx, config.TenantID.ValueString(), config.Name.ValueString(), config.Digest.ValueString(), config.RegistryID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_oci_build_info", err.Error())
		return
	}

	model := config
	id := config.TenantID.ValueString() + "/" + config.Name.ValueString() + "/" + config.Digest.ValueString()
	if config.RegistryID.ValueString() != "" {
		id += "/" + config.RegistryID.ValueString()
	}
	model.ID = types.StringValue(id)
	model.Builds = []ociBuildInfoModel{}
	for _, b := range builds {
		bm := ociBuildInfoModel{
			RegistryID: types.StringValue(b.RegistryID),
			State:      types.StringValue(b.State),
			Mode:       types.StringValue(b.Mode),
			Reason:     types.StringValue(b.Reason),
			ReportedBy: types.StringValue(b.ReportedBy),
			CheckedAt:  types.StringValue(b.CheckedAt),
			Annotations: ociBuildAnnotationsModel{
				BaseName:   types.StringValue(b.Annotations.BaseName),
				BaseDigest: types.StringValue(b.Annotations.BaseDigest),
				Source:     types.StringValue(b.Annotations.Source),
				Revision:   types.StringValue(b.Annotations.Revision),
			},
		}
		if a := b.Attestation; a != nil {
			am := &ociBuildAttestationModel{
				PredicateType:       types.StringValue(a.PredicateType),
				BuilderID:           types.StringValue(a.BuilderID),
				SourceRepository:    types.StringValue(a.SourceRepository),
				SourceRef:           types.StringValue(a.SourceRef),
				SourcePath:          types.StringValue(a.SourcePath),
				Dockerfile:          types.StringValue(a.Dockerfile),
				DockerfileTruncated: types.BoolValue(a.DockerfileTruncated),
				SubjectMatches:      types.BoolValue(a.SubjectMatches),
				AttestationDigest:   types.StringValue(a.AttestationDigest),
				StatementDigest:     types.StringValue(a.StatementDigest),
				Materials:           []ociBuildMaterialModel{},
			}
			for _, m := range a.Materials {
				am.Materials = append(am.Materials, ociBuildMaterialModel{
					Ref:      types.StringValue(m.Ref),
					Digest:   types.StringValue(m.Digest),
					Platform: types.StringValue(m.Platform),
					Frontend: types.BoolValue(m.Frontend),
				})
			}
			bm.Attestation = am
		}
		model.Builds = append(model.Builds, bm)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}
