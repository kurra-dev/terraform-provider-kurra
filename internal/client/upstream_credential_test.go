package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

// TestCreateUpstreamCredential_SecretNeverComesBack pins the contract that
// the request carries the secret while the decoded UpstreamCredential has
// no Secret field at all, matching kurra's wire type.
func TestCreateUpstreamCredential_SecretNeverComesBack(t *testing.T) {
	var gotBody map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/v1/tenants/tenant_1/upstream-credentials"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "cred_1", "tenant_id": "tenant_1", "name": "hub", "scheme": "basic",
			"username": "ci", "created_at": "2026-01-01T00:00:00Z",
		})
	})

	got, err := c.CreateUpstreamCredential(t.Context(), "tenant_1", CreateUpstreamCredentialInput{
		Name: "hub", Scheme: "basic", Username: "ci", Secret: "super-secret",
		AllowedUpstreams: []string{"https://registry-1.docker.io/"},
	})
	if err != nil {
		t.Fatalf("CreateUpstreamCredential: %v", err)
	}
	if got.ID != "cred_1" || got.Name != "hub" || got.Username != "ci" {
		t.Errorf("CreateUpstreamCredential = %+v, unexpected", got)
	}
	if gotBody["secret"] != "super-secret" {
		t.Errorf("request body did not carry the secret: %+v", gotBody)
	}
	if _, present := gotBody["description"]; present {
		t.Errorf("unset description was sent: %+v", gotBody)
	}
	if got, _ := gotBody["allowed_upstreams"].([]any); len(got) != 1 {
		t.Errorf("request body did not carry allowed_upstreams: %+v", gotBody)
	}
}

func TestUpdateUpstreamCredential_PatchSendsOnlyGivenFields(t *testing.T) {
	var gotBody map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Errorf("method = %q, want PATCH", r.Method)
		}
		if got, want := r.URL.Path, "/api/v1/tenants/tenant_1/upstream-credentials/cred_1"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "cred_1", "name": "renamed"})
	})

	name := "renamed"
	got, err := c.UpdateUpstreamCredential(t.Context(), "tenant_1", "cred_1", UpdateUpstreamCredentialInput{Name: &name})
	if err != nil {
		t.Fatalf("UpdateUpstreamCredential: %v", err)
	}
	if got.Name != "renamed" {
		t.Errorf("UpdateUpstreamCredential = %+v, unexpected", got)
	}
	if len(gotBody) != 1 || gotBody["name"] != "renamed" {
		t.Errorf("request body = %+v, want only name", gotBody)
	}
}

func TestDeleteUpstreamCredential_ConflictSurfaces(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "conflict", "message": "credential in use"}})
	})
	err := c.DeleteUpstreamCredential(t.Context(), "tenant_1", "cred_1")
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.StatusCode != http.StatusConflict || apiErr.Code != "conflict" {
		t.Errorf("DeleteUpstreamCredential error = %v, want 409 conflict APIError", err)
	}
}
