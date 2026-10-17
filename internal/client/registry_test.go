package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestCreateRegistry_SendsMirrorFieldsAndOmitsUnset(t *testing.T) {
	var gotBody map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/v1/tenants/tenant_1/registries"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "reg_1", "tenant_id": "tenant_1", "ecosystem": "docker", "kind": "mirror",
			"slug": "hub", "display_name": "hub", "addressing": "hostname", "hostname": "hub.example.com",
			"state": "active", "upstream_url": "https://registry-1.docker.io", "retention_days": 30,
			"credential_recommended": true, "warnings": []string{"anonymous"},
			"settings": map[string]any{"blob_fetch_mode": "direct"},
		})
	})

	got, err := c.CreateRegistry(t.Context(), "tenant_1", CreateRegistryInput{
		Ecosystem: "docker", Kind: "mirror", Slug: "hub", UpstreamURL: "https://registry-1.docker.io",
		Settings: map[string]any{"blob_fetch_mode": "direct"},
	})
	if err != nil {
		t.Fatalf("CreateRegistry: %v", err)
	}
	if got.ID != "reg_1" || got.Kind != "mirror" || got.Addressing != "hostname" || got.State != "active" || !got.CredentialRecommended {
		t.Errorf("CreateRegistry = %+v, unexpected", got)
	}
	if got.Settings["blob_fetch_mode"] != "direct" || len(got.Warnings) != 1 {
		t.Errorf("settings/warnings not decoded: %+v", got)
	}
	for _, unset := range []string{"display_name", "upstream_credential_id", "retention_days"} {
		if _, present := gotBody[unset]; present {
			t.Errorf("request body carried unset field %q: %+v", unset, gotBody)
		}
	}
	if gotBody["upstream_url"] != "https://registry-1.docker.io" || gotBody["slug"] != "hub" {
		t.Errorf("request body = %+v, missing expected fields", gotBody)
	}
}

// TestUpdateRegistry_PatchSemantics pins that unset fields are omitted
// (PATCH leaves them alone) while an explicit empty credential id is sent,
// since that is how a credential is detached.
func TestUpdateRegistry_PatchSemantics(t *testing.T) {
	var gotBody map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Errorf("method = %q, want PATCH", r.Method)
		}
		if got, want := r.URL.Path, "/api/v1/tenants/tenant_1/registries/reg_1"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "reg_1", "strict_mode": false})
	})

	detach := ""
	got, err := c.UpdateRegistry(t.Context(), "tenant_1", "reg_1", UpdateRegistryInput{
		UpstreamCredentialID: &detach,
		Settings:             map[string]any{},
	})
	if err != nil {
		t.Fatalf("UpdateRegistry: %v", err)
	}
	if got.StrictMode == nil || *got.StrictMode {
		t.Errorf("StrictMode = %v, want pointer to false", got.StrictMode)
	}
	if v, present := gotBody["upstream_credential_id"]; !present || v != "" {
		t.Errorf("upstream_credential_id = %v (present=%v), want explicit empty string", v, present)
	}
	if s, present := gotBody["settings"]; !present || len(s.(map[string]any)) != 0 {
		t.Errorf("settings = %v (present=%v), want explicit empty object", s, present)
	}
	for _, unset := range []string{"display_name", "upstream_url", "strict_mode", "retention_days"} {
		if _, present := gotBody[unset]; present {
			t.Errorf("request body carried unset field %q: %+v", unset, gotBody)
		}
	}
}

func TestGetRegistry_NotFound(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "not_found", "message": "registry not found"}})
	})
	if _, err := c.GetRegistry(t.Context(), "tenant_1", "reg_1"); !IsNotFound(err) {
		t.Errorf("GetRegistry error = %v, want not-found", err)
	}
}

func TestDeleteRegistry_NoContent(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %q, want DELETE", r.Method)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := c.DeleteRegistry(t.Context(), "tenant_1", "reg_1"); err != nil {
		t.Fatalf("DeleteRegistry: %v", err)
	}
}
