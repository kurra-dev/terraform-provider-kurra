package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// ImageAdvisorySummary counts an image advisory evaluation's findings.
type ImageAdvisorySummary struct {
	Vulnerabilities int
	// Fixable are the vulnerabilities with a fixed release newer than what
	// the image has, for at least one package they affect.
	Fixable int
	// Undecided counts records that named a package but whose versions could
	// not be compared with it.
	Undecided int
	// Components are the packages that can be evaluated; Awaiting those
	// whose advisory data has not finished syncing.
	Components int
	Awaiting   int
	BySeverity map[string]int
	// Unevaluated counts the packages that cannot be evaluated, by reason.
	Unevaluated map[string]int
}

// ImageAdvisoryPackage is one of the image's packages a vulnerability
// affects.
type ImageAdvisoryPackage struct {
	Purl string
	// FixedIn is the fixed release newer than the package's, empty when no
	// advisory gives one.
	FixedIn string
	// Layer is the digest of the image layer the package is in, when known.
	Layer string
}

// ImageAdvisoryVulnerability is one vulnerability found in an image, counted
// once by CVE where there is one.
type ImageAdvisoryVulnerability struct {
	ID       string
	Aliases  []string
	Severity string // the highest any advisory gives
	Summary  string
	Fixable  bool
	// Blocks says it refuses a pull of the image in block mode; Excepted that
	// it would, but exceptions cover every package with a fix.
	Blocks   bool
	Excepted bool
	Packages []ImageAdvisoryPackage
}

// ImageAdvisoryUnevaluated groups the packages that cannot be evaluated by
// reason Code (no_advisory_source, unmatchable, ...); Detail says what it is
// about.
type ImageAdvisoryUnevaluated struct {
	Code   string
	Detail string
	Purls  []string
}

// ImageAdvisoryReport is the advisory evaluation of one mirrored image
// (GET /tenants/{tenant_id}/image-advisories). State not_evaluated means
// nothing is known yet, never that the image is clean.
type ImageAdvisoryReport struct {
	State       string // not_evaluated, pending, evaluated or stale
	Reason      string // why not_evaluated or pending
	Mode        string // the tenant's advisory_image_mode: off, report or block
	Floor       string // the severity at or above which a fixable vulnerability blocks
	EvaluatedAt string
	Awaiting    []string
	// Summary is nil when the server sent none.
	Summary         *ImageAdvisorySummary
	Vulnerabilities []ImageAdvisoryVulnerability
	Unevaluated     []ImageAdvisoryUnevaluated
}

// GetImageAdvisories returns the advisory evaluation of the image name at
// digest in tenantID.
func (c *Client) GetImageAdvisories(ctx context.Context, tenantID, name, digest string) (*ImageAdvisoryReport, error) {
	resp, err := c.gen.GetApiV1TenantsTenantIdImageAdvisoriesWithResponse(ctx, tenantID, &gen.GetApiV1TenantsTenantIdImageAdvisoriesParams{
		Name:   name,
		Digest: digest,
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	r := resp.JSON200
	out := &ImageAdvisoryReport{
		State:       r.State,
		Reason:      deref(r.Reason),
		Mode:        r.Mode,
		Floor:       r.Floor,
		EvaluatedAt: deref(r.EvaluatedAt),
		Awaiting:    r.Awaiting,
	}
	if s := r.Summary; s != nil {
		out.Summary = &ImageAdvisorySummary{
			Vulnerabilities: s.Vulnerabilities,
			Fixable:         s.Fixable,
			Undecided:       s.Undecided,
			Components:      s.Components,
			Awaiting:        s.Awaiting,
			BySeverity:      s.BySeverity,
			Unevaluated:     s.Unevaluated,
		}
	}
	for _, v := range r.Vulnerabilities {
		vuln := ImageAdvisoryVulnerability{
			ID:       v.Id,
			Aliases:  v.Aliases,
			Severity: v.Severity,
			Summary:  v.Summary,
			Fixable:  v.Fixable,
			Blocks:   v.Blocks,
			Excepted: v.Excepted,
		}
		for _, p := range v.Packages {
			vuln.Packages = append(vuln.Packages, ImageAdvisoryPackage{
				Purl:    p.Purl,
				FixedIn: deref(p.FixedIn),
				Layer:   deref(p.Layer),
			})
		}
		out.Vulnerabilities = append(out.Vulnerabilities, vuln)
	}
	for _, u := range r.Unevaluated {
		out.Unevaluated = append(out.Unevaluated, ImageAdvisoryUnevaluated{
			Code:   u.Code,
			Detail: deref(u.Detail),
			Purls:  u.Purls,
		})
	}
	return out, nil
}
