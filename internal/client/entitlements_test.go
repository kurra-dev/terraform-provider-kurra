package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestGetEntitlements_ParsesAllFields(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/v1/organizations/org_1/entitlements"; got != want {
			t.Errorf("request path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"advanced_rbac": true, "custom_roles": true, "sso": true,
			"max_tenants": 25, "max_upstreams": 100,
			"advisory_block": false, "artifact_governance": false, "audit_export": false,
			"distributed_runtime": false, "osv_proactive_sync": false,
			"private_network_allowlist": false, "private_registry": false,
			"sbom": false, "slsa_provenance": false, "typosquat_detection": false,
			"workload_identity": true,
		})
	})

	e, err := c.GetEntitlements(t.Context(), "org_1")
	if err != nil {
		t.Fatalf("GetEntitlements: %v", err)
	}
	if !e.WorkloadIdentity {
		t.Errorf("GetEntitlements = %+v, workload_identity flag lost", e)
	}
	if !e.AdvancedRBAC || !e.CustomRoles || !e.SSO {
		t.Errorf("GetEntitlements = %+v, expected the true flags to survive", e)
	}
	if e.MaxTenants != 25 || e.MaxUpstreams != 100 {
		t.Errorf("GetEntitlements = %+v, unexpected limits", e)
	}
	if e.SBOM || e.PrivateRegistry {
		t.Errorf("GetEntitlements = %+v, expected the false flags to survive", e)
	}
}
