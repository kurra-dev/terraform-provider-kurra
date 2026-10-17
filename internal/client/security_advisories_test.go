package client

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
)

func TestListSecurityAdvisories_SendsFiltersAsQueryParams(t *testing.T) {
	var gotQuery string
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/v1/tenants/tenant_1/security/advisories"; got != want {
			t.Errorf("request path = %q, want %q", got, want)
		}
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{}})
	})

	_, _, err := c.ListSecurityAdvisories(t.Context(), "tenant_1", SecurityAdvisoryFilter{
		Ecosystem: []string{"npm", "pypi"}, Decision: []string{"block"}, MinSeverity: "high", Cursor: "c1", Limit: 20,
	})
	if err != nil {
		t.Fatalf("ListSecurityAdvisories: %v", err)
	}
	q, _ := url.ParseQuery(gotQuery)
	if got := q["ecosystem"]; len(got) != 2 || got[0] != "npm" || got[1] != "pypi" {
		t.Errorf("ecosystem query = %v, want [npm pypi]", got)
	}
	if q.Get("decision") != "block" || q.Get("min_severity") != "high" || q.Get("cursor") != "c1" || q.Get("limit") != "20" {
		t.Errorf("query = %q, missing expected filter params", gotQuery)
	}
}

func TestListSecurityAdvisories_ParsesPageMeta(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{
					"ecosystem": "npm", "name": "left-pad", "version": "1.0.0", "advisory_count": 1,
					"worst_severity": "critical", "decision": "flagged", "checked_at": "2026-01-01T00:00:00Z",
					"advisories": []map[string]any{
						{"id": "GHSA-1", "title": "left-pad badness", "severity": "critical", "cvss": map[string]any{"vector": "CVSS:3.1/...", "version": "3.1", "score": 9.8}},
					},
				},
			},
			"meta": map[string]any{"has_more": true, "next_cursor": "c2", "total": 1, "multi_filter": true},
		})
	})

	advisories, meta, err := c.ListSecurityAdvisories(t.Context(), "tenant_1", SecurityAdvisoryFilter{})
	if err != nil {
		t.Fatalf("ListSecurityAdvisories: %v", err)
	}
	if len(advisories) != 1 || advisories[0].Name != "left-pad" || advisories[0].WorstSeverity != "critical" {
		t.Errorf("advisories = %+v, unexpected", advisories)
	}
	if len(advisories[0].Advisories) != 1 || advisories[0].Advisories[0].ID != "GHSA-1" || advisories[0].Advisories[0].CVSSVector != "CVSS:3.1/..." {
		t.Errorf("advisories[0].Advisories = %+v, unexpected", advisories[0].Advisories)
	}
	if !meta.HasMore || meta.NextCursor != "c2" || meta.Total == nil || *meta.Total != 1 {
		t.Errorf("meta = %+v, unexpected", meta)
	}
}
