package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ datasource.DataSource              = &tenantRolesDataSource{}
	_ datasource.DataSourceWithConfigure = &tenantRolesDataSource{}
)

func NewTenantRolesDataSource() datasource.DataSource {
	return &tenantRolesDataSource{}
}

type tenantRolesDataSource struct {
	client *kurraclient.Client
}

type tenantRolesDataSourceModel struct {
	ID             types.String      `tfsdk:"id"`
	OrganizationID types.String      `tfsdk:"organization_id"`
	TenantID       types.String      `tfsdk:"tenant_id"`
	Roles          []tenantRoleModel `tfsdk:"roles"`
}

type tenantRoleModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	IsSystem    types.Bool   `tfsdk:"is_system"`
	Permissions types.List   `tfsdk:"permissions"`
	TenantID    types.String `tfsdk:"tenant_id"`
	MemberCount types.Int64  `tfsdk:"member_count"`
	TokenCount  types.Int64  `tfsdk:"token_count"`
	CreatedAt   types.String `tfsdk:"created_at"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
}

func (d *tenantRolesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tenant_roles"
}

func (d *tenantRolesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	computed := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{Computed: true, MarkdownDescription: desc}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Every system role plus `tenant_id`'s own custom roles (`kurra_role`), as " +
			"`GET /tenants/{tenant_id}/roles` answers, read through the organization " +
			"(`GET /organizations/{org_id}/tenants/{tenant_id}/roles`; needs the `org_tenants:read` permission on " +
			"`organization_id`). It works with an organization-level token from any tenant of the organization, " +
			"or none.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`organization_id/tenant_id`.",
			},
			"organization_id": schema.StringAttribute{Required: true},
			"tenant_id":       schema.StringAttribute{Required: true, MarkdownDescription: "The tenant whose roles to list."},
			"roles": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":          computed("The role's id."),
						"name":        computed("The role's name."),
						"description": computed("The role's description; empty when it has none."),
						"is_system":   schema.BoolAttribute{Computed: true, MarkdownDescription: "True for a built-in role, which cannot be changed."},
						"permissions": schema.ListAttribute{
							Computed: true, ElementType: types.StringType,
							MarkdownDescription: "The permissions the role grants.",
						},
						"tenant_id":    computed("The tenant a custom role belongs to; empty for a system role."),
						"member_count": schema.Int64Attribute{Computed: true, MarkdownDescription: "How many of the tenant's users hold the role."},
						"token_count":  schema.Int64Attribute{Computed: true, MarkdownDescription: "How many of the tenant's tokens hold the role."},
						"created_at":   computed("When the role was created."),
						"updated_at":   computed("When the role last changed."),
					},
				},
			},
		},
	}
}

func (d *tenantRolesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureDataSourceClient(req, &resp.Diagnostics)
}

func (d *tenantRolesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config tenantRolesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	roles, err := d.client.ListOrgTenantRoles(ctx, config.OrganizationID.ValueString(), config.TenantID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_tenant_roles", err.Error())
		return
	}

	model := config
	model.ID = types.StringValue(config.OrganizationID.ValueString() + "/" + config.TenantID.ValueString())
	model.Roles = []tenantRoleModel{}
	for _, r := range roles {
		perms, diags := types.ListValueFrom(ctx, types.StringType, orEmptyStrings(r.Permissions))
		resp.Diagnostics.Append(diags...)
		model.Roles = append(model.Roles, tenantRoleModel{
			ID:          types.StringValue(r.ID),
			Name:        types.StringValue(r.Name),
			Description: types.StringValue(r.Description),
			IsSystem:    types.BoolValue(r.IsSystem),
			Permissions: perms,
			TenantID:    types.StringValue(r.TenantID),
			MemberCount: types.Int64Value(int64(r.MemberCount)),
			TokenCount:  types.Int64Value(int64(r.TokenCount)),
			CreatedAt:   types.StringValue(r.CreatedAt),
			UpdatedAt:   types.StringValue(r.UpdatedAt),
		})
	}
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}
