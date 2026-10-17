package client

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestServer(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	c, err := New(srv.URL, "cg_test-token")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

func TestNew_SetsBearerAuthHeader(t *testing.T) {
	var gotAuth string
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "org_1", "name": "acme"})
	})

	if _, err := c.GetOrganization(t.Context(), "org_1"); err != nil {
		t.Fatalf("GetOrganization: %v", err)
	}
	if want := "Bearer cg_test-token"; gotAuth != want {
		t.Errorf("Authorization header = %q, want %q", gotAuth, want)
	}
}

func TestGetOrganization_ParsesSuccessBody(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/v1/organizations/org_1"; got != want {
			t.Errorf("request path = %q, want %q", got, want)
		}
		if got, want := r.Method, http.MethodGet; got != want {
			t.Errorf("request method = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "org_1", "name": "acme", "max_tenants": 10, "created_at": "2026-01-01T00:00:00Z",
		})
	})

	org, err := c.GetOrganization(t.Context(), "org_1")
	if err != nil {
		t.Fatalf("GetOrganization: %v", err)
	}
	if org.ID != "org_1" || org.Name != "acme" || org.MaxTenants != 10 {
		t.Errorf("GetOrganization = %+v, unexpected", org)
	}
}

// TestGetOrganization_ParsesWrappedErrorEnvelope is the load-bearing test
// for parseError's whole reason for existing: kurra's real error bodies
// are wrapped as {"error":{"code":...}}, not the bare object the vendored
// OpenAPI spec documents (see errors.go's doc comment). This pins that
// the client reads the wrapped shape, not the spec's (wrong) documented one.
func TestGetOrganization_ParsesWrappedErrorEnvelope(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{"code": "not_found", "message": "organization not found"},
		})
	})

	_, err := c.GetOrganization(t.Context(), "org_missing")
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !IsNotFound(err) {
		t.Errorf("IsNotFound(%v) = false, want true", err)
	}

	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("error is not *APIError: %v", err)
	}
	if apiErr.Code != "not_found" || apiErr.Message != "organization not found" {
		t.Errorf("APIError = %+v, unexpected", apiErr)
	}
}

func TestPutTenantSettings_SendsSnakeCaseSettingsBody(t *testing.T) {
	var gotBody map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/v1/tenants/tenant_1/settings"; got != want {
			t.Errorf("request path = %q, want %q", got, want)
		}
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusNoContent)
	})

	err := c.PutTenantSettings(t.Context(), "tenant_1", map[string]any{"npm_default_upstream": "off"})
	if err != nil {
		t.Fatalf("PutTenantSettings: %v", err)
	}
	settings, _ := gotBody["settings"].(map[string]any)
	if settings["npm_default_upstream"] != "off" {
		t.Errorf("request body settings = %+v, missing expected key", gotBody)
	}
}
