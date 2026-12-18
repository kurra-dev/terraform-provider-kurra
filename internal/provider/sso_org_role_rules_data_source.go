package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ datasource.DataSource              = &ssoOrgRoleRulesDataSource{}
	_ datasource.DataSourceWithConfigure = &ssoOrgRoleRulesDataSource{}
)

func NewSSOOrgRoleRulesDataSource() datasource.DataSource {
	return &ssoOrgRoleRulesDataSource{}
}

type ssoOrgRoleRulesDataSource struct {
	client *kurraclient.Client
}

type ssoOrgRoleRulesDataSourceModel struct {
	ID             types.String          `tfsdk:"id"`
	OrganizationID types.String          `tfsdk:"organization_id"`
	ConnectionID   types.String          `tfsdk:"connection_id"`
	Rules          []ssoOrgRoleRuleModel `tfsdk:"rules"`
}

type ssoOrgRoleRuleModel struct {
	Attribute types.String `tfsdk:"attribute"`
	Value     types.String `tfsdk:"value"`
	OrgRole   types.String `tfsdk:"org_role"`
}

func (d *ssoOrgRoleRulesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sso_org_role_rules"
}

func (d *ssoOrgRoleRulesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The rules that give an SSO connection's users an organization role from an identity " +
			"provider attribute (`GET /organizations/{org_id}/sso-connections/{connection_id}/org-role-rules`; " +
			"enterprise: needs the `sso` entitlement and the `sso_connections:read` permission on `organization_id`). " +
			"Only a connection from a self-hosted instance's config file has them (`auth.mapping.org_roles`); any " +
			"other connection answers an empty list. Ordered by attribute, value, then role.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`organization_id/connection_id`.",
			},
			"organization_id": schema.StringAttribute{Required: true},
			"connection_id":   schema.StringAttribute{Required: true, MarkdownDescription: "The `kurra_sso_connection` whose rules to list."},
			"rules": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"attribute": schema.StringAttribute{Computed: true, MarkdownDescription: "The identity provider attribute matched, e.g. `groups`."},
						"value":     schema.StringAttribute{Computed: true, MarkdownDescription: "The attribute value that grants the role."},
						"org_role":  schema.StringAttribute{Computed: true, MarkdownDescription: "The organization role granted (see `kurra_org_roles`)."},
					},
				},
			},
		},
	}
}

func (d *ssoOrgRoleRulesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureDataSourceClient(req, &resp.Diagnostics)
}

func (d *ssoOrgRoleRulesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config ssoOrgRoleRulesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rules, err := d.client.ListSSOOrgRoleRules(ctx, config.OrganizationID.ValueString(), config.ConnectionID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_sso_org_role_rules", err.Error())
		return
	}

	model := config
	model.ID = types.StringValue(config.OrganizationID.ValueString() + "/" + config.ConnectionID.ValueString())
	model.Rules = []ssoOrgRoleRuleModel{}
	for _, r := range rules {
		model.Rules = append(model.Rules, ssoOrgRoleRuleModel{
			Attribute: types.StringValue(r.Attribute),
			Value:     types.StringValue(r.Value),
			OrgRole:   types.StringValue(r.OrgRole),
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}
