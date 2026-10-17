package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestListPermissions_ParsesData(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/v1/permissions"; got != want {
			t.Errorf("request path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"key": "upstreams:read", "description": "View upstream configuration"},
				{"key": "credentials:read", "description": "View credentials"},
			},
		})
	})

	perms, err := c.ListPermissions(t.Context())
	if err != nil {
		t.Fatalf("ListPermissions: %v", err)
	}
	if len(perms) != 2 || perms[0].Key != "upstreams:read" || perms[1].Description != "View credentials" {
		t.Errorf("ListPermissions = %+v, unexpected", perms)
	}
}
