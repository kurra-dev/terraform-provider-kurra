package client

import (
	"net/http"
	"net/url"
	"reflect"
	"testing"
)

func serveJSON(t *testing.T, body string, onRequest func(*http.Request)) *Client {
	t.Helper()
	return newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if onRequest != nil {
			onRequest(r)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	})
}

func TestListWorkloadIdentityProviders_MapsEveryField(t *testing.T) {
	c := serveJSON(t, `{"data":[
		{"id":"github_actions","display_name":"GitHub Actions","issuer":"https://token.actions.githubusercontent.com","audience":"kurra","immutable_ids":true,
		 "example_subject":"repo:acme/app:ref:refs/heads/main",
		 "repository":{"claim":"repository","label":"Repository","example":"acme/app"},
		 "ref":{"claim":"ref","label":"Ref","example":"refs/heads/main"},
		 "environment":{"claim":"environment","label":"Environment","example":"production"}},
		{"id":"gitlab_ci","issuer":"https://gitlab.*","issuer_is_pattern":true}
	]}`, nil)

	got, err := c.ListWorkloadIdentityProviders(t.Context(), "ten_1")
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	want := WorkloadIdentityProvider{
		ID: "github_actions", DisplayName: "GitHub Actions", Issuer: "https://token.actions.githubusercontent.com", Audience: "kurra",
		ImmutableIDs: true, ExampleSubject: "repo:acme/app:ref:refs/heads/main",
		Repository:  WorkloadIdentityProviderField{Claim: "repository", Label: "Repository", Example: "acme/app"},
		Ref:         WorkloadIdentityProviderField{Claim: "ref", Label: "Ref", Example: "refs/heads/main"},
		Environment: WorkloadIdentityProviderField{Claim: "environment", Label: "Environment", Example: "production"},
	}
	if !reflect.DeepEqual(got[0], want) {
		t.Errorf("provider 0 = %+v\nwant %+v", got[0], want)
	}
	// A provider without environments or immutable ids leaves them zero.
	if !got[1].IssuerIsPattern || got[1].ImmutableIDs || got[1].Environment != (WorkloadIdentityProviderField{}) {
		t.Errorf("provider 1 = %+v", got[1])
	}
}

func TestListDeliveryCapabilities_MapsCapabilities(t *testing.T) {
	c := serveJSON(t, `{"data":[
		{"ecosystem":"npm","kind":"mirror","addressing":"path","capability":{"redirect":true,"redirectable_routes":["tarballs"],"always_proxied":["metadata"],"warnings":["w"]}},
		{"ecosystem":"apk","kind":"hosted","addressing":"path","capability":{"redirect":false,"proxy_only_reason":"clients can't follow redirects"}},
		{"ecosystem":"helm","kind":"mirror","addressing":"hostname"}
	]}`, nil)

	got, err := c.ListDeliveryCapabilities(t.Context())
	if err != nil || len(got) != 3 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if !got[0].Redirect || got[0].Kind != "mirror" || got[0].Addressing != "path" ||
		!reflect.DeepEqual(got[0].RedirectableRoutes, []string{"tarballs"}) || !reflect.DeepEqual(got[0].AlwaysProxied, []string{"metadata"}) || len(got[0].Warnings) != 1 {
		t.Errorf("npm = %+v", got[0])
	}
	if got[1].Redirect || got[1].ProxyOnlyReason == "" {
		t.Errorf("apk = %+v", got[1])
	}
	// An entry with no capability object decodes to a proxy-only zero value.
	if got[2].Redirect || got[2].Addressing != "hostname" {
		t.Errorf("helm = %+v", got[2])
	}
}

func TestListBlockedArtifacts_SendsEveryFilterAndMapsRows(t *testing.T) {
	var q url.Values
	c := serveJSON(t, `{"data":[{
		"id":"b1","tenant_id":"t1","ecosystem":"npm","name":"left-pad","version":"1.0.0","path":"/left-pad/-/left-pad-1.0.0.tgz",
		"gate":"advisory","status":"active","block_count":7,"first_blocked_at":"f","last_blocked_at":"l","available_at":"a","resolved_at":"r",
		"reasons":["GHSA-1"],"references":[{"id":"GHSA-1","severity":"critical","title":"bad","url":"https://x"}]
	}],"meta":{"has_more":true,"next_cursor":"c2","limit":50}}`, func(r *http.Request) { q = r.URL.Query() })

	got, meta, err := c.ListBlockedArtifacts(t.Context(), "t1", BlockedArtifactFilter{
		Status: "active,excepted", Gate: "advisory,license", Ecosystem: "npm", Query: "left", Cursor: "c1", Limit: 9,
	})
	if err != nil || len(got) != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
	want := map[string]string{"status": "active,excepted", "gate": "advisory,license", "ecosystem": "npm", "q": "left", "cursor": "c1", "limit": "9"}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("query %s = %q, want %q", k, q.Get(k), v)
		}
	}
	if len(q) != len(want) {
		t.Errorf("sent %d params, want %d: %v", len(q), len(want), q)
	}
	a := got[0]
	if a.ID != "b1" || a.Gate != "advisory" || a.Status != "active" || a.BlockCount != 7 || a.AvailableAt != "a" || a.ResolvedAt != "r" ||
		!reflect.DeepEqual(a.Reasons, []string{"GHSA-1"}) || len(a.References) != 1 || a.References[0].URL != "https://x" || a.References[0].Severity != "critical" {
		t.Errorf("artifact = %+v", a)
	}
	if !meta.HasMore || meta.NextCursor != "c2" {
		t.Errorf("meta = %+v", meta)
	}
}

func TestListBlockedArtifacts_ZeroFilterSendsNothingAndNoMetaIsFine(t *testing.T) {
	var raw string
	c := serveJSON(t, `{"data":[]}`, func(r *http.Request) { raw = r.URL.RawQuery })
	got, meta, err := c.ListBlockedArtifacts(t.Context(), "t1", BlockedArtifactFilter{})
	if err != nil || len(got) != 0 || meta.HasMore || raw != "" {
		t.Errorf("got %+v, %+v, %v, query %q", got, meta, err, raw)
	}
}

// An invalid status or gate is kurra's 422; it must reach the caller as such.
func TestListBlockedArtifacts_ValidationErrorIsReported(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":{"code":"validation_error","message":"unknown gate"}}`))
	})
	_, _, err := c.ListBlockedArtifacts(t.Context(), "t1", BlockedArtifactFilter{Gate: "bogus"})
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.StatusCode != 422 || apiErr.Code != "validation_error" {
		t.Errorf("err = %v", err)
	}
}
