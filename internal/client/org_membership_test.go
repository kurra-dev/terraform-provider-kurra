package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestCreateOrgMembership_SendsUserIDAndRole(t *testing.T) {
	var gotBody map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"organization_id": "org_1", "user_id": "user_1", "role": "owner",
		})
	})

	got, err := c.CreateOrgMembership(t.Context(), "org_1", "user_1", "owner")
	if err != nil {
		t.Fatalf("CreateOrgMembership: %v", err)
	}
	if got.Role != "owner" {
		t.Errorf("CreateOrgMembership = %+v, unexpected", got)
	}
	if gotBody["user_id"] != "user_1" || gotBody["role"] != "owner" {
		t.Errorf("request body = %+v, unexpected", gotBody)
	}
}

// TestGetOrgMembership_IsSinglePageOnly pins that the membership list is
// unpaginated (unlike upstreams/credentials/tokens/tenants elsewhere in
// this package): one call, no cursor loop.
func TestGetOrgMembership_IsSinglePageOnly(t *testing.T) {
	calls := 0
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{"user_id": "user_1", "role": "owner"}},
		})
	})

	got, err := c.GetOrgMembership(t.Context(), "org_1", "user_1")
	if err != nil {
		t.Fatalf("GetOrgMembership: %v", err)
	}
	if got.Role != "owner" || calls != 1 {
		t.Errorf("GetOrgMembership = %+v (calls=%d), unexpected", got, calls)
	}
}

func TestGetOrgMembership_NotFound(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{}})
	})

	_, err := c.GetOrgMembership(t.Context(), "org_1", "user_missing")
	if !IsNotFound(err) {
		t.Errorf("GetOrgMembership error = %v, want not-found", err)
	}
}
