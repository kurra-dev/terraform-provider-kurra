package client

import (
	"context"
	"net/http"
	"strconv"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// ExploitPrediction is an EPSS exploit-likelihood reading for a CVE.
type ExploitPrediction struct {
	CVE         string
	Probability float64
	Percentile  float64
	ScoreDate   string // YYYY-MM-DD
	Tier        string // very_high, high, moderate, low or very_low
}

// KnownExploited is an entry of CISA's Known Exploited Vulnerabilities
// catalogue.
type KnownExploited struct {
	CVE                string
	VulnerabilityName  string
	VendorProject      string
	Product            string
	DateAdded          string // YYYY-MM-DD
	DueDate            string // CISA's date for US federal agencies; empty when none
	RequiredAction     string
	KnownRansomwareUse bool
	ReferenceURLs      []string
}

// float64FromFloat32 widens a float32 decoded from JSON without surfacing
// float32 noise (9.8 stays 9.8, not 9.800000190734863).
func float64FromFloat32(f float32) float64 {
	parsed, err := strconv.ParseFloat(strconv.FormatFloat(float64(f), 'g', -1, 32), 64)
	if err != nil {
		return float64(f)
	}
	return parsed
}

func exploitPredictionFromGen(e *gen.ExploitPrediction) *ExploitPrediction {
	if e == nil {
		return nil
	}
	return &ExploitPrediction{
		CVE:         e.Cve,
		Probability: float64FromFloat32(e.Probability),
		Percentile:  float64FromFloat32(e.Percentile),
		ScoreDate:   e.ScoreDate,
		Tier:        string(e.Tier),
	}
}

func knownExploitedFromGen(k *gen.KnownExploited) *KnownExploited {
	if k == nil {
		return nil
	}
	return &KnownExploited{
		CVE:                k.Cve,
		VulnerabilityName:  k.VulnerabilityName,
		VendorProject:      k.VendorProject,
		Product:            k.Product,
		DateAdded:          k.DateAdded,
		DueDate:            deref(k.DueDate),
		RequiredAction:     k.RequiredAction,
		KnownRansomwareUse: k.KnownRansomwareUse,
		ReferenceURLs:      k.ReferenceUrls,
	}
}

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
	EPSS               *ExploitPrediction // nil when the advisory has no scored CVE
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
	// WorstEPSS is the highest-probability EPSS reading among all of the
	// row's advisories, not only the listed ones; nil when none is scored.
	WorstEPSS *ExploitPrediction
	// KEVCount is how many of the row's advisories are on CISA's KEV list and
	// KEVRansomware whether any is linked to ransomware; nil when the
	// catalogue was unavailable or no advisory resolved to a CVE.
	KEVCount      *int
	KEVRansomware *bool
	WorstKEV      *KnownExploited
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
			WorstEPSS:     exploitPredictionFromGen(a.WorstEpss),
			KEVCount:      a.KevCount,
			KEVRansomware: a.KevRansomware,
			WorstKEV:      knownExploitedFromGen(a.WorstKev),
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
				EPSS:               exploitPredictionFromGen(item.Epss),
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
