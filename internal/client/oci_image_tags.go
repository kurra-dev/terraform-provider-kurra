package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// OCITag is one resolved tag of a cached OCI image (docker/helm)
// (GET /tenants/{tenant_id}/oci-images/tags), the package-detail page's
// tag list; not the manifest/history/chart-metadata breakdowns, which
// are out of scope for this provider's data sources.
type OCITag struct {
	Tag            string
	ManifestDigest string
	MediaType      string
	ResolvedAt     string
}

// OCIImageTagFilter is ListOCIImageTags' optional pagination input. A
// zero value is omitted from the request.
type OCIImageTagFilter struct {
	Cursor string
	Limit  int
}

// ListOCIImageTags returns one page of tags resolved for the OCI image
// identified by (ecosystem, name) under tenantID, e.g. ecosystem
// "docker", name "library/nginx".
func (c *Client) ListOCIImageTags(ctx context.Context, tenantID, ecosystem, name string, filter OCIImageTagFilter) ([]OCITag, PageMeta, error) {
	params := &gen.GetApiV1TenantsTenantIdOciImagesTagsParams{Ecosystem: ecosystem, Name: name}
	if filter.Cursor != "" {
		params.Cursor = ptr(filter.Cursor)
	}
	if filter.Limit != 0 {
		params.Limit = ptr(filter.Limit)
	}

	resp, err := c.gen.GetApiV1TenantsTenantIdOciImagesTagsWithResponse(ctx, tenantID, params)
	if err != nil {
		return nil, PageMeta{}, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, PageMeta{}, parseError(resp.StatusCode(), resp.Body)
	}

	var out []OCITag
	for _, t := range deref(resp.JSON200.Data) {
		out = append(out, OCITag{
			Tag:            t.Tag,
			ManifestDigest: t.ManifestDigest,
			MediaType:      t.MediaType,
			ResolvedAt:     t.ResolvedAt,
		})
	}
	return out, pageMetaFromGen(resp.JSON200.Meta), nil
}
