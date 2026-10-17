# One page of a tenant's durable audit trail. Use cursor/limit
# (mirroring the API's own pagination) to fetch further pages, and
# has_more/next_cursor to know whether more exist.
data "kurra_audit_events" "recent_upstream_changes" {
  tenant_id = kurra_tenant.staging.id
  action    = "upstream.create"
  from      = "2026-01-01T00:00:00Z"
  limit     = 100
}

output "recent_upstream_creates" {
  value = data.kurra_audit_events.recent_upstream_changes.events
}
