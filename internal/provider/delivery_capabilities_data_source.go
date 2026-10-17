package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ datasource.DataSource              = &deliveryCapabilitiesDataSource{}
	_ datasource.DataSourceWithConfigure = &deliveryCapabilitiesDataSource{}
)

func NewDeliveryCapabilitiesDataSource() datasource.DataSource {
	return &deliveryCapabilitiesDataSource{}
}

type deliveryCapabilitiesDataSource struct {
	client *kurraclient.Client
}

type deliveryCapabilitiesDataSourceModel struct {
	ID           types.String              `tfsdk:"id"`
	Capabilities []deliveryCapabilityModel `tfsdk:"capabilities"`
}

type deliveryCapabilityModel struct {
	Ecosystem          types.String `tfsdk:"ecosystem"`
	Kind               types.String `tfsdk:"kind"`
	Addressing         types.String `tfsdk:"addressing"`
	Redirect           types.Bool   `tfsdk:"redirect"`
	ProxyOnlyReason    types.String `tfsdk:"proxy_only_reason"`
	RedirectableRoutes types.List   `tfsdk:"redirectable_routes"`
	AlwaysProxied      types.List   `tfsdk:"always_proxied"`
	Warnings           types.List   `tfsdk:"warnings"`
}

func (d *deliveryCapabilitiesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_delivery_capabilities"
}

func (d *deliveryCapabilitiesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "What `delivery_mode = \"redirect\"` can do for each kind of registry " +
			"(`GET /delivery-capabilities`, readable by any authenticated token): whether it is " +
			"possible at all, which routes redirect, what always streams through kurra, and the " +
			"warnings to read before choosing it. Use it to decide a `kurra_registry`'s " +
			"`delivery_mode` setting; redirect is also only used when the tenant's storage " +
			"(`kurra_bucket`) `can_presign`. The answer is static for a given server.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Always `\"delivery_capabilities\"`, as this data source has no natural key.",
			},
			"capabilities": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "One entry per ecosystem, kind and addressing (helm has a classic, path-addressed form and an OCI, hostname-addressed one).",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"ecosystem":         schema.StringAttribute{Computed: true},
						"kind":              schema.StringAttribute{Computed: true, MarkdownDescription: "`mirror` or `hosted`."},
						"addressing":        schema.StringAttribute{Computed: true, MarkdownDescription: "`path` or `hostname`."},
						"redirect":          schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether redirect is possible at all. False means proxy only, for the reason in `proxy_only_reason`."},
						"proxy_only_reason": schema.StringAttribute{Computed: true},
						"redirectable_routes": schema.ListAttribute{
							Computed: true, ElementType: types.StringType,
							MarkdownDescription: "The routes that redirect in redirect mode; every other route always streams.",
						},
						"always_proxied": schema.ListAttribute{
							Computed: true, ElementType: types.StringType,
							MarkdownDescription: "What never redirects, even in redirect mode.",
						},
						"warnings": schema.ListAttribute{
							Computed: true, ElementType: types.StringType,
							MarkdownDescription: "What an admin should know before choosing redirect.",
						},
					},
				},
			},
		},
	}
}

func (d *deliveryCapabilitiesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureDataSourceClient(req, &resp.Diagnostics)
}

func (d *deliveryCapabilitiesDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	caps, err := d.client.ListDeliveryCapabilities(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_delivery_capabilities", err.Error())
		return
	}

	model := deliveryCapabilitiesDataSourceModel{ID: types.StringValue("delivery_capabilities"), Capabilities: []deliveryCapabilityModel{}}
	for _, c := range caps {
		routes, diags := types.ListValueFrom(ctx, types.StringType, orEmptyStrings(c.RedirectableRoutes))
		resp.Diagnostics.Append(diags...)
		proxied, diags := types.ListValueFrom(ctx, types.StringType, orEmptyStrings(c.AlwaysProxied))
		resp.Diagnostics.Append(diags...)
		warnings, diags := types.ListValueFrom(ctx, types.StringType, orEmptyStrings(c.Warnings))
		resp.Diagnostics.Append(diags...)
		model.Capabilities = append(model.Capabilities, deliveryCapabilityModel{
			Ecosystem:          types.StringValue(c.Ecosystem),
			Kind:               types.StringValue(c.Kind),
			Addressing:         types.StringValue(c.Addressing),
			Redirect:           types.BoolValue(c.Redirect),
			ProxyOnlyReason:    types.StringValue(c.ProxyOnlyReason),
			RedirectableRoutes: routes,
			AlwaysProxied:      proxied,
			Warnings:           warnings,
		})
	}
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

// orEmptyStrings maps nil to an empty (not null) list, so a configuration can
// iterate or take length() of an absent list.
func orEmptyStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
