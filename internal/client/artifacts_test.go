package client

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
)

func TestListArtifacts_SendsFiltersAsQueryParams(t *testing.T) {
	var gotQuery string
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/v1/tenants/tenant_1/artifacts"; got != want {
			t.Errorf("request path = %q, want %q", got, want)
		}
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{}})
	})

	_, _, err := c.ListArtifacts(t.Context(), "tenant_1", ArtifactFilter{
		Ecosystem: "npm", Name: "left", MinDownloadCount: 5, SHA256: "abc123", Limit: 10,
	})
	if err != nil {
		t.Fatalf("ListArtifacts: %v", err)
	}
	q, _ := url.ParseQuery(gotQuery)
	if q.Get("ecosystem") != "npm" || q.Get("name") != "left" || q.Get("min_download_count") != "5" || q.Get("sha256") != "abc123" || q.Get("limit") != "10" {
		t.Errorf("query = %q, missing expected filter params", gotQuery)
	}
	if q.Has("not_ecosystem") || q.Has("version") {
		t.Errorf("query = %q, unset filters should be omitted entirely", gotQuery)
	}
}

func TestListArtifacts_ParsesPageMeta(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"name": "left-pad", "ecosystem": "npm", "version_count": 3, "download_count": 42, "last_accessed_at": "2026-01-01T00:00:00Z"},
			},
			"meta": map[string]any{"has_more": true, "next_cursor": "c2"},
		})
	})

	packages, meta, err := c.ListArtifacts(t.Context(), "tenant_1", ArtifactFilter{})
	if err != nil {
		t.Fatalf("ListArtifacts: %v", err)
	}
	if len(packages) != 1 || packages[0].Name != "left-pad" || packages[0].VersionCount != 3 {
		t.Errorf("packages = %+v, unexpected", packages)
	}
	if !meta.HasMore || meta.NextCursor != "c2" {
		t.Errorf("meta = %+v, unexpected", meta)
	}
}
