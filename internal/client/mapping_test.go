package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
)

// Transport-level failure (the server went away) must come back as a plain
// error, never an *APIError and never a panic, from every operation.
func TestOperations_TransportFailure(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	c, err := New(srv.URL, "cg_x")
	if err != nil {
		t.Fatal(err)
	}
	srv.Close()
	for _, o := range operations() {
		t.Run(o.name, func(t *testing.T) {
			err := o.call(c, t.Context())
			var apiErr *APIError
			if err == nil || errors.As(err, &apiErr) {
				t.Errorf("err = %v, want a transport error", err)
			}
			if IsNotFound(err) {
				t.Error("a transport failure must not look like not-found")
			}
		})
	}
}

// A cancelled context stops the call.
func TestOperations_ContextCancelled(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{}"))
	})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.GetOrganization(ctx, "org_1"); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

// Every artifact filter field must reach the query string under kurra's name.
func TestListArtifacts_SendsEveryFilter(t *testing.T) {
	var q url.Values
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		q = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	})
	_, _, err := c.ListArtifacts(t.Context(), "t", ArtifactFilter{
		Ecosystem: "npm", NotEcosystem: "pypi", Name: "a", NotName: "b", Version: "1", NotVersion: "2",
		Platform: "linux_amd64", NotPlatform: "darwin_arm64", Path: "p", NotPath: "np", Upstream: "u", NotUpstream: "nu",
		SHA256: "s256", SHA1: "s1", SHA: "sha", MinSizeBytes: 1, MaxSizeBytes: 2, MinDownloadCount: 3, MaxDownloadCount: 4,
		CachedAfter: "ca", CachedBefore: "cb", AccessedAfter: "aa", AccessedBefore: "ab", Cursor: "cur", Limit: 9,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"ecosystem": "npm", "not_ecosystem": "pypi", "name": "a", "not_name": "b", "version": "1", "not_version": "2",
		"platform": "linux_amd64", "not_platform": "darwin_arm64", "path": "p", "not_path": "np", "upstream": "u", "not_upstream": "nu",
		"sha256": "s256", "sha1": "s1", "sha": "sha", "min_size_bytes": "1", "max_size_bytes": "2",
		"min_download_count": "3", "max_download_count": "4", "cached_after": "ca", "cached_before": "cb",
		"accessed_after": "aa", "accessed_before": "ab", "cursor": "cur", "limit": "9",
	}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("query %s = %q, want %q (query: %v)", k, q.Get(k), v, q)
		}
	}
	if len(q) != len(want) {
		t.Errorf("sent %d params, want %d: %v", len(q), len(want), q)
	}
}

func TestListAuditEvents_SendsEveryFilter(t *testing.T) {
	var q url.Values
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		q = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	})
	if _, _, err := c.ListAuditEvents(t.Context(), "t", AuditEventFilter{Action: "a", From: "f", To: "t", Cursor: "c", Limit: 3}); err != nil {
		t.Fatal(err)
	}
	want := url.Values{"action": {"a"}, "from": {"f"}, "to": {"t"}, "cursor": {"c"}, "limit": {"3"}}
	if !reflect.DeepEqual(q, want) {
		t.Errorf("query = %v, want %v", q, want)
	}
}

// An unfiltered list sends no query parameters at all.
func TestLists_ZeroFilterSendsNothing(t *testing.T) {
	var raw []string
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		raw = append(raw, r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	})
	_, _, _ = c.ListArtifacts(t.Context(), "t", ArtifactFilter{})
	_, _, _ = c.ListAuditEvents(t.Context(), "t", AuditEventFilter{})
	_, _, _ = c.ListSecurityAdvisories(t.Context(), "t", SecurityAdvisoryFilter{})
	for i, q := range raw {
		if q != "" {
			t.Errorf("request %d query = %q, want none", i, q)
		}
	}
}

func TestOCIImageTags_SendsIdentityAndPaging(t *testing.T) {
	var q url.Values
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		q = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	})
	if _, _, err := c.ListOCIImageTags(t.Context(), "t", "docker", "library/nginx", OCIImageTagFilter{Cursor: "c", Limit: 4}); err != nil {
		t.Fatal(err)
	}
	if q.Get("ecosystem") != "docker" || q.Get("name") != "library/nginx" || q.Get("cursor") != "c" || q.Get("limit") != "4" {
		t.Errorf("query = %v", q)
	}
}

