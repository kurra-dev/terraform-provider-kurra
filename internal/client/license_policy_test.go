package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestSetLicensePolicy_IsIdempotentPut(t *testing.T) {
	var gotMethod string
	var gotBody map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"mode": "deny", "expressions": []string{"GPL-3.0-only"}, "unknown_action": "allow", "updated_by": "user_1",
		})
	})

	got, err := c.SetLicensePolicy(t.Context(), "tenant_1", "deny", "allow", []string{"GPL-3.0-only"})
	if err != nil {
		t.Fatalf("SetLicensePolicy: %v", err)
	}
	if gotMethod != http.MethodPut {
		t.Errorf("method = %q, want PUT", gotMethod)
	}
	if gotBody["unknown_action"] != "allow" {
		t.Errorf("request unknown_action = %v, want allow", gotBody["unknown_action"])
	}
	if got.Mode != "deny" || len(got.Expressions) != 1 || got.UnknownAction != "allow" {
		t.Errorf("SetLicensePolicy = %+v, unexpected", got)
	}
}

func TestGetLicensePolicy_UsesSingleItemGet(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/v1/tenants/tenant_1/license-policy"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"mode": "allow", "expressions": []string{"MIT", "Apache-2.0"}})
	})

	got, err := c.GetLicensePolicy(t.Context(), "tenant_1")
	if err != nil {
		t.Fatalf("GetLicensePolicy: %v", err)
	}
	if got.Mode != "allow" || len(got.Expressions) != 2 {
		t.Errorf("GetLicensePolicy = %+v, unexpected", got)
	}
}

func TestDeleteLicensePolicy_TreatsNoContentAsSuccess(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	if err := c.DeleteLicensePolicy(t.Context(), "tenant_1"); err != nil {
		t.Fatalf("DeleteLicensePolicy: %v", err)
	}
}
