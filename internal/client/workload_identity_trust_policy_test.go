package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestCreateWorkloadIdentityTrustPolicy_SendsFullBody(t *testing.T) {
	var got map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/tenants/ten_1/workload-identity/trust-policies" || r.Method != http.MethodPost {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "pol_1", "organization_id": "org_1", "provider": "github_actions",
			"repository": "acme/*", "ref": "refs/heads/main", "environment": "",
			"tenant_id": "tenant_1", "service_principal_id": "sp_1", "permissions": []string{"registry:read"}, "registry_scope": "all", "created_at": "2026-01-01T00:00:00Z",
		})
	})

	p, err := c.CreateWorkloadIdentityTrustPolicy(t.Context(), WorkloadIdentityTrustPolicyInput{
		Provider: "github_actions", Repository: "acme/*", Ref: "refs/heads/main", TenantID: "ten_1", ServicePrincipalID: "sp_1", Permissions: []string{"registry:read"}, RegistryScope: "all",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, sent := got["tenant_id"]; sent {
		t.Errorf("tenant_id travels in the path, not the body: %+v", got)
	}
	if got["provider"] != "github_actions" || got["service_principal_id"] != "sp_1" || got["registry_scope"] != "all" {
		t.Errorf("request body = %+v", got)
	}
	if p.ID != "pol_1" || p.Repository != "acme/*" {
		t.Errorf("policy = %+v", p)
	}
}

func TestGetWorkloadIdentityTrustPolicy_ScansListAndReports404(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{
			{"id": "pol_1", "provider": "gitlab_ci", "service_principal_id": "sp_1"},
		}})
	})

	p, err := c.GetWorkloadIdentityTrustPolicy(t.Context(), "ten_1", "pol_1")
	if err != nil || p.Provider != "gitlab_ci" {
		t.Fatalf("Get = %+v, %v", p, err)
	}
	if _, err := c.GetWorkloadIdentityTrustPolicy(t.Context(), "ten_1", "pol_missing"); !IsNotFound(err) {
		t.Errorf("missing policy: err = %v, want not-found", err)
	}
}

func TestGetWorkloadIdentityTrustPolicy_UnlicensedIsForbiddenNotNotFound(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "forbidden", "message": "workload identity is not licensed for this organization"}})
	})
	_, err := c.GetWorkloadIdentityTrustPolicy(t.Context(), "ten_1", "pol_1")
	if err == nil || IsNotFound(err) {
		t.Fatalf("err = %v, want non-404 error so Read doesn't drop state", err)
	}
}

func TestDeleteWorkloadIdentityTrustPolicy_TreatsNoContentAsSuccess(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/tenants/ten_1/workload-identity/trust-policies/pol_1" || r.Method != http.MethodDelete {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := c.DeleteWorkloadIdentityTrustPolicy(t.Context(), "ten_1", "pol_1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
}
