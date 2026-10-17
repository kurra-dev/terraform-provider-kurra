package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestCreateRegistryAllowlistEntry_SendsCIDR(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/v1/tenants/tenant_1/registries/reg_1/access/allowlist"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"cidr": "203.0.113.0/24"})
	})

	got, err := c.CreateRegistryAllowlistEntry(t.Context(), "tenant_1", "reg_1", "203.0.113.0/24")
	if err != nil {
		t.Fatalf("CreateRegistryAllowlistEntry: %v", err)
	}
	if got.CIDR != "203.0.113.0/24" || got.RegistryID != "reg_1" {
		t.Errorf("CreateRegistryAllowlistEntry = %+v, unexpected", got)
	}
}

// TestDeleteRegistryAllowlistEntry_UsesQueryParam pins the one DELETE in
// this provider not shaped by a path segment: a CIDR contains a literal
// "/", so kurra takes it as ?cidr=... instead.
func TestDeleteRegistryAllowlistEntry_UsesQueryParam(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/v1/tenants/tenant_1/registries/reg_1/access/allowlist"; got != want {
			t.Fatalf("path = %q, want %q (no cidr segment)", got, want)
		}
		if got, want := r.URL.Query().Get("cidr"), "203.0.113.0/24"; got != want {
			t.Fatalf("cidr query param = %q, want %q", got, want)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := c.DeleteRegistryAllowlistEntry(t.Context(), "tenant_1", "reg_1", "203.0.113.0/24"); err != nil {
		t.Fatalf("DeleteRegistryAllowlistEntry: %v", err)
	}
}

func TestGetRegistryAllowlistEntry_FoundAndNotFound(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"cidr": "10.0.0.0/8"}}})
	})
	if _, err := c.GetRegistryAllowlistEntry(t.Context(), "tenant_1", "reg_1", "10.0.0.0/8"); err != nil {
		t.Errorf("GetRegistryAllowlistEntry(present): %v", err)
	}
	if _, err := c.GetRegistryAllowlistEntry(t.Context(), "tenant_1", "reg_1", "203.0.113.0/24"); !IsNotFound(err) {
		t.Errorf("GetRegistryAllowlistEntry(absent) error = %v, want not-found", err)
	}
}