// Full-body decoding: every field the provider exposes is carried through.
func TestFromGen_FullBodies(t *testing.T) {
	serve := func(t *testing.T, body string) *Client {
		return newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusCreated)
			}
			_, _ = w.Write([]byte(body))
		})
	}

	t.Run("tenant", func(t *testing.T) {
		c := serve(t, `{"id":"t1","organization_id":"o1","name":"Staging","slug":"staging","max_upstreams":9,"created_at":"2026-01-01T00:00:00Z"}`)
		got, err := c.CreateTenant(t.Context(), "o1", "Staging", "staging", "")
		want := &Tenant{ID: "t1", OrganizationID: "o1", Name: "Staging", Slug: "staging", MaxUpstreams: 9, CreatedAt: "2026-01-01T00:00:00Z"}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("tenant = %+v, %v; want %+v", got, err, want)
		}
	})

	t.Run("sso connection", func(t *testing.T) {
		c := serve(t, `{"id":"s1","organization_id":"o1","protocol":"saml","default_tenant_id":"t1","default_role":"reader",
			"oidc_issuer":"i","oidc_client_id":"c","saml_idp_sso_url":"u","saml_idp_entity_id":"e","saml_idp_cert_pem":"p","saml_sp_entity_id":"sp","created_at":"x"}`)
		got, err := c.CreateSSOConnection(t.Context(), "o1", "saml", "", SSOConnectionInput{})
		want := &SSOConnection{ID: "s1", OrganizationID: "o1", Protocol: "saml", DefaultTenantID: "t1", DefaultRole: "reader", OIDCIssuer: "i",
			OIDCClientID: "c", SAMLIdPSSOURL: "u", SAMLIdPEntityID: "e", SAMLIdPCertPEM: "p", SAMLSPEntityID: "sp", CreatedAt: "x"}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("sso = %+v, %v; want %+v", got, err, want)
		}
	})

	t.Run("service principal", func(t *testing.T) {
		c := serve(t, `{"id":"sp1","tenant_id":"t1","name":"ci","description":"d","role":"publisher","disabled":true,"token_count":3,"created_by":"u","created_at":"c","updated_at":"u2"}`)
		got, err := c.CreateServicePrincipal(t.Context(), "t1", ServicePrincipalInput{Name: "ci", Role: "publisher"})
		// The create call re-PATCHes only when asked to be disabled, so the body is returned as-is.
		want := &ServicePrincipal{ID: "sp1", TenantID: "t1", Name: "ci", Description: "d", Role: "publisher", Disabled: true, TokenCount: 3, CreatedBy: "u", CreatedAt: "c", UpdatedAt: "u2"}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("sp = %+v, %v; want %+v", got, err, want)
		}
	})

	t.Run("token with scope", func(t *testing.T) {
		c := serve(t, `{"id":"k1","tenant_id":"t1","name":"n","role":"reader","plaintext":"cg_x","created_at":"c","created_by":"u","expires_at":"e",
			"service_principal_id":"sp1","scope":{"permissions":["a","b"],"registry_scope":"selected","registry_ids":["r1"]}}`)
		got, err := c.CreateToken(t.Context(), CreateTokenInput{Name: "n", Permissions: []string{"p"}})
		want := &Token{ID: "k1", TenantID: "t1", Name: "n", Role: "reader", Plaintext: "cg_x", CreatedAt: "c", CreatedBy: "u", ExpiresAt: "e",
			ServicePrincipalID: "sp1", Permissions: []string{"a", "b"}, RegistryScope: "selected", RegistryIDs: []string{"r1"}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("token = %+v, %v; want %+v", got, err, want)
		}
	})

	t.Run("token without scope", func(t *testing.T) {
		c := serve(t, `{"id":"k1"}`)
		got, err := c.CreateToken(t.Context(), CreateTokenInput{Name: "n", Permissions: []string{"p"}})
		if err != nil || got.Permissions != nil || got.RegistryScope != "" || got.RegistryIDs != nil {
			t.Errorf("token = %+v, %v", got, err)
		}
	})

	t.Run("trust policy", func(t *testing.T) {
		c := serve(t, `{"id":"p1","organization_id":"o1","provider":"github_actions","repository":"a/*","ref":"refs/heads/main","environment":"prod","tenant_id":"t1",
			"service_principal_id":"sp1","service_principal_deleted":true,"permissions":["x"],"registry_scope":"selected","registry_ids":["r1"],
			"repository_id":"1","repository_owner_id":"2","created_by":"u","created_at":"c"}`)
		got, err := c.CreateWorkloadIdentityTrustPolicy(t.Context(), "o1", WorkloadIdentityTrustPolicyInput{})
		want := &WorkloadIdentityTrustPolicy{ID: "p1", OrganizationID: "o1", Provider: "github_actions", Repository: "a/*", Ref: "refs/heads/main", Environment: "prod",
			TenantID: "t1", ServicePrincipalID: "sp1", ServicePrincipalDeleted: true, Permissions: []string{"x"}, RegistryScope: "selected", RegistryIDs: []string{"r1"},
			RepositoryID: "1", RepositoryOwnerID: "2", CreatedBy: "u", CreatedAt: "c"}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("policy = %+v, %v; want %+v", got, err, want)
		}
	})

	t.Run("bucket", func(t *testing.T) {
		c := serve(t, `{"tenant_id":"t1","bucket":"b","region":"r","auth_mode":"static","endpoint":"e","public_endpoint":"pe","force_path_style":true,
			"allow_private_endpoint":true,"access_key_id":"k","created_at":"c","can_presign":true,"has_content":true}`)
		got, err := c.GetBucket(t.Context(), "t1")
		if err != nil || !got.CanPresign || !got.HasContent || got.PublicEndpoint != "pe" || !got.AllowPrivateEndpoint || !got.ForcePathStyle || got.AuthMode != "static" {
			t.Errorf("bucket = %+v, %v", got, err)
		}
	})

	t.Run("registry optional fields", func(t *testing.T) {
		c := serve(t, `{"id":"r1","kind":"hosted","state":"active","addressing":"path","strict_mode":true,"retention_days":30,"settings":{"a":1},"warnings":["w"],"credential_recommended":true}`)
		got, err := c.GetRegistry(t.Context(), "t1", "r1")
		if err != nil || got.StrictMode == nil || !*got.StrictMode || got.Settings["a"] != float64(1) || len(got.Warnings) != 1 || !got.CredentialRecommended {
			t.Errorf("registry = %+v, %v", got, err)
		}
		c = serve(t, `{"id":"r2","kind":"mirror"}`)
		got, err = c.GetRegistry(t.Context(), "t1", "r2")
		if err != nil || got.StrictMode != nil || got.Settings != nil || got.Warnings != nil {
			t.Errorf("a mirror must leave strict_mode/settings/warnings unset: %+v, %v", got, err)
		}
	})
}

