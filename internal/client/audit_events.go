package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// AuditEvent is one row of kurra's durable, tenant-wide audit trail
// (GET /tenants/{tenant_id}/audit-events); see internal/audit in the
// kurra monorepo for the hash-chain tamper-evidence this list surfaces.
type AuditEvent struct {
	Action         string
	Actor          string
	Artifact       string
	Detail         string
	OrganizationID string
	TenantID       string
	CreatedAt      string
}

// AuditEventFilter is ListAuditEvents' optional query filter/pagination
// input. A zero value is omitted from the request.
type AuditEventFilter struct {
	Action string
	From   string
	To     string
	Cursor string
	Limit  int
}

// ListAuditEvents returns one page of tenantID's audit trail matching
// filter.
func (c *Client) ListAuditEvents(ctx context.Context, tenantID string, filter AuditEventFilter) ([]AuditEvent, PageMeta, error) {
	params := &gen.GetApiV1TenantsTenantIdAuditEventsParams{}
	if filter.Action != "" {
		params.Action = ptr(filter.Action)
	}
	if filter.From != "" {
		params.From = ptr(filter.From)
	}
	if filter.To != "" {
		params.To = ptr(filter.To)
	}
	if filter.Cursor != "" {
		params.Cursor = ptr(filter.Cursor)
	}
	if filter.Limit != 0 {
		params.Limit = ptr(filter.Limit)
	}

	resp, err := c.gen.GetApiV1TenantsTenantIdAuditEventsWithResponse(ctx, tenantID, params)
	if err != nil {
		return nil, PageMeta{}, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, PageMeta{}, parseError(resp.StatusCode(), resp.Body)
	}

	var out []AuditEvent
	for _, e := range deref(resp.JSON200.Data) {
		out = append(out, AuditEvent{
			Action:         e.Action,
			Actor:          e.Actor,
			Artifact:       deref(e.Artifact),
			Detail:         deref(e.Detail),
			OrganizationID: deref(e.OrganizationId),
			TenantID:       deref(e.TenantId),
			CreatedAt:      e.CreatedAt,
		})
	}
	return out, pageMetaFromGen(resp.JSON200.Meta), nil
}
