package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestSetBucket_IsIdempotentPut(t *testing.T) {
	var gotMethod string
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tenant_id": "tenant_1", "bucket": "acme-artifacts", "region": "us-east-1",
			"auth_mode": "static", "access_key_id": "AKIA...", "created_at": "2026-01-01T00:00:00Z",
		})
	})

	got, err := c.SetBucket(t.Context(), "tenant_1", SetBucketInput{
		Bucket: "acme-artifacts", Region: "us-east-1", AuthMode: "static",
		AccessKeyID: "AKIA...", SecretAccessKey: "shh",
	})
	if err != nil {
		t.Fatalf("SetBucket: %v", err)
	}
	if gotMethod != http.MethodPut {
		t.Errorf("method = %q, want PUT (SetBucket must be usable for both create and update)", gotMethod)
	}
	if got.Bucket != "acme-artifacts" || got.AuthMode != "static" {
		t.Errorf("SetBucket = %+v, unexpected", got)
	}
}

func TestGetBucket_ReturnsAssumeRolePolicies(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tenant_id": "tenant_1", "bucket": "acme-artifacts", "region": "us-east-1",
			"auth_mode": "assume_role", "role_arn": "arn:aws:iam::123:role/kurra",
			"external_id": "ext-123", "trust_policy": "{...}", "bucket_policy": "{...}",
		})
	})

	got, err := c.GetBucket(t.Context(), "tenant_1")
	if err != nil {
		t.Fatalf("GetBucket: %v", err)
	}
	if got.TrustPolicy == "" || got.BucketPolicy == "" || got.ExternalID != "ext-123" {
		t.Errorf("GetBucket = %+v, missing assume_role fields", got)
	}
}

func TestDeleteBucket_TreatsNoContentAsSuccess(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	if err := c.DeleteBucket(t.Context(), "tenant_1"); err != nil {
		t.Fatalf("DeleteBucket: %v", err)
	}
}
