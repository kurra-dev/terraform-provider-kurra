package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ datasource.DataSource              = &orgRolesDataSource{}
	_ datasource.DataSourceWithConfigure = &orgRolesDataSource{}
)

func NewOrgRolesDataSource() datasource.DataSource {
	return &orgRolesDataSource{}
}

type orgRolesDataSource struct {
	client *kurraclient.Client
}

type orgRolesDataSourceModel struct {
	ID             types.String   `tfsdk:"id"`
	OrganizationID types.String   `tfsdk:"organization_id"`
	Roles          []orgRoleModel `tfsdk:"roles"`
}

type orgRoleModel struct {
	Name        types.String `tfsdk:"name"`
	Permissions types.List   `tfsdk:"permissions"`
	Licensed    types.Bool   `tfsdk:"licensed"`
}

func (d *orgRolesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_org_roles"
}

func (d *orgRolesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The built-in organization roles and the permissions each grants " +
			"(`GET /organizations/{org_id}/roles`; needs the `organizations:read` permission on `organization_id`, " +
			"held by the owner, auditor and viewer organization roles). `licensed` is false for a role that needs " +
			"the advanced RBAC entitlement this organization lacks.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The `organization_id`.",
			},
			"organization_id": schema.StringAttribute{Required: true},
			"roles": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{Computed: true, MarkdownDescription: "The role, e.g. `owner`."},
						"permissions": schema.ListAttribute{
							Computed: true, ElementType: types.StringType,
							MarkdownDescription: "The permissions the role grants.",
						},
						"licensed": schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether this organization may assign the role."},
					},
				},
			},
		},
	}
}

func (d *orgRolesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureDataSourceClient(req, &resp.Diagnostics)
}

func (d *orgRolesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config orgRolesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	roles, err := d.client.ListOrgRoles(ctx, config.OrganizationID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_org_roles", err.Error())
		return
	}

	model := config
	model.ID = types.StringValue(config.OrganizationID.ValueString())
	model.Roles = []orgRoleModel{}
	for _, r := range roles {
		perms, diags := types.ListValueFrom(ctx, types.StringType, orEmptyStrings(r.Permissions))
		resp.Diagnostics.Append(diags...)
		model.Roles = append(model.Roles, orgRoleModel{
			Name:        types.StringValue(r.Role),
			Permissions: perms,
			Licensed:    types.BoolValue(r.Licensed),
		})
	}
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}
