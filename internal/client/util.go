package client

// deref returns the zero value for a nil pointer: every generated model
// field is optional-pointer (oapi-codegen's default for OpenAPI
// properties without an explicit "required" list entry), even though
// kurra's actual Go types return these unconditionally; this package
// treats an absent field the same as an empty one throughout.
func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

// ptr is deref's inverse, for building generated *Params structs (every
// query parameter field is an optional pointer) from a plain Go value.
func ptr[T any](v T) *T {
	return &v
}

// optString returns nil for "" so an unset optional request field is
// omitted from the JSON body (server default applies) rather than sent
// as an explicit empty string.
func optString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
