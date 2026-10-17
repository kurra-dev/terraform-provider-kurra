package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// BlockedReference is an advisory (or similar) a block cites.
type BlockedReference struct {
	ID       string
	Severity string
	Title    string
	URL      string
}

// BlockedArtifact is one artifact a gate blocked for a tenant (manual
// governance, advisory checks, license policy, typosquat reputation, minimum
// release age, signatures, attestations or a scan), including ones never
// cached because the block stopped the first pull.
type BlockedArtifact struct {
	ID             string
	TenantID       string
	Ecosystem      string
	Name           string
	Version        string
	Path           string
	Gate           string
	Status         string // active, resolved or excepted
	BlockCount     int    // refused downloads
	FirstBlockedAt string
	LastBlockedAt  string
	AvailableAt    string // when a minimum-age block lifts
	ResolvedAt     string
	Reasons        []string
	References     []BlockedReference
}

// BlockedArtifactFilter is ListBlockedArtifacts' optional query
// filter/pagination input. A zero value is omitted from the request. Status,
// Gate and Ecosystem each take a comma-separated list; kurra answers 422 for
// an unknown status or gate.
type BlockedArtifactFilter struct {
	Status    string
	Gate      string
	Ecosystem string
	Query     string // substring of the package name
	Cursor    string
	Limit     int
}

// ListBlockedArtifacts returns one page of tenantID's blocked artifacts,
// newest first.
func (c *Client) ListBlockedArtifacts(ctx context.Context, tenantID string, filter BlockedArtifactFilter) ([]BlockedArtifact, PageMeta, error) {
	params := &gen.GetApiV1TenantsTenantIdSecurityBlockedArtifactsParams{}
	if filter.Status != "" {
		params.Status = ptr(gen.GetApiV1TenantsTenantIdSecurityBlockedArtifactsParamsStatus(filter.Status))
	}
	if filter.Gate != "" {
		params.Gate = ptr(gen.GetApiV1TenantsTenantIdSecurityBlockedArtifactsParamsGate(filter.Gate))
	}
	if filter.Ecosystem != "" {
		params.Ecosystem = ptr(filter.Ecosystem)
	}
	if filter.Query != "" {
		params.Q = ptr(filter.Query)
	}
	if filter.Cursor != "" {
		params.Cursor = ptr(filter.Cursor)
	}
	if filter.Limit != 0 {
		params.Limit = ptr(filter.Limit)
	}

	resp, err := c.gen.GetApiV1TenantsTenantIdSecurityBlockedArtifactsWithResponse(ctx, tenantID, params)
	if err != nil {
		return nil, PageMeta{}, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, PageMeta{}, parseError(resp.StatusCode(), resp.Body)
	}

	var out []BlockedArtifact
	for _, a := range resp.JSON200.Data {
		ba := BlockedArtifact{
			ID:             a.Id,
			TenantID:       a.TenantId,
			Ecosystem:      a.Ecosystem,
			Name:           a.Name,
			Version:        deref(a.Version),
			Path:           deref(a.Path),
			BlockCount:     a.BlockCount,
			FirstBlockedAt: a.FirstBlockedAt,
			LastBlockedAt:  a.LastBlockedAt,
			AvailableAt:    deref(a.AvailableAt),
			ResolvedAt:     deref(a.ResolvedAt),
			Reasons:        a.Reasons,
			Gate:           string(a.Gate),
			Status:         string(a.Status),
		}
		if a.References != nil {
			for _, r := range *a.References {
				ba.References = append(ba.References, BlockedReference{
					ID: r.Id, Severity: deref(r.Severity), Title: deref(r.Title), URL: deref(r.Url),
				})
			}
		}
		out = append(out, ba)
	}
	meta := PageMeta{HasMore: resp.JSON200.Meta.HasMore, NextCursor: deref(resp.JSON200.Meta.NextCursor)}
	return out, meta, nil
}