// Request bodies: optional inputs left at their zero value are omitted, so
// kurra applies its own defaults rather than receiving explicit zeros.
func TestRequests_OmitZeroOptionals(t *testing.T) {
	var body map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		body = nil
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{}`))
	})
	ctx := t.Context()

	_, _ = c.CreateToken(ctx, CreateTokenInput{Name: "n", Permissions: []string{"p"}})
	for _, k := range []string{"registry_ids", "expires_in_days", "never_expires"} {
		if _, present := body[k]; present {
			t.Errorf("CreateToken sent %q: %v", k, body)
		}
	}

	_, _ = c.CreateRegistry(ctx, "t", CreateRegistryInput{Ecosystem: "npm", Kind: "hosted", Slug: "s"})
	for _, k := range []string{"display_name", "upstream_url", "upstream_credential_id", "retention_days", "settings"} {
		if _, present := body[k]; present {
			t.Errorf("CreateRegistry sent %q: %v", k, body)
		}
	}

	_, _ = c.CreateUpstreamCredential(ctx, "t", CreateUpstreamCredentialInput{Name: "n", Scheme: "bearer", Secret: "s"})
	for _, k := range []string{"description", "username"} {
		if _, present := body[k]; present {
			t.Errorf("CreateUpstreamCredential sent %q: %v", k, body)
		}
	}

	_, _ = c.CreateWorkloadIdentityTrustPolicy(ctx, "o", WorkloadIdentityTrustPolicyInput{})
	for _, k := range []string{"repository_id", "repository_owner_id", "registry_ids"} {
		if _, present := body[k]; present {
			t.Errorf("CreateWorkloadIdentityTrustPolicy sent %q: %v", k, body)
		}
	}
}

// A disabled service principal is created enabled, then disabled with a PATCH,
// because kurra's create endpoint takes no `disabled`.
func TestCreateServicePrincipal_DisabledIsAFollowUpPatch(t *testing.T) {
	var calls []string
	var patch map[string]any
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method)
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPatch {
			_ = json.NewDecoder(r.Body).Decode(&patch)
			_, _ = w.Write([]byte(`{"id":"sp1","disabled":true}`))
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"sp1"}`))
	})
	sp, err := c.CreateServicePrincipal(t.Context(), "t", ServicePrincipalInput{Name: "n", Role: "reader", Disabled: true})
	if err != nil || !sp.Disabled || !reflect.DeepEqual(calls, []string{"POST", "PATCH"}) || patch["disabled"] != true {
		t.Errorf("sp = %+v, %v, calls = %v, patch = %v", sp, err, calls, patch)
	}
}

// If that follow-up PATCH fails, the principal exists but is enabled: the
// error must be reported rather than swallowed.
func TestCreateServicePrincipal_DisableFailureIsReported(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPatch {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"code":"forbidden","message":"no"}}`))
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"sp1"}`))
	})
	sp, err := c.CreateServicePrincipal(t.Context(), "t", ServicePrincipalInput{Name: "n", Role: "reader", Disabled: true})
	if err == nil {
		t.Fatal("expected the PATCH failure to surface")
	}
	if sp == nil || sp.ID != "sp1" {
		t.Errorf("the created principal must be returned with the error, got %+v", sp)
	}
}
