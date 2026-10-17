package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

// TestCreateSSOConnection_ClientSecretNeverComesBack mirrors
// TestCreateUpstreamCredential_SecretNeverComesBack's contract: the response
// decodes into SSOConnection, which has no client secret field at all.
func TestCreateSSOConnection_ClientSecretNeverComesBack(t *testing.T) {
	var gotBody map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "conn_1", "organization_id": "org_1", "protocol": "oidc", "name": "Okta", "enabled": true, "status": "active",
			"oidc_issuer": "https://idp.example.com", "oidc_client_id": "client-123", "oidc_scopes": []string{"openid"},
			"has_client_secret": true, "callback_url": "https://kurra.example.com/cb", "login_url": "https://kurra.example.com/login",
		})
	})

	got, err := c.CreateSSOConnection(t.Context(), "org_1", "oidc", "super-secret", SSOConnectionInput{
		Name: "Okta", Enabled: true, OIDCIssuer: "https://idp.example.com", OIDCClientID: "client-123",
	})
	if err != nil {
		t.Fatalf("CreateSSOConnection: %v", err)
	}
	if got.OIDCClientID != "client-123" || !got.HasClientSecret || got.Status != "active" || got.CallbackURL == "" || len(got.OIDCScopes) != 1 {
		t.Errorf("CreateSSOConnection = %+v, unexpected", got)
	}
	if gotBody["oidc_client_secret"] != "super-secret" || gotBody["protocol"] != "oidc" || gotBody["name"] != "Okta" {
		t.Errorf("request body = %+v", gotBody)
	}
	if _, sent := gotBody["saml_idp_sso_url"]; sent {
		t.Errorf("unset saml fields must be omitted: %+v", gotBody)
	}
}

func TestGetSSOConnection_UsesSingleItemEndpoint(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/organizations/org_1/sso-connections/conn_1" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "conn_1", "protocol": "saml", "default_role": "reader", "default_tenant_id": "t1"})
	})
	got, err := c.GetSSOConnection(t.Context(), "org_1", "conn_1")
	if err != nil || got.Protocol != "saml" || got.DefaultRole != "reader" {
		t.Fatalf("GetSSOConnection = %+v, %v", got, err)
	}
}

func TestUpdateSSOConnection_SendsEveryFieldSoRemovalsClear(t *testing.T) {
	var body map[string]any
	var method string
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "conn_1", "enabled": false, "status": "disabled"})
	})
	got, err := c.UpdateSSOConnection(t.Context(), "org_1", "conn_1", SSOConnectionInput{Name: "x", Enabled: false})
	if err != nil || got.Status != "disabled" || method != http.MethodPatch {
		t.Fatalf("Update = %+v, %v, %s", got, err, method)
	}
	// An empty default mapping is the way to remove it; enabled=false must be sent explicitly.
	for _, k := range []string{"enabled", "default_tenant_id", "default_role", "oidc_issuer", "oidc_scopes"} {
		if _, ok := body[k]; !ok {
			t.Errorf("update body lacks %q: %v", k, body)
		}
	}
	if body["enabled"] != false {
		t.Errorf("enabled = %v", body["enabled"])
	}
	if _, sent := body["oidc_client_secret"]; sent {
		t.Error("the secret is rotated through its own endpoint, never PATCHed")
	}
}

func TestRotateSSOClientSecret(t *testing.T) {
	var body map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/organizations/org_1/sso-connections/conn_1/rotate-secret" || r.Method != http.MethodPost {
			t.Errorf("sent %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusNoContent)
	})
	if err := c.RotateSSOClientSecret(t.Context(), "org_1", "conn_1", "new"); err != nil {
		t.Fatal(err)
	}
	if body["oidc_client_secret"] != "new" {
		t.Errorf("body = %v", body)
	}
}

func TestSSOMappingRule_CreateGetDelete(t *testing.T) {
	base := "/api/v1/organizations/org_1/sso-connections/conn_1/mapping-rules"
	var created map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == base:
			_ = json.NewDecoder(r.Body).Decode(&created)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{
				{"id": "rule_1", "connection_id": "conn_1", "attribute": "groups", "value": "platform", "match": "exact", "tenant_id": "t1", "role": "publisher"},
			}})
		case r.Method == http.MethodGet && r.URL.Path == base:
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"id": "rule_1", "attribute": "groups"}}})
		case r.Method == http.MethodDelete && r.URL.Path == base+"/rule_1":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusTeapot)
		}
	})
	rule, err := c.CreateSSOMappingRule(t.Context(), "org_1", "conn_1", "groups", "platform", "", "t1", "publisher")
	if err != nil || rule.ID != "rule_1" || rule.TenantID != "t1" || rule.Role != "publisher" {
		t.Fatalf("Create = %+v, %v", rule, err)
	}
	targets, _ := created["targets"].([]any)
	if len(targets) != 1 {
		t.Errorf("exactly one target must be sent: %v", created)
	}
	if _, sent := created["match"]; sent {
		t.Errorf("an unset match must be omitted so kurra defaults it: %v", created)
	}
	if _, err := c.GetSSOMappingRule(t.Context(), "org_1", "conn_1", "rule_1"); err != nil {
		t.Errorf("Get: %v", err)
	}
	if _, err := c.GetSSOMappingRule(t.Context(), "org_1", "conn_1", "nope"); !IsNotFound(err) {
		t.Errorf("Get(absent) = %v, want not-found", err)
	}
	if err := c.DeleteSSOMappingRule(t.Context(), "org_1", "conn_1", "rule_1"); err != nil {
		t.Errorf("Delete: %v", err)
	}
}

func TestCreateSSOMappingRule_RequiresExactlyOneRuleBack(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"data":[]}`))
	})
	if _, err := c.CreateSSOMappingRule(t.Context(), "o", "c", "a", "v", "", "t", "r"); err == nil {
		t.Error("an empty answer to a create must be an error")
	}
}
