package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// Bucket mirrors kurra's bucketResponse wire type: a tenant's own
// S3-compatible bucket. Unlike every other resource, kurra's bucket
// endpoint is a true idempotent PUT-upsert with a real single-item GET
// (there's only ever one bucket per tenant), so kurra_bucket supports a
// genuine in-place Update, no RequiresReplace needed. SecretAccessKey is
// never populated on read; see SetBucketInput's doc.
type Bucket struct {
	TenantID             string
	Bucket               string
	Region               string
	AuthMode             string
	Endpoint             string
	ForcePathStyle       bool
	RoleARN              string
	ExternalID           string // assume_role only; kurra-generated, read-only
	AccessKeyID          string
	CreatedAt            string
	TrustPolicy          string // assume_role only; paste into the tenant's AWS account
	BucketPolicy         string // assume_role only; paste into the tenant's AWS account
	PublicEndpoint       string // address presigned URLs are signed for, when different from Endpoint
	AllowPrivateEndpoint bool   // AuthModeStatic only; org-owner-only override to let Endpoint resolve to a private (RFC1918) address
	CanPresign           bool   // storage can mint presigned URLs, which a registry's redirect delivery mode needs
	HasContent           bool   // the tenant has stored something; the bucket name can no longer change and the config can't be deleted
}

// SetBucketInput is SetBucket's input. SecretAccessKey is write-only:
// kurra's bucketResponse never echoes it back (see kurra's putBucketRequest
// doc comment: "write-only, never returned").
type SetBucketInput struct {
	Bucket               string
	Region               string
	AuthMode             string
	Endpoint             string
	ForcePathStyle       bool
	RoleARN              string
	AccessKeyID          string
	SecretAccessKey      string
	PublicEndpoint       string
	AllowPrivateEndpoint bool
}

// SetBucket upserts tenantID's bucket (kurra's PUT is idempotent, so
// creating and updating are the same call).
func (c *Client) SetBucket(ctx context.Context, tenantID string, in SetBucketInput) (*Bucket, error) {
	req := gen.SetBucketRequest{
		Bucket:               in.Bucket,
		Region:               in.Region,
		AuthMode:             gen.BucketAuthMode(in.AuthMode),
		Endpoint:             &in.Endpoint,
		ForcePathStyle:       &in.ForcePathStyle,
		RoleArn:              &in.RoleARN,
		AccessKeyId:          &in.AccessKeyID,
		PublicEndpoint:       &in.PublicEndpoint,
		AllowPrivateEndpoint: &in.AllowPrivateEndpoint,
	}
	if in.SecretAccessKey != "" {
		req.SecretAccessKey = &in.SecretAccessKey
	}
	resp, err := c.gen.PutApiV1TenantsTenantIdBucketWithResponse(ctx, tenantID, req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return bucketFromGen(resp.JSON200), nil
}

// GetBucket fetches tenantID's bucket.
func (c *Client) GetBucket(ctx context.Context, tenantID string) (*Bucket, error) {
	resp, err := c.gen.GetApiV1TenantsTenantIdBucketWithResponse(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return bucketFromGen(resp.JSON200), nil
}

// DeleteBucket removes tenantID's bucket configuration.
func (c *Client) DeleteBucket(ctx context.Context, tenantID string) error {
	resp, err := c.gen.DeleteApiV1TenantsTenantIdBucketWithResponse(ctx, tenantID)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}

func bucketFromGen(b *gen.Bucket) *Bucket {
	out := &Bucket{
		TenantID:             b.TenantId,
		Bucket:               b.Bucket,
		Region:               b.Region,
		AuthMode:             string(b.AuthMode),
		Endpoint:             deref(b.Endpoint),
		ForcePathStyle:       deref(b.ForcePathStyle),
		RoleARN:              deref(b.RoleArn),
		ExternalID:           deref(b.ExternalId),
		AccessKeyID:          deref(b.AccessKeyId),
		CreatedAt:            b.CreatedAt,
		TrustPolicy:          deref(b.TrustPolicy),
		BucketPolicy:         deref(b.BucketPolicy),
		PublicEndpoint:       deref(b.PublicEndpoint),
		AllowPrivateEndpoint: deref(b.AllowPrivateEndpoint),
		CanPresign:           b.CanPresign,
		HasContent:           b.HasContent,
	}
	return out
}
