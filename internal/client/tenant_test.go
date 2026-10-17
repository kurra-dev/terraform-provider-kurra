package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

// TestGetTenant_UsesOrgScopedList pins a bug found against a live
// enterprise server: an earlier version of GetTenant called the
// tenant-scoped GET /tenants/{tenant_id}, which 403s "tenant mismatch"
// for any caller whose own token isn't that exact tenant, including the
// org-admin token that CreateTenant itself requires to create a tenant
// in the first place. GetTenant must use the org-scoped list instead,
// matching the auth model Create/Update/Delete already rely on.
func TestGetTenant_UsesOrgScopedList(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/v1/organizations/org_1/tenants"; got != want {
			t.Fatalf("GetTenant hit %q, want the org-scoped list at %q (not the tenant-scoped single-item GET)", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{"id": "tenant_1", "organization_id": "org_1", "name": "Staging"}},
			"meta": map[string]any{"has_more": false},
		})
	})

	got, err := c.GetTenant(t.Context(), "org_1", "tenant_1")
	if err != nil {
		t.Fatalf("GetTenant: %v", err)
	}
	if got.Name != "Staging" {
		t.Errorf("GetTenant = %+v, unexpected", got)
	}
}

func TestGetTenant_PagesUntilFound(t *testing.T) {
	calls := 0
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if r.URL.Query().Get("cursor") == "" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{{"id": "tenant_other"}},
				"meta": map[string]any{"has_more": true, "next_cursor": "page2"},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{"id": "tenant_1", "name": "Staging"}},
			"meta": map[string]any{"has_more": false},
		})
	})

	got, err := c.GetTenant(t.Context(), "org_1", "tenant_1")
	if err != nil {
		t.Fatalf("GetTenant: %v", err)
	}
	if got.Name != "Staging" || calls != 2 {
		t.Errorf("GetTenant = %+v (calls=%d), unexpected", got, calls)
	}
}
