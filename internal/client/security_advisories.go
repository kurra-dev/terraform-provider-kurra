package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// SecurityAdvisoryItem is one advisory affecting a SecurityAdvisory row's
// (ecosystem, name, version), up to 10 per row (worst severity first);
// AdvisoryCount above len(Advisories) means the list was truncated.
type SecurityAdvisoryItem struct {
	ID                 string
	Title              string
	URL                string
	Severity           string
	Aliases            []string
	CWEs               []string
	Published          string
	Modified           string
	VulnerableVersions string
	PatchedVersions    string
	CVSSVector         string
	CVSSVersion        string
	CVSSScore          *float32
}

// SecurityAdvisory is one cached package's OSV-derived advisory summary
// (GET /tenants/{tenant_id}/security/advisories), the tenant-wide
// "Security advisories" list, ungated by any entitlement (unlike most
// enterprise resources in this provider).
type SecurityAdvisory struct {
	Ecosystem     string
	Name          string
	Version       string
	AdvisoryCount int
	WorstSeverity string
	Decision      string
	CheckedAt     string
	Advisories    []SecurityAdvisoryItem
}

// SecurityAdvisoryFilter is ListSecurityAdvisories' optional query
// filter/pagination input. A zero value is omitted from the request.
// Ecosystem and Decision are IN filters: the server accepts either
// repeated or comma-separated values (see gen.SecurityAdvisoryMeta's
// MultiFilter, always true for this provider's generated client).
type SecurityAdvisoryFilter struct {
	Ecosystem   []string
	Decision    []string
	MinSeverity string
	Cursor      string
	Limit       int
}

// ListSecurityAdvisories returns one page of tenantID's cached-package
// advisory summaries matching filter.
func (c *Client) ListSecurityAdvisories(ctx context.Context, tenantID string, filter SecurityAdvisoryFilter) ([]SecurityAdvisory, PageMeta, error) {
	params := &gen.GetApiV1TenantsTenantIdSecurityAdvisoriesParams{}
	if len(filter.Ecosystem) > 0 {
		params.Ecosystem = ptr(filter.Ecosystem)
	}
	if len(filter.Decision) > 0 {
		params.Decision = ptr(filter.Decision)
	}
	if filter.MinSeverity != "" {
		params.MinSeverity = ptr(filter.MinSeverity)
	}
	if filter.Cursor != "" {
		params.Cursor = ptr(filter.Cursor)
	}
	if filter.Limit != 0 {
		params.Limit = ptr(filter.Limit)
	}

	resp, err := c.gen.GetApiV1TenantsTenantIdSecurityAdvisoriesWithResponse(ctx, tenantID, params)
	if err != nil {
		return nil, PageMeta{}, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, PageMeta{}, parseError(resp.StatusCode(), resp.Body)
	}

	var out []SecurityAdvisory
	for _, a := range deref(resp.JSON200.Data) {
		row := SecurityAdvisory{
			Ecosystem:     a.Ecosystem,
			Name:          a.Name,
			Version:       a.Version,
			AdvisoryCount: a.AdvisoryCount,
			WorstSeverity: a.WorstSeverity,
			Decision:      deref(a.Decision),
			CheckedAt:     a.CheckedAt,
		}
		for _, item := range a.Advisories {
			sai := SecurityAdvisoryItem{
				ID:                 item.Id,
				Title:              deref(item.Title),
				URL:                deref(item.Url),
				Severity:           deref(item.Severity),
				Published:          deref(item.Published),
				Modified:           deref(item.Modified),
				VulnerableVersions: deref(item.VulnerableVersions),
				PatchedVersions:    deref(item.PatchedVersions),
			}
			if item.Aliases != nil {
				sai.Aliases = *item.Aliases
			}
			if item.Cwes != nil {
				sai.CWEs = *item.Cwes
			}
			if item.Cvss != nil {
				sai.CVSSVector = deref(item.Cvss.Vector)
				sai.CVSSVersion = deref(item.Cvss.Version)
				sai.CVSSScore = item.Cvss.Score
			}
			row.Advisories = append(row.Advisories, sai)
		}
		out = append(out, row)
	}
	return out, pageMetaFromSecurityAdvisoryMeta(resp.JSON200.Meta), nil
}
