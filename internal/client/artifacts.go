package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// ArtifactSummary is one cached package (one row per ecosystem+name, not
// per version; see ArtifactFilter.Version to narrow within a package)
// as returned by GET /tenants/{tenant_id}/artifacts.
type ArtifactSummary struct {
	Name           string
	Ecosystem      string
	VersionCount   int
	DownloadCount  int
	LastAccessedAt string
	Hosted         bool
}

// ArtifactFilter is ListArtifacts' optional query filter/pagination
// input, mirroring every field the search endpoint supports. A zero
// value (empty string / 0) is omitted from the request.
type ArtifactFilter struct {
	Ecosystem        string
	NotEcosystem     string
	Name             string
	NotName          string
	Version          string
	NotVersion       string
	Platform         string
	NotPlatform      string
	Path             string
	NotPath          string
	Upstream         string
	NotUpstream      string
	SHA256           string
	SHA1             string
	SHA              string
	MinSizeBytes     int
	MaxSizeBytes     int
	MinDownloadCount int
	MaxDownloadCount int
	CachedAfter      string
	CachedBefore     string
	AccessedAfter    string
	AccessedBefore   string
	Cursor           string
	Limit            int
}

// ListArtifacts returns one page of tenantID's cached-artifact catalog
// matching filter.
func (c *Client) ListArtifacts(ctx context.Context, tenantID string, filter ArtifactFilter) ([]ArtifactSummary, PageMeta, error) {
	params := &gen.GetApiV1TenantsTenantIdArtifactsParams{}
	if filter.Ecosystem != "" {
		params.Ecosystem = ptr(filter.Ecosystem)
	}
	if filter.NotEcosystem != "" {
		params.NotEcosystem = ptr(filter.NotEcosystem)
	}
	if filter.Name != "" {
		params.Name = ptr(filter.Name)
	}
	if filter.NotName != "" {
		params.NotName = ptr(filter.NotName)
	}
	if filter.Version != "" {
		params.Version = ptr(filter.Version)
	}
	if filter.NotVersion != "" {
		params.NotVersion = ptr(filter.NotVersion)
	}
	if filter.Platform != "" {
		params.Platform = ptr(filter.Platform)
	}
	if filter.NotPlatform != "" {
		params.NotPlatform = ptr(filter.NotPlatform)
	}
	if filter.Path != "" {
		params.Path = ptr(filter.Path)
	}
	if filter.NotPath != "" {
		params.NotPath = ptr(filter.NotPath)
	}
	if filter.Upstream != "" {
		params.Upstream = ptr(filter.Upstream)
	}
	if filter.NotUpstream != "" {
		params.NotUpstream = ptr(filter.NotUpstream)
	}
	if filter.SHA256 != "" {
		params.Sha256 = ptr(filter.SHA256)
	}
	if filter.SHA1 != "" {
		params.Sha1 = ptr(filter.SHA1)
	}
	if filter.SHA != "" {
		params.Sha = ptr(filter.SHA)
	}
	if filter.MinSizeBytes != 0 {
		params.MinSizeBytes = ptr(filter.MinSizeBytes)
	}
	if filter.MaxSizeBytes != 0 {
		params.MaxSizeBytes = ptr(filter.MaxSizeBytes)
	}
	if filter.MinDownloadCount != 0 {
		params.MinDownloadCount = ptr(filter.MinDownloadCount)
	}
	if filter.MaxDownloadCount != 0 {
		params.MaxDownloadCount = ptr(filter.MaxDownloadCount)
	}
	if filter.CachedAfter != "" {
		params.CachedAfter = ptr(filter.CachedAfter)
	}
	if filter.CachedBefore != "" {
		params.CachedBefore = ptr(filter.CachedBefore)
	}
	if filter.AccessedAfter != "" {
		params.AccessedAfter = ptr(filter.AccessedAfter)
	}
	if filter.AccessedBefore != "" {
		params.AccessedBefore = ptr(filter.AccessedBefore)
	}
	if filter.Cursor != "" {
		params.Cursor = ptr(filter.Cursor)
	}
	if filter.Limit != 0 {
		params.Limit = ptr(filter.Limit)
	}

	resp, err := c.gen.GetApiV1TenantsTenantIdArtifactsWithResponse(ctx, tenantID, params)
	if err != nil {
		return nil, PageMeta{}, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, PageMeta{}, parseError(resp.StatusCode(), resp.Body)
	}

	var out []ArtifactSummary
	for _, p := range deref(resp.JSON200.Data) {
		out = append(out, ArtifactSummary{
			Name:           p.Name,
			Ecosystem:      p.Ecosystem,
			VersionCount:   p.VersionCount,
			DownloadCount:  p.DownloadCount,
			LastAccessedAt: p.LastAccessedAt,
			Hosted:         p.Hosted,
		})
	}
	return out, pageMetaFromGen(resp.JSON200.Meta), nil
}
