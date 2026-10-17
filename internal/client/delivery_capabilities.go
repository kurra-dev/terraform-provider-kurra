package client

import (
	"context"
	"net/http"
)

// DeliveryCapability says, for one kind of registry, whether it can use
// delivery_mode "redirect" (a GET for a large artifact answers 307 to a
// short-lived presigned URL on the tenant's storage) and what that covers.
type DeliveryCapability struct {
	Ecosystem  string
	Kind       string // mirror or hosted
	Addressing string // path or hostname (helm has both a classic and an OCI form)
	// Redirect reports whether redirect is possible at all. False means the
	// registry is proxy-only, for the reason in ProxyOnlyReason.
	Redirect        bool
	ProxyOnlyReason string
	// RedirectableRoutes are the routes that redirect in redirect mode;
	// AlwaysProxied are those that never do.
	RedirectableRoutes []string
	AlwaysProxied      []string
	// Warnings are what an admin should know before choosing redirect.
	Warnings []string
}

// ListDeliveryCapabilities returns the capability of every ecosystem, kind and
// addressing combination. It is static for a given server, readable by any
// authenticated principal, and unpaged.
func (c *Client) ListDeliveryCapabilities(ctx context.Context) ([]DeliveryCapability, error) {
	resp, err := c.gen.GetApiV1DeliveryCapabilitiesWithResponse(ctx)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	var out []DeliveryCapability
	for _, e := range resp.JSON200.Data {
		out = append(out, DeliveryCapability{
			Ecosystem:          e.Ecosystem,
			Kind:               string(e.Kind),
			Addressing:         string(e.Addressing),
			Redirect:           e.Capability.Redirect,
			ProxyOnlyReason:    deref(e.Capability.ProxyOnlyReason),
			RedirectableRoutes: deref(e.Capability.RedirectableRoutes),
			AlwaysProxied:      deref(e.Capability.AlwaysProxied),
			Warnings:           deref(e.Capability.Warnings),
		})
	}
	return out, nil
}
