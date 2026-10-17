package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestCreateNetworkAllowlistEntry_SendsPrefix(t *testing.T) {
	var gotBody map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "entry_1", "organization_id": "org_1", "prefix": "10.0.0.0/8", "description": "vpc",
		})
	})

	got, err := c.CreateNetworkAllowlistEntry(t.Context(), "org_1", "10.0.0.0/8", "vpc")
	if err != nil {
		t.Fatalf("CreateNetworkAllowlistEntry: %v", err)
	}
	if got.Prefix != "10.0.0.0/8" {
		t.Errorf("CreateNetworkAllowlistEntry = %+v, unexpected", got)
	}
	if gotBody["prefix"] != "10.0.0.0/8" {
		t.Errorf("request body = %+v, unexpected", gotBody)
	}
}

func TestDeleteNetworkAllowlistEntry_UsesEntryIDPath(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/v1/organizations/org_1/network-allowlist/entry_1"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	if err := c.DeleteNetworkAllowlistEntry(t.Context(), "org_1", "entry_1"); err != nil {
		t.Fatalf("DeleteNetworkAllowlistEntry: %v", err)
	}
}
