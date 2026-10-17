package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseError_Envelope(t *testing.T) {
	body := []byte(`{"error":{"code":"validation_error","message":"invalid request","details":[{"field":"bucket","message":"is required"},{"field":"region","message":"is required"}]}}`)
	e := parseError(http.StatusUnprocessableEntity, body)
	if e.StatusCode != 422 || e.Code != "validation_error" || e.Message != "invalid request" {
		t.Errorf("error = %+v", e)
	}
	if len(e.Details) != 2 || e.Details[0] != (FieldError{Field: "bucket", Message: "is required"}) {
		t.Errorf("details = %+v", e.Details)
	}
	if got := e.Error(); got != "kurra API error (422 validation_error): invalid request" {
		t.Errorf("Error() = %q", got)
	}
}

func TestParseError_NonEnvelopeBodies(t *testing.T) {
	for name, body := range map[string]string{
		"proxy html":  "<html>502 Bad Gateway</html>",
		"empty":       "",
		"no code":     `{"error":{"message":"x"}}`,
		"bare object": `{"code":"not_found","message":"x"}`, // the shape the vendored spec documents but kurra doesn't send
	} {
		t.Run(name, func(t *testing.T) {
			e := parseError(http.StatusBadGateway, []byte(body))
			if e.StatusCode != 502 || e.Code != "" || e.Message != body {
				t.Errorf("error = %+v", e)
			}
			if got := e.Error(); !strings.Contains(got, "status 502") {
				t.Errorf("Error() = %q, want the status code", got)
			}
		})
	}
}

func TestIsNotFound(t *testing.T) {
	notFound := &APIError{StatusCode: http.StatusNotFound, Code: "not_found"}
	if !IsNotFound(notFound) {
		t.Error("404 APIError should be not-found")
	}
	if !IsNotFound(fmt.Errorf("wrapped: %w", notFound)) {
		t.Error("a wrapped 404 should be not-found")
	}
	// Status, not code, decides: an unparseable 404 body still counts.
	if !IsNotFound(parseError(404, []byte("<html>"))) {
		t.Error("404 with a non-envelope body should be not-found")
	}
	for _, err := range []error{nil, errors.New("404"), &APIError{StatusCode: http.StatusForbidden, Code: "forbidden"}, &APIError{StatusCode: 500}} {
		if IsNotFound(err) {
			t.Errorf("IsNotFound(%v) = true", err)
		}
	}
}

// Every operation must surface kurra's error envelope rather than a generic
// decode failure, whatever the status. A representative one per verb.
func TestOperations_SurfaceAPIErrors(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		code := map[string]int{http.MethodGet: 404, http.MethodPost: 409, http.MethodPut: 422, http.MethodPatch: 403, http.MethodDelete: 500}[r.Method]
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "boom_" + r.Method, "message": "m"}})
	})
	ctx := t.Context()
	checks := map[string]func() error{
		"GET": func() error { _, err := c.GetServicePrincipal(ctx, "t", "sp"); return err },
		"POST": func() error {
			_, err := c.CreateServicePrincipal(ctx, "t", ServicePrincipalInput{Name: "n", Role: "reader"})
			return err
		},
		"PUT":    func() error { _, err := c.SetBucket(ctx, "t", SetBucketInput{Bucket: "b"}); return err },
		"PATCH":  func() error { _, err := c.UpdateServicePrincipal(ctx, "t", "sp", ServicePrincipalInput{}); return err },
		"DELETE": func() error { return c.DeleteServicePrincipal(ctx, "t", "sp") },
	}
	for method, call := range checks {
		var apiErr *APIError
		if err := call(); !errors.As(err, &apiErr) || apiErr.Code != "boom_"+method {
			t.Errorf("%s: error = %v, want an APIError with code boom_%s", method, err, method)
		}
	}
}

func TestNew(t *testing.T) {
	if _, err := New("https://kurra.example.com", "cg_x"); err != nil {
		t.Errorf("valid endpoint: %v", err)
	}
	if _, err := New("https://kurra.example.com/", "cg_x"); err != nil {
		t.Errorf("trailing slash: %v", err)
	}
}

// A trailing slash on the endpoint must not produce // in request paths.
func TestNew_TrailingSlashEndpoint(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "org_1"})
	}))
	t.Cleanup(srv.Close)

	c, err := New(srv.URL+"/", "cg_x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetOrganization(t.Context(), "org_1"); err != nil {
		t.Fatalf("GetOrganization: %v", err)
	}
	if strings.Contains(gotPath, "//") {
		t.Errorf("request path = %q", gotPath)
	}
}
