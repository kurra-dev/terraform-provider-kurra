package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// OCIBuildAnnotations are the base image, source and revision annotations of
// a platform image, as the upstream reports them.
type OCIBuildAnnotations struct {
	BaseName   string
	BaseDigest string
	Source     string
	Revision   string
}

// OCIBuildMaterial is an image the build pulled in.
type OCIBuildMaterial struct {
	Ref      string
	Digest   string
	Platform string
	// Frontend marks the BuildKit frontend (the Dockerfile syntax) image.
	Frontend bool
}

// OCIBuildAttestation is what an image's BuildKit SLSA provenance says.
type OCIBuildAttestation struct {
	PredicateType    string
	BuilderID        string
	SourceRepository string
	SourceRef        string
	SourcePath       string
	// Dockerfile is the Dockerfile text the build embedded; empty when the
	// provenance carries none.
	Dockerfile          string
	DockerfileTruncated bool
	// SubjectMatches reports whether the provenance names this image's
	// digest as its subject.
	SubjectMatches    bool
	AttestationDigest string
	StatementDigest   string
	Materials         []OCIBuildMaterial
}

// OCIBuildInfo is one mirror's build information for a platform image
// (GET /tenants/{tenant_id}/oci-images/build-info). The upstream reports all
// of it and none of it is verified.
type OCIBuildInfo struct {
	RegistryID string
	State      string // where reading the provenance stands
	Mode       string // the mirror's build_info setting: fetch, cache or off
	Reason     string
	// ReportedBy is the upstream registry host the information came from.
	ReportedBy  string
	CheckedAt   string
	Annotations OCIBuildAnnotations
	// Attestation is nil when the image has no provenance read.
	Attestation *OCIBuildAttestation
}

// GetOCIBuildInfo returns the build information of the image name at digest
// in tenantID, one entry per mirror it was pulled through (only registryID's
// when that is not empty). It is empty, not an error, when no mirror
// recorded the image.
func (c *Client) GetOCIBuildInfo(ctx context.Context, tenantID, name, digest, registryID string) ([]OCIBuildInfo, error) {
	params := &gen.GetApiV1TenantsTenantIdOciImagesBuildInfoParams{
		Name:       name,
		Digest:     digest,
		RegistryId: optString(registryID),
	}
	resp, err := c.gen.GetApiV1TenantsTenantIdOciImagesBuildInfoWithResponse(ctx, tenantID, params)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	var out []OCIBuildInfo
	for _, b := range deref(resp.JSON200.Data) {
		info := OCIBuildInfo{
			RegistryID: b.RegistryId,
			State:      string(b.State),
			Mode:       string(b.Mode),
			Reason:     deref(b.Reason),
			ReportedBy: b.ReportedBy,
			CheckedAt:  deref(b.CheckedAt),
			Annotations: OCIBuildAnnotations{
				BaseName:   deref(b.Annotations.BaseName),
				BaseDigest: deref(b.Annotations.BaseDigest),
				Source:     deref(b.Annotations.Source),
				Revision:   deref(b.Annotations.Revision),
			},
		}
		if a := b.Attestation; a != nil {
			att := &OCIBuildAttestation{
				PredicateType:       a.PredicateType,
				BuilderID:           deref(a.BuilderId),
				SourceRepository:    deref(a.SourceRepository),
				SourceRef:           deref(a.SourceRef),
				SourcePath:          deref(a.SourcePath),
				Dockerfile:          deref(a.Dockerfile),
				DockerfileTruncated: a.DockerfileTruncated,
				SubjectMatches:      a.SubjectMatches,
				AttestationDigest:   a.AttestationDigest,
				StatementDigest:     a.StatementDigest,
			}
			for _, m := range a.Materials {
				att.Materials = append(att.Materials, OCIBuildMaterial{
					Ref:      m.Ref,
					Digest:   deref(m.Digest),
					Platform: deref(m.Platform),
					Frontend: m.Frontend,
				})
			}
			info.Attestation = att
		}
		out = append(out, info)
	}
	return out, nil
}
