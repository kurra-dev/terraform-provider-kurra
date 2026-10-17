package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestCreateToken_ReturnsPlaintextOnlyOnCreate(t *testing.T) {
	var path string
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.Method + " " + r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "tok_1", "tenant_id": "tenant_1", "name": "ci", "role": "admin",
			"plaintext": "cg_deadbeef", "created_at": "2026-01-01T00:00:00Z",
		})
	})

	got, err := c.CreateToken(t.Context(), CreateTokenInput{Name: "ci", Permissions: []string{"npm:pull"}})
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}
	if got.Plaintext != "cg_deadbeef" || got.TenantID != "tenant_1" {
		t.Errorf("CreateToken = %+v", got)
	}
	if path != "POST /api/v1/me/tokens" {
		t.Errorf("sent %q: tokens are minted through /me/tokens", path)
	}
}

// TestGetToken_NeverReturnsPlaintext pins that a refresh (list-scan) never
// carries plaintext, even if the server response oddly included one. The
// resource layer's Read must never write a token's plaintext back to
// state, and this is the client-layer half of that guarantee.
func TestGetToken_NeverReturnsPlaintext(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/me/tokens" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"id": "tok_0", "name": "other"},
				{"id": "tok_1", "name": "ci", "role": "admin", "plaintext": "cg_leaked", "tenant_id": "tenant_1",
					"scope": map[string]any{"permissions": []string{"npm:pull"}, "registry_scope": "all"}},
			},
		})
	})

	got, err := c.GetToken(t.Context(), "tok_1")
	if err != nil {
		t.Fatalf("GetToken: %v", err)
	}
	if got.Plaintext != "" {
		t.Errorf("GetToken plaintext = %q, want empty", got.Plaintext)
	}
	if got.TenantID != "tenant_1" || len(got.Permissions) != 1 || got.RegistryScope != "all" {
		t.Errorf("GetToken = %+v", got)
	}
	if _, err := c.GetToken(t.Context(), "tok_missing"); !IsNotFound(err) {
		t.Errorf("missing token err = %v, want not-found", err)
	}
}

func TestCreateToken_SendsScopeAndLifetime(t *testing.T) {
	var got map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "tok_1", "role": "publisher", "expires_at": "2026-04-01T00:00:00Z",
			"scope": map[string]any{
				"permissions": []string{"registry:read"}, "registry_scope": "selected", "registry_ids": []string{"reg_1"},
			},
		})
	})

	tok, err := c.CreateToken(t.Context(), CreateTokenInput{
		Name: "ci", Permissions: []string{"registry:read"}, RegistryIDs: []string{"reg_1"}, ExpiresInDays: 30,
	})
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}
	if got["expires_in_days"] != float64(30) || got["never_expires"] != nil {
		t.Errorf("lifetime fields = %+v", got)
	}
	if perms, _ := got["permissions"].([]any); len(perms) != 1 {
		t.Errorf("permissions = %+v", got["permissions"])
	}
	if _, sentRole := got["role"]; sentRole {
		t.Errorf("a role must not be sent: %+v", got)
	}
	if tok.ExpiresAt == "" || tok.RegistryScope != "selected" || len(tok.RegistryIDs) != 1 || len(tok.Permissions) != 1 {
		t.Errorf("token = %+v", tok)
	}
}
