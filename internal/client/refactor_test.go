package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

// The trust policy update sends the whole mutable set, so the policy ends up
// exactly as planned, including an unbound repository id ("" unbinds) and an
// emptied registry list.
func TestUpdateWorkloadIdentityTrustPolicy_SendsEveryMutableField(t *testing.T) {
	var body map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/api/v1/organizations/org_1/workload-identity/trust-policies/pol_1" {
			t.Errorf("sent %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "pol_1", "repository": "acme/new", "registry_scope": "all", "permissions": []string{"npm:pull"}})
	})

	p, err := c.UpdateWorkloadIdentityTrustPolicy(t.Context(), "org_1", "pol_1", WorkloadIdentityTrustPolicyUpdate{
		Repository: "acme/new", Ref: "main", ServicePrincipalID: "sp_1", Permissions: []string{"npm:pull"}, RegistryScope: "all",
	})
	if err != nil || p.Repository != "acme/new" {
		t.Fatalf("Update = %+v, %v", p, err)
	}
	for _, k := range []string{"repository", "ref", "environment", "repository_id", "repository_owner_id", "service_principal_id", "permissions", "registry_scope", "registry_ids"} {
		if _, ok := body[k]; !ok {
			t.Errorf("update body lacks %q: %v", k, body)
		}
	}
	if ids, _ := body["registry_ids"].([]any); body["registry_ids"] == nil || len(ids) != 0 {
		t.Errorf("registry_ids must be sent as an empty list, got %v", body["registry_ids"])
	}
	for _, immutable := range []string{"provider", "tenant_id"} {
		if _, ok := body[immutable]; ok {
			t.Errorf("%q cannot change and must not be sent", immutable)
		}
	}
}

// An omitted slug is left out of the request so kurra derives one, and
// grant_creator is only sent when set.
func TestCreateTenant_OmitsEmptySlugAndGrantCreator(t *testing.T) {
	var body map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "t1", "slug": "derived-ab12", "creator_role": "admin"})
	})
	tn, err := c.CreateTenant(t.Context(), "org_1", "Prod", "", "")
	if err != nil || tn.Slug != "derived-ab12" {
		t.Fatalf("CreateTenant = %+v, %v", tn, err)
	}
	if _, ok := body["slug"]; ok {
		t.Errorf("empty slug sent: %v", body)
	}
	if _, ok := body["grant_creator"]; ok {
		t.Errorf("empty grant_creator sent: %v", body)
	}
	if _, err := c.CreateTenant(t.Context(), "org_1", "Prod", "prod", "admin"); err != nil {
		t.Fatal(err)
	}
	if body["slug"] != "prod" || body["grant_creator"] != "admin" {
		t.Errorf("body = %v", body)
	}
}

func TestEntitlements_NewFields(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"edition":"saas","advisory_block":true,"minimum_age":true,"registry_signatures":true}`))
	})
	e, err := c.GetEntitlements(t.Context(), "org_1")
	if err != nil || e.Edition != "saas" || !e.AdvisoryBlock || !e.MinimumAge || !e.RegistrySignatures {
		t.Fatalf("entitlements = %+v, %v", e, err)
	}
}
