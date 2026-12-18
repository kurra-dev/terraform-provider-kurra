package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ datasource.DataSource              = &signingKeysDataSource{}
	_ datasource.DataSourceWithConfigure = &signingKeysDataSource{}
)

func NewSigningKeysDataSource() datasource.DataSource {
	return &signingKeysDataSource{}
}

type signingKeysDataSource struct {
	client *kurraclient.Client
}

type signingKeysDataSourceModel struct {
	ID       types.String      `tfsdk:"id"`
	TenantID types.String      `tfsdk:"tenant_id"`
	Keys     []signingKeyModel `tfsdk:"keys"`
}

type signingKeyModel struct {
	KeyID       types.String              `tfsdk:"key_id"`
	KeyType     types.String              `tfsdk:"key_type"`
	Algorithm   types.String              `tfsdk:"algorithm"`
	Bits        types.Int64               `tfsdk:"bits"`
	Fingerprint types.String              `tfsdk:"fingerprint"`
	ExpiresAt   types.String              `tfsdk:"expires_at"`
	Registries  []signingKeyRegistryModel `tfsdk:"registries"`
}

type signingKeyRegistryModel struct {
	RegistryID  types.String `tfsdk:"registry_id"`
	KeyID       types.String `tfsdk:"key_id"`
	Slug        types.String `tfsdk:"slug"`
	DisplayName types.String `tfsdk:"display_name"`
	Label       types.String `tfsdk:"label"`
	Ecosystem   types.String `tfsdk:"ecosystem"`
	Kind        types.String `tfsdk:"kind"`
	AddedAt     types.String `tfsdk:"added_at"`
	RevokedAt   types.String `tfsdk:"revoked_at"`
}

func (d *signingKeysDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_signing_keys"
}

func (d *signingKeysDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	computed := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{Computed: true, MarkdownDescription: desc}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "The signing keys registered on a tenant's registries " +
			"(`GET /tenants/{tenant_id}/signing-keys`; needs the `registries:admin` permission in " +
			"`tenant_id`). Each entry is one public key (a key type and fingerprint) with every " +
			"active registry it is registered on, so a key reused across registries is listed once. " +
			"Revoked registrations stay listed with `revoked_at` set, and the key of a removed " +
			"registry is left out. To revoke a key on a registry, use that registry's `key_id`.",
		Attributes: map[string]schema.Attribute{
			"id":        computed("The `tenant_id`."),
			"tenant_id": schema.StringAttribute{Required: true},
			"keys": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"key_id":      computed("The key's id."),
						"key_type":    computed("The key type."),
						"algorithm":   computed("The key algorithm."),
						"bits":        schema.Int64Attribute{Computed: true, MarkdownDescription: "The key size in bits."},
						"fingerprint": computed("The key fingerprint."),
						"expires_at":  computed("When the key itself expires; null when it does not."),
						"registries": schema.ListNestedAttribute{
							Computed:            true,
							MarkdownDescription: "Where the key is registered, revoked registrations included, ordered by registry name.",
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"registry_id":  computed("The registry."),
									"key_id":       computed("The id of the key's row on this registry, the one to revoke there."),
									"slug":         computed("The registry's slug."),
									"display_name": computed("The registry's display name."),
									"label":        computed("The key's label on this registry."),
									"ecosystem":    computed("The registry's ecosystem."),
									"kind":         computed("The registry's kind: `mirror` or `hosted`."),
									"added_at":     computed("When the key was registered on this registry."),
									"revoked_at":   computed("When the key was revoked on this registry only; null when it is not revoked."),
								},
							},
						},
					},
				},
			},
		},
	}
}

func (d *signingKeysDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureDataSourceClient(req, &resp.Diagnostics)
}

func (d *signingKeysDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config signingKeysDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	keys, err := d.client.ListSigningKeys(ctx, config.TenantID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_signing_keys", err.Error())
		return
	}

	model := config
	model.ID = config.TenantID
	model.Keys = []signingKeyModel{}
	for _, k := range keys {
		km := signingKeyModel{
			KeyID:       types.StringValue(k.KeyID),
			KeyType:     types.StringValue(k.KeyType),
			Algorithm:   types.StringValue(k.Algorithm),
			Bits:        types.Int64Value(int64(k.Bits)),
			Fingerprint: types.StringValue(k.Fingerprint),
			ExpiresAt:   types.StringPointerValue(k.ExpiresAt),
			Registries:  []signingKeyRegistryModel{},
		}
		for _, r := range k.Registries {
			km.Registries = append(km.Registries, signingKeyRegistryModel{
				RegistryID:  types.StringValue(r.RegistryID),
				KeyID:       types.StringValue(r.KeyID),
				Slug:        types.StringValue(r.Slug),
				DisplayName: types.StringValue(r.DisplayName),
				Label:       types.StringValue(r.Label),
				Ecosystem:   types.StringValue(r.Ecosystem),
				Kind:        types.StringValue(r.Kind),
				AddedAt:     types.StringValue(r.AddedAt),
				RevokedAt:   types.StringPointerValue(r.RevokedAt),
			})
		}
		model.Keys = append(model.Keys, km)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}
