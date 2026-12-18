package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// ImageAdvisoryException lets pulls of container images through, until
// ExpiresAt, despite one vulnerability that would otherwise refuse them in
// block mode. Digest narrows it to one image manifest and Component to one
// package (a purl without its version); empty covers every image or package.
type ImageAdvisoryException struct {
	ID              string
	TenantID        string
	VulnerabilityID string
	Digest          string
	Component       string
	Reason          string
	ExpiresAt       string
	CreatedAt       string
	CreatedBy       string
}

// ImageAdvisoryExceptionInput is CreateImageAdvisoryException's input.
type ImageAdvisoryExceptionInput struct {
	VulnerabilityID string
	Digest          string
	Component       string
	Reason          string
	ExpiresAt       string // RFC 3339, at most a year ahead
}

// CreateImageAdvisoryException adds an exception. kurra has no update.
func (c *Client) CreateImageAdvisoryException(ctx context.Context, tenantID string, in ImageAdvisoryExceptionInput) (*ImageAdvisoryException, error) {
	resp, err := c.gen.PostApiV1TenantsTenantIdImageAdvisoriesExceptionsWithResponse(ctx, tenantID, gen.CreateImageAdvisoryExceptionRequest{
		VulnerabilityId: in.VulnerabilityID,
		Digest:          in.Digest,
		Component:       in.Component,
		Reason:          in.Reason,
		ExpiresAt:       in.ExpiresAt,
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusCreated || resp.JSON201 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return imageAdvisoryExceptionFromGen(resp.JSON201), nil
}

// ListImageAdvisoryExceptions returns the tenant's exceptions, expired ones
// included (they no longer let anything through). The list is unpaged.
func (c *Client) ListImageAdvisoryExceptions(ctx context.Context, tenantID string) ([]ImageAdvisoryException, error) {
	resp, err := c.gen.GetApiV1TenantsTenantIdImageAdvisoriesExceptionsWithResponse(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	var out []ImageAdvisoryException
	for _, e := range resp.JSON200.Exceptions {
		out = append(out, *imageAdvisoryExceptionFromGen(&e))
	}
	return out, nil
}

// GetImageAdvisoryException finds exceptionID among the tenant's exceptions;
// kurra has no single-item GET.
func (c *Client) GetImageAdvisoryException(ctx context.Context, tenantID, exceptionID string) (*ImageAdvisoryException, error) {
	all, err := c.ListImageAdvisoryExceptions(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == exceptionID {
			return &all[i], nil
		}
	}
	return nil, &APIError{StatusCode: http.StatusNotFound, Code: "not_found", Message: "image advisory exception not found"}
}

func (c *Client) DeleteImageAdvisoryException(ctx context.Context, tenantID, exceptionID string) error {
	resp, err := c.gen.DeleteApiV1TenantsTenantIdImageAdvisoriesExceptionsExceptionIdWithResponse(ctx, tenantID, exceptionID)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}

func imageAdvisoryExceptionFromGen(e *gen.ImageadvisoryException) *ImageAdvisoryException {
	return &ImageAdvisoryException{
		ID:              e.Id,
		TenantID:        e.TenantId,
		VulnerabilityID: e.VulnerabilityId,
		Digest:          deref(e.Digest),
		Component:       deref(e.Component),
		Reason:          e.Reason,
		ExpiresAt:       e.ExpiresAt,
		CreatedAt:       e.CreatedAt,
		CreatedBy:       deref(e.CreatedBy),
	}
}
