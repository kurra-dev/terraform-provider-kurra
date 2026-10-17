package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestGetUsage_ParsesPerEcosystemRows(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/v1/tenants/tenant_1/usage"; got != want {
			t.Errorf("request path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"ecosystem": "npm", "request_count": 1000, "cache_hit_count": 900, "bytes_served": 5_000_000},
				{"ecosystem": "docker", "request_count": 50, "cache_hit_count": 10, "bytes_served": 20_000_000},
			},
		})
	})

	usage, err := c.GetUsage(t.Context(), "tenant_1")
	if err != nil {
		t.Fatalf("GetUsage: %v", err)
	}
	if len(usage) != 2 || usage[0].Ecosystem != "npm" || usage[0].RequestCount != 1000 {
		t.Errorf("GetUsage = %+v, unexpected", usage)
	}
	if usage[1].Ecosystem != "docker" || usage[1].BytesServed != 20_000_000 {
		t.Errorf("GetUsage = %+v, unexpected", usage)
	}
}
