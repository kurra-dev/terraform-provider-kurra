package client

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
)

func TestListOCIImageTags_SendsEcosystemAndNameAsRequiredParams(t *testing.T) {
	var gotQuery string
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/v1/tenants/tenant_1/oci-images/tags"; got != want {
			t.Errorf("request path = %q, want %q", got, want)
		}
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{}})
	})

	_, _, err := c.ListOCIImageTags(t.Context(), "tenant_1", "docker", "library/nginx", OCIImageTagFilter{})
	if err != nil {
		t.Fatalf("ListOCIImageTags: %v", err)
	}
	q, _ := url.ParseQuery(gotQuery)
	if q.Get("ecosystem") != "docker" || q.Get("name") != "library/nginx" {
		t.Errorf("query = %q, missing required ecosystem/name params", gotQuery)
	}
}

func TestListOCIImageTags_ParsesPageMeta(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"tag": "latest", "manifest_digest": "sha256:abc", "media_type": "application/vnd.oci.image.manifest.v1+json", "resolved_at": "2026-01-01T00:00:00Z"},
			},
			"meta": map[string]any{"has_more": false},
		})
	})

	tags, meta, err := c.ListOCIImageTags(t.Context(), "tenant_1", "docker", "library/nginx", OCIImageTagFilter{Limit: 10})
	if err != nil {
		t.Fatalf("ListOCIImageTags: %v", err)
	}
	if len(tags) != 1 || tags[0].Tag != "latest" || tags[0].ManifestDigest != "sha256:abc" {
		t.Errorf("tags = %+v, unexpected", tags)
	}
	if meta.HasMore {
		t.Errorf("meta = %+v, expected has_more false", meta)
	}
}
