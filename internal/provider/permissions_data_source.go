package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ datasource.DataSource              = &permissionsDataSource{}
	_ datasource.DataSourceWithConfigure = &permissionsDataSource{}
)

func NewPermissionsDataSource() datasource.DataSource {
	return &permissionsDataSource{}
}

type permissionsDataSource struct {
	client *kurraclient.Client
}

type permissionsDataSourceModel struct {
	ID          types.String      `tfsdk:"id"`
	Permissions []permissionModel `tfsdk:"permissions"`
}

type permissionModel struct {
	Key         types.String `tfsdk:"key"`
	Description types.String `tfsdk:"description"`
}

func (d *permissionsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_permissions"
}

func (d *permissionsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The full catalog of RBAC permission keys kurra's server recognizes " +
			"(`GET /api/v1/permissions`), the same registry `kurra_role.permissions` values are " +
			"validated against. Not tenant- or org-scoped; identical for every caller.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Always `\"permissions\"`, as this data source has no natural key.",
			},
			"permissions": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"key":         schema.StringAttribute{Computed: true},
						"description": schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *permissionsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureDataSourceClient(req, &resp.Diagnostics)
}

func (d *permissionsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	perms, err := d.client.ListPermissions(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_permissions", err.Error())
		return
	}

	model := permissionsDataSourceModel{ID: types.StringValue("permissions")}
	for _, p := range perms {
		model.Permissions = append(model.Permissions, permissionModel{
			Key:         types.StringValue(p.Key),
			Description: types.StringValue(p.Description),
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}
