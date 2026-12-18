package client

import (
	"net/http"
	"net/url"
	"reflect"
	"testing"
)

func TestGetOCIBuildInfo_SendsEveryParamAndMapsEveryField(t *testing.T) {
	var path string
	var q url.Values
	c := serveJSON(t, `{"data":[
		{"registry_id":"reg_1","state":"fetched","mode":"fetch","reported_by":"registry-1.docker.io","checked_at":"2026-12-01T00:00:00Z",
		 "annotations":{"base_name":"docker.io/library/alpine:3.20","base_digest":"sha256:base","source":"https://github.com/acme/app","revision":"abc123"},
		 "attestation":{"predicate_type":"https://slsa.dev/provenance/v0.2","builder_id":"https://github.com/actions/runner","source_repository":"https://github.com/acme/app",
		   "source_ref":"refs/heads/main","source_path":"Dockerfile","dockerfile":"FROM alpine","dockerfile_truncated":true,"subject_matches":true,
		   "attestation_digest":"sha256:att","statement_digest":"sha256:stmt",
		   "materials":[{"ref":"docker.io/docker/dockerfile:1","digest":"sha256:fe","platform":"linux/amd64","frontend":true},{"ref":"docker.io/library/alpine:3.20","frontend":false}]}},
		{"registry_id":"reg_2","state":"none","mode":"off","reason":"build_info is off","reported_by":"ghcr.io","annotations":{}}
	]}`, func(r *http.Request) { path, q = r.URL.Path, r.URL.Query() })

	got, err := c.GetOCIBuildInfo(t.Context(), "ten_1", "acme/app", "sha256:abc", "reg_1")
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if path != "/api/v1/tenants/ten_1/oci-images/build-info" || q.Get("name") != "acme/app" || q.Get("digest") != "sha256:abc" || q.Get("registry_id") != "reg_1" || len(q) != 3 {
		t.Errorf("request = %s ? %v", path, q)
	}
	want := OCIBuildInfo{
		RegistryID: "reg_1", State: "fetched", Mode: "fetch", ReportedBy: "registry-1.docker.io", CheckedAt: "2026-12-01T00:00:00Z",
		Annotations: OCIBuildAnnotations{BaseName: "docker.io/library/alpine:3.20", BaseDigest: "sha256:base", Source: "https://github.com/acme/app", Revision: "abc123"},
		Attestation: &OCIBuildAttestation{
			PredicateType: "https://slsa.dev/provenance/v0.2", BuilderID: "https://github.com/actions/runner", SourceRepository: "https://github.com/acme/app",
			SourceRef: "refs/heads/main", SourcePath: "Dockerfile", Dockerfile: "FROM alpine", DockerfileTruncated: true, SubjectMatches: true,
			AttestationDigest: "sha256:att", StatementDigest: "sha256:stmt",
			Materials: []OCIBuildMaterial{
				{Ref: "docker.io/docker/dockerfile:1", Digest: "sha256:fe", Platform: "linux/amd64", Frontend: true},
				{Ref: "docker.io/library/alpine:3.20"},
			},
		},
	}
	if !reflect.DeepEqual(got[0], want) {
		t.Errorf("build 0 = %+v\nwant %+v", got[0], want)
	}
	want1 := OCIBuildInfo{RegistryID: "reg_2", State: "none", Mode: "off", Reason: "build_info is off", ReportedBy: "ghcr.io"}
	if !reflect.DeepEqual(got[1], want1) {
		t.Errorf("build 1 = %+v\nwant %+v", got[1], want1)
	}
}

// Without a registry_id the parameter is left out; an image no mirror
// recorded is an empty list, not an error.
func TestGetOCIBuildInfo_NoRegistryAndEmpty(t *testing.T) {
	var q url.Values
	c := serveJSON(t, `{"data":[]}`, func(r *http.Request) { q = r.URL.Query() })
	got, err := c.GetOCIBuildInfo(t.Context(), "ten_1", "acme/app", "sha256:abc", "")
	if err != nil || len(got) != 0 {
		t.Errorf("got %+v, %v", got, err)
	}
	if q.Has("registry_id") || len(q) != 2 {
		t.Errorf("query = %v", q)
	}
}

func TestGetOCIBuildInfo_ErrorIsReported(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":"validation_error","message":"bad digest"}}`))
	})
	_, err := c.GetOCIBuildInfo(t.Context(), "ten_1", "n", "bogus", "")
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.StatusCode != 400 || apiErr.Code != "validation_error" {
		t.Errorf("err = %v", err)
	}
}
