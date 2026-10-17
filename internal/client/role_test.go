package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestCreateRole_SendsPermissionsArray(t *testing.T) {
	var gotBody map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "role_1", "tenant_id": "tenant_1", "name": "release-manager",
			"permissions": []string{"upstreams:write", "credentials:read"}, "is_system": false,
		})
	})

	got, err := c.CreateRole(t.Context(), "tenant_1", RoleInput{
		Name: "release-manager", Permissions: []string{"upstreams:write", "credentials:read"},
	})
	if err != nil {
		t.Fatalf("CreateRole: %v", err)
	}
	if len(got.Permissions) != 2 {
		t.Errorf("CreateRole permissions = %v, unexpected", got.Permissions)
	}
	perms, _ := gotBody["permissions"].([]any)
	if len(perms) != 2 {
		t.Errorf("request body permissions = %v, unexpected", gotBody["permissions"])
	}
}

// TestGetRole_UsesSingleItemGet pins that Role, unlike most
// resources, has a real single-item GET: Read must hit
// /roles/{role_id} directly, not list-and-scan.
func TestGetRole_UsesSingleItemGet(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/v1/tenants/tenant_1/roles/role_1"; got != want {
			t.Fatalf("GetRole hit %q, want the single-item path %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "role_1", "name": "release-manager"})
	})

	got, err := c.GetRole(t.Context(), "tenant_1", "role_1")
	if err != nil {
		t.Fatalf("GetRole: %v", err)
	}
	if got.Name != "release-manager" {
		t.Errorf("GetRole = %+v, unexpected", got)
	}
}

func TestUpdateRole_IsFullReplace(t *testing.T) {
	var gotMethod string
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "role_1", "permissions": []string{"upstreams:write"}})
	})

	got, err := c.UpdateRole(t.Context(), "tenant_1", "role_1", RoleInput{Permissions: []string{"upstreams:write"}})
	if err != nil {
		t.Fatalf("UpdateRole: %v", err)
	}
	if gotMethod != http.MethodPut {
		t.Errorf("method = %q, want PUT", gotMethod)
	}
	if len(got.Permissions) != 1 {
		t.Errorf("UpdateRole permissions = %v, unexpected", got.Permissions)
	}
}

func TestDeleteRole_TreatsNoContentAsSuccess(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	if err := c.DeleteRole(t.Context(), "tenant_1", "role_1"); err != nil {
		t.Fatalf("DeleteRole: %v", err)
	}
}
