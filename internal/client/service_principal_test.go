package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestServicePrincipal_CreateGetUpdateDelete(t *testing.T) {
	base := "/api/v1/tenants/tenant_1/service-principals"
	var created, updated map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == base:
			_ = json.NewDecoder(r.Body).Decode(&created)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "sp_1", "tenant_id": "tenant_1", "name": "ci", "role": "publisher"})
		case r.Method == http.MethodGet && r.URL.Path == base+"/sp_1":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "sp_1", "name": "ci", "role": "publisher", "token_count": 2})
		case r.Method == http.MethodGet && r.URL.Path == base+"/nope":
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "not_found", "message": "gone"}})
		case r.Method == http.MethodPatch && r.URL.Path == base+"/sp_1":
			_ = json.NewDecoder(r.Body).Decode(&updated)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "sp_1", "name": "ci", "role": "reader", "disabled": true})
		case r.Method == http.MethodDelete && r.URL.Path == base+"/sp_1":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusTeapot)
		}
	})

	sp, err := c.CreateServicePrincipal(t.Context(), "tenant_1", ServicePrincipalInput{Name: "ci", Role: "publisher"})
	if err != nil || sp.ID != "sp_1" || created["role"] != "publisher" {
		t.Fatalf("Create = %+v, %v (body %+v)", sp, err, created)
	}
	if got, err := c.GetServicePrincipal(t.Context(), "tenant_1", "sp_1"); err != nil || got.TokenCount != 2 {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	if _, err := c.GetServicePrincipal(t.Context(), "tenant_1", "nope"); !IsNotFound(err) {
		t.Errorf("Get(absent) error = %v, want not-found", err)
	}
	if got, err := c.UpdateServicePrincipal(t.Context(), "tenant_1", "sp_1", ServicePrincipalInput{Name: "ci", Role: "reader", Disabled: true}); err != nil || !got.Disabled || updated["disabled"] != true {
		t.Fatalf("Update = %+v, %v (body %+v)", got, err, updated)
	}
	if err := c.DeleteServicePrincipal(t.Context(), "tenant_1", "sp_1"); err != nil {
		t.Errorf("Delete: %v", err)
	}
}

func TestServicePrincipalToken_CreateGetDelete(t *testing.T) {
	base := "/api/v1/tenants/tenant_1/service-principals/sp_1/tokens"
	var created map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == base:
			_ = json.NewDecoder(r.Body).Decode(&created)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "tok_1", "plaintext": "cg_x", "service_principal_id": "sp_1"})
		case r.Method == http.MethodGet && r.URL.Path == base:
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"id": "tok_1", "name": "ci", "scope": map[string]any{"registry_scope": "all"}}}})
		case r.Method == http.MethodDelete && r.URL.Path == base+"/tok_1":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusTeapot)
		}
	})

	tok, err := c.CreateServicePrincipalToken(t.Context(), "tenant_1", "sp_1", ServicePrincipalTokenInput{
		Name: "ci", Permissions: []string{"registry:read"}, RegistryScope: "all", NeverExpires: true,
	})
	if err != nil || tok.Plaintext != "cg_x" || created["registry_scope"] != "all" || created["never_expires"] != true {
		t.Fatalf("Create = %+v, %v (body %+v)", tok, err, created)
	}
	got, err := c.GetServicePrincipalToken(t.Context(), "tenant_1", "sp_1", "tok_1")
	if err != nil || got.Plaintext != "" || got.RegistryScope != "all" {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	if _, err := c.GetServicePrincipalToken(t.Context(), "tenant_1", "sp_1", "nope"); !IsNotFound(err) {
		t.Errorf("Get(absent) error = %v, want not-found", err)
	}
	if err := c.DeleteServicePrincipalToken(t.Context(), "tenant_1", "sp_1", "tok_1"); err != nil {
		t.Errorf("Delete: %v", err)
	}
}
