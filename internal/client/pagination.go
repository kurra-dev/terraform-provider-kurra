package client

import "github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"

// PageMeta mirrors kurra's collection envelope pagination info
// (contributing/api.md's {"data":[...],"meta":{"has_more","next_cursor"}}),
// shared by every list-returning data-source wrapper in this package
// (artifacts, audit events, security advisories, OCI image tags).
type PageMeta struct {
	HasMore    bool
	NextCursor string

	// Total is only populated by endpoints whose meta carries a row
	// count independent of the cursor (currently just security
	// advisories); nil elsewhere, and also nil there when the server
	// omitted it (a decision-filtered scan beyond its row cap).
	Total *int
}

func pageMetaFromGen(m *gen.PaginationMeta) PageMeta {
	if m == nil {
		return PageMeta{}
	}
	return PageMeta{HasMore: m.HasMore, NextCursor: deref(m.NextCursor)}
}

func pageMetaFromSecurityAdvisoryMeta(m *gen.SecurityAdvisoryMeta) PageMeta {
	if m == nil {
		return PageMeta{}
	}
	return PageMeta{HasMore: m.HasMore, NextCursor: deref(m.NextCursor), Total: m.Total}
}
