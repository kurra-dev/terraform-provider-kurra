package client

import (
	"net/http"
	"reflect"
	"testing"
)

func TestListSigningKeys_MapsEveryField(t *testing.T) {
	var path string
	c := serveJSON(t, `{"data":[
		{"key_id":"k1","key_type":"gpg","algorithm":"RSA","bits":4096,"fingerprint":"ABCD","expires_at_key":"2027-01-01T00:00:00Z",
		 "registries":[
		   {"registry_id":"reg_1","key_id":"rk1","slug":"apt-main","display_name":"APT main","label":"release","ecosystem":"apt","kind":"hosted","added_at":"2026-01-01T00:00:00Z","revoked_at":null},
		   {"registry_id":"reg_2","key_id":"rk2","slug":"rpm","display_name":"RPM","label":"old","ecosystem":"rpm","kind":"hosted","added_at":"2026-02-01T00:00:00Z","revoked_at":"2026-03-01T00:00:00Z"}
		 ]},
		{"key_id":"k2","key_type":"rsa","algorithm":"RSA","bits":2048,"fingerprint":"EF01","expires_at_key":null,"registries":[]}
	]}`, func(r *http.Request) { path = r.URL.Path })

	got, err := c.ListSigningKeys(t.Context(), "ten_1")
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if path != "/api/v1/tenants/ten_1/signing-keys" {
		t.Errorf("path = %s", path)
	}
	want := TenantSigningKey{
		KeyID: "k1", KeyType: "gpg", Algorithm: "RSA", Bits: 4096, Fingerprint: "ABCD", ExpiresAt: ptr("2027-01-01T00:00:00Z"),
		Registries: []TenantSigningKeyRegistry{
			{RegistryID: "reg_1", KeyID: "rk1", Slug: "apt-main", DisplayName: "APT main", Label: "release", Ecosystem: "apt", Kind: "hosted", AddedAt: "2026-01-01T00:00:00Z"},
			{RegistryID: "reg_2", KeyID: "rk2", Slug: "rpm", DisplayName: "RPM", Label: "old", Ecosystem: "rpm", Kind: "hosted", AddedAt: "2026-02-01T00:00:00Z", RevokedAt: ptr("2026-03-01T00:00:00Z")},
		},
	}
	if !reflect.DeepEqual(got[0], want) {
		t.Errorf("key 0 = %+v\nwant %+v", got[0], want)
	}
	want1 := TenantSigningKey{KeyID: "k2", KeyType: "rsa", Algorithm: "RSA", Bits: 2048, Fingerprint: "EF01"}
	if !reflect.DeepEqual(got[1], want1) {
		t.Errorf("key 1 = %+v\nwant %+v", got[1], want1)
	}
}

// Listing keys needs registries:admin; a 403 must reach the caller as such.
func TestListSigningKeys_ForbiddenIsReported(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":"forbidden","message":"registries:admin required"}}`))
	})
	_, err := c.ListSigningKeys(t.Context(), "ten_1")
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.StatusCode != 403 || apiErr.Code != "forbidden" {
		t.Errorf("err = %v", err)
	}
}
