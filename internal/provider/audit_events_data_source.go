package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var (
	_ datasource.DataSource              = &auditEventsDataSource{}
	_ datasource.DataSourceWithConfigure = &auditEventsDataSource{}
)

func NewAuditEventsDataSource() datasource.DataSource {
	return &auditEventsDataSource{}
}

type auditEventsDataSource struct {
	client *kurraclient.Client
}

type auditEventsDataSourceModel struct {
	TenantID   types.String      `tfsdk:"tenant_id"`
	Action     types.String      `tfsdk:"action"`
	From       types.String      `tfsdk:"from"`
	To         types.String      `tfsdk:"to"`
	Cursor     types.String      `tfsdk:"cursor"`
	Limit      types.Int64       `tfsdk:"limit"`
	Events     []auditEventModel `tfsdk:"events"`
	HasMore    types.Bool        `tfsdk:"has_more"`
	NextCursor types.String      `tfsdk:"next_cursor"`
}

type auditEventModel struct {
	Action         types.String `tfsdk:"action"`
	Actor          types.String `tfsdk:"actor"`
	Artifact       types.String `tfsdk:"artifact"`
	Detail         types.String `tfsdk:"detail"`
	OrganizationID types.String `tfsdk:"organization_id"`
	TenantID       types.String `tfsdk:"tenant_id"`
	CreatedAt      types.String `tfsdk:"created_at"`
}

func (d *auditEventsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_audit_events"
}

func (d *auditEventsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A page of a tenant's durable audit trail " +
			"(`GET /tenants/{tenant_id}/audit-events`); see kurra's internal/audit for the " +
			"hash-chain tamper-evidence this list surfaces. Returns one page; use " +
			"`cursor`/`limit` (mirroring the API's own pagination) to fetch further pages, and " +
			"the computed `has_more`/`next_cursor` to know whether more exist. This is the " +
			"tenant-scoped trail only; org-level events (`GET /organizations/{org_id}/audit-events`) " +
			"aren't covered by this data source.",
		Attributes: map[string]schema.Attribute{
			"tenant_id":   schema.StringAttribute{Required: true},
			"action":      schema.StringAttribute{Optional: true},
			"from":        schema.StringAttribute{Optional: true, MarkdownDescription: "RFC 3339 timestamp, inclusive lower bound."},
			"to":          schema.StringAttribute{Optional: true, MarkdownDescription: "RFC 3339 timestamp, exclusive upper bound."},
			"cursor":      schema.StringAttribute{Optional: true},
			"limit":       schema.Int64Attribute{Optional: true},
			"has_more":    schema.BoolAttribute{Computed: true},
			"next_cursor": schema.StringAttribute{Computed: true},
			"events": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"action":          schema.StringAttribute{Computed: true},
						"actor":           schema.StringAttribute{Computed: true},
						"artifact":        schema.StringAttribute{Computed: true},
						"detail":          schema.StringAttribute{Computed: true},
						"organization_id": schema.StringAttribute{Computed: true},
						"tenant_id":       schema.StringAttribute{Computed: true},
						"created_at":      schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *auditEventsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configureDataSourceClient(req, &resp.Diagnostics)
}

func (d *auditEventsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config auditEventsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	events, meta, err := d.client.ListAuditEvents(ctx, config.TenantID.ValueString(), kurraclient.AuditEventFilter{
		Action: config.Action.ValueString(),
		From:   config.From.ValueString(),
		To:     config.To.ValueString(),
		Cursor: config.Cursor.ValueString(),
		Limit:  int(config.Limit.ValueInt64()),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error reading kurra_audit_events", err.Error())
		return
	}

	model := config
	model.HasMore = types.BoolValue(meta.HasMore)
	model.NextCursor = types.StringValue(meta.NextCursor)
	model.Events = nil
	for _, e := range events {
		model.Events = append(model.Events, auditEventModel{
			Action:         types.StringValue(e.Action),
			Actor:          types.StringValue(e.Actor),
			Artifact:       types.StringValue(e.Artifact),
			Detail:         types.StringValue(e.Detail),
			OrganizationID: types.StringValue(e.OrganizationID),
			TenantID:       types.StringValue(e.TenantID),
			CreatedAt:      types.StringValue(e.CreatedAt),
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}
