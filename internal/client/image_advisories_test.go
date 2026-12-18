package client

import (
	"net/http"
	"net/url"
	"reflect"
	"testing"
)

func TestGetImageAdvisories_SendsNameAndDigestAndMapsEveryField(t *testing.T) {
	var path string
	var q url.Values
	c := serveJSON(t, `{
		"state":"evaluated","mode":"block","floor":"high","evaluated_at":"2026-12-01T00:00:00Z","awaiting":["pkg:apk/alpine/busybox"],
		"summary":{"vulnerabilities":2,"fixable":1,"undecided":3,"components":40,"awaiting":1,
		  "by_severity":{"critical":1,"low":1},"unevaluated":{"unmatchable":2}},
		"vulnerabilities":[
		  {"id":"CVE-2026-1","aliases":["GHSA-1"],"severity":"critical","summary":"bad","fixable":true,"blocks":true,"excepted":false,
		   "packages":[{"purl":"pkg:apk/alpine/openssl@3.0.0","fixed_in":"3.0.1","layer":"sha256:l1"},{"purl":"pkg:apk/alpine/libssl@3.0.0"}]},
		  {"id":"GHSA-2","aliases":[],"severity":"low","summary":"meh","fixable":false,"blocks":false,"excepted":true,"packages":[]}
		],
		"unevaluated":[{"code":"no_advisory_source","detail":"amzn","purls":["pkg:rpm/amzn/x"]},{"code":"unmatchable","purls":[]}]
	}`, func(r *http.Request) { path, q = r.URL.Path, r.URL.Query() })

	got, err := c.GetImageAdvisories(t.Context(), "ten_1", "library/nginx", "sha256:abc")
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if path != "/api/v1/tenants/ten_1/image-advisories" || q.Get("name") != "library/nginx" || q.Get("digest") != "sha256:abc" || len(q) != 2 {
		t.Errorf("request = %s ? %v", path, q)
	}
	want := &ImageAdvisoryReport{
		State: "evaluated", Mode: "block", Floor: "high", EvaluatedAt: "2026-12-01T00:00:00Z",
		Awaiting: []string{"pkg:apk/alpine/busybox"},
		Summary: &ImageAdvisorySummary{
			Vulnerabilities: 2, Fixable: 1, Undecided: 3, Components: 40, Awaiting: 1,
			BySeverity: map[string]int{"critical": 1, "low": 1}, Unevaluated: map[string]int{"unmatchable": 2},
		},
		Vulnerabilities: []ImageAdvisoryVulnerability{
			{ID: "CVE-2026-1", Aliases: []string{"GHSA-1"}, Severity: "critical", Summary: "bad", Fixable: true, Blocks: true,
				Packages: []ImageAdvisoryPackage{
					{Purl: "pkg:apk/alpine/openssl@3.0.0", FixedIn: "3.0.1", Layer: "sha256:l1"},
					{Purl: "pkg:apk/alpine/libssl@3.0.0"},
				}},
			{ID: "GHSA-2", Aliases: []string{}, Severity: "low", Summary: "meh", Excepted: true},
		},
		Unevaluated: []ImageAdvisoryUnevaluated{
			{Code: "no_advisory_source", Detail: "amzn", Purls: []string{"pkg:rpm/amzn/x"}},
			{Code: "unmatchable", Purls: []string{}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("report = %+v\nwant     %+v", got, want)
	}
}

// not_evaluated carries a reason and no summary; nothing is known yet.
func TestGetImageAdvisories_NotEvaluated(t *testing.T) {
	c := serveJSON(t, `{"state":"not_evaluated","reason":"no_sbom","mode":"report","floor":"high","awaiting":[],"vulnerabilities":[],"unevaluated":[]}`, nil)
	got, err := c.GetImageAdvisories(t.Context(), "ten_1", "n", "sha256:x")
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if got.State != "not_evaluated" || got.Reason != "no_sbom" || got.Summary != nil || got.EvaluatedAt != "" || len(got.Vulnerabilities) != 0 || len(got.Unevaluated) != 0 {
		t.Errorf("report = %+v", got)
	}
}

func TestGetImageAdvisories_ErrorIsReported(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":"validation_error","message":"digest is required"}}`))
	})
	_, err := c.GetImageAdvisories(t.Context(), "ten_1", "n", "")
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.StatusCode != 400 || apiErr.Code != "validation_error" {
		t.Errorf("err = %v", err)
	}
}
