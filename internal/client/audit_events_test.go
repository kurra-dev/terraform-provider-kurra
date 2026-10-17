package client

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
)

func TestListAuditEvents_SendsFiltersAsQueryParams(t *testing.T) {
	var gotQuery string
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/v1/tenants/tenant_1/audit-events"; got != want {
			t.Errorf("request path = %q, want %q", got, want)
		}
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{}})
	})

	_, _, err := c.ListAuditEvents(t.Context(), "tenant_1", AuditEventFilter{
		Action: "upstream.create", From: "2026-01-01T00:00:00Z", To: "2026-02-01T00:00:00Z", Cursor: "c1", Limit: 50,
	})
	if err != nil {
		t.Fatalf("ListAuditEvents: %v", err)
	}
	q, _ := url.ParseQuery(gotQuery)
	if q.Get("action") != "upstream.create" || q.Get("from") != "2026-01-01T00:00:00Z" || q.Get("to") != "2026-02-01T00:00:00Z" || q.Get("limit") != "50" {
		t.Errorf("query = %q, missing expected filter params", gotQuery)
	}
}

func TestListAuditEvents_ParsesPageMeta(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"action": "upstream.create", "actor": "user_1", "tenant_id": "tenant_1", "created_at": "2026-01-01T00:00:00Z"},
			},
			"meta": map[string]any{"has_more": false, "next_cursor": ""},
		})
	})

	events, meta, err := c.ListAuditEvents(t.Context(), "tenant_1", AuditEventFilter{})
	if err != nil {
		t.Fatalf("ListAuditEvents: %v", err)
	}
	if len(events) != 1 || events[0].Action != "upstream.create" || events[0].Actor != "user_1" {
		t.Errorf("events = %+v, unexpected", events)
	}
	if meta.HasMore {
		t.Errorf("meta = %+v, expected has_more false", meta)
	}
}
