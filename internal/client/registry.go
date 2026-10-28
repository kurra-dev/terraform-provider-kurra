package client

import (
	"context"
	"net/http"

	"github.com/kurra-dev/terraform-provider-kurra/internal/client/gen"
)

// Registry mirrors kurra's registries.Registry wire type: one named
// package registry of a tenant, either a mirror of an upstream or a hosted
// origin. It replaces the per-ecosystem upstream stores (docker/helm
// upstreams, apt/composer/rpm upstreams, hosted Helm registries) kurra
// used to expose. Ecosystem, Kind, Slug, Addressing and Hostname never
// change after creation.
type Registry struct {
	ID                    string
	TenantID              string
	Ecosystem             string
	Kind                  string
	Slug                  string
	DisplayName           string
	Addressing            string
	Hostname              string   // the primary host; empty for path-addressed registries
	Hostnames             []string // every host, the primary first
	State                 string
	UpstreamURL           string
	UpstreamCredentialID  string
	StrictMode            *bool // hosted only; nil for mirrors
	RetentionDays         int
	Settings              map[string]any
	Warnings              []string
	CredentialRecommended bool
	CreatedAt             string
	UpdatedAt             string
}

// CreateRegistryInput is CreateRegistry's input. Zero values for the
// optional fields are omitted so kurra's own defaults apply.
type CreateRegistryInput struct {
	Ecosystem            string
	Kind                 string
	Slug                 string // may be empty when Hostname is given: kurra derives it
	Hostname             string // docker, terraform and OCI helm only; becomes the primary host
	DisplayName          string
	UpstreamURL          string
	UpstreamCredentialID string
	RetentionDays        int
	Settings             map[string]any
	StrictMode           *bool // hosted only; nil leaves kurra's default (true)
}

// UpdateRegistryInput is UpdateRegistry's input (PATCH). A nil pointer
// leaves that field unchanged; UpstreamCredentialID's empty string is a
// real value that detaches the credential. Settings replaces the whole
// settings object when non-nil.
type UpdateRegistryInput struct {
	DisplayName          *string
	UpstreamURL          *string
	UpstreamCredentialID *string
	StrictMode           *bool
	RetentionDays        *int
	Settings             map[string]any
}

func (c *Client) CreateRegistry(ctx context.Context, tenantID string, in CreateRegistryInput) (*Registry, error) {
	req := gen.CreateRegistryRequest{
		Ecosystem:            in.Ecosystem,
		Kind:                 in.Kind,
		Slug:                 in.Slug,
		Hostname:             optString(in.Hostname),
		DisplayName:          optString(in.DisplayName),
		UpstreamUrl:          optString(in.UpstreamURL),
		UpstreamCredentialId: optString(in.UpstreamCredentialID),
		StrictMode:           in.StrictMode,
	}
	if in.RetentionDays != 0 {
		req.RetentionDays = ptr(in.RetentionDays)
	}
	if len(in.Settings) > 0 {
		req.Settings = &in.Settings
	}
	resp, err := c.gen.PostApiV1TenantsTenantIdRegistriesWithResponse(ctx, tenantID, req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusCreated || resp.JSON201 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return registryFromGen(resp.JSON201), nil
}

func (c *Client) GetRegistry(ctx context.Context, tenantID, registryID string) (*Registry, error) {
	resp, err := c.gen.GetApiV1TenantsTenantIdRegistriesRegistryIdWithResponse(ctx, tenantID, registryID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return registryFromGen(resp.JSON200), nil
}

func (c *Client) UpdateRegistry(ctx context.Context, tenantID, registryID string, in UpdateRegistryInput) (*Registry, error) {
	req := gen.UpdateRegistryRequest{
		DisplayName:          in.DisplayName,
		UpstreamUrl:          in.UpstreamURL,
		UpstreamCredentialId: in.UpstreamCredentialID,
		StrictMode:           in.StrictMode,
		RetentionDays:        in.RetentionDays,
	}
	if in.Settings != nil {
		req.Settings = &in.Settings
	}
	resp, err := c.gen.PatchApiV1TenantsTenantIdRegistriesRegistryIdWithResponse(ctx, tenantID, registryID, req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return registryFromGen(resp.JSON200), nil
}

// SetRegistryPrimaryHostname makes hostname the primary host of a docker,
// terraform or OCI helm registry, adding it first when the registry does not
// hold it; the previous primary keeps serving. kurra requires hostname to be
// the only field of the request and confirm_hostname_change to repeat it.
func (c *Client) SetRegistryPrimaryHostname(ctx context.Context, tenantID, registryID, hostname string) (*Registry, error) {
	resp, err := c.gen.PatchApiV1TenantsTenantIdRegistriesRegistryIdWithResponse(ctx, tenantID, registryID, gen.UpdateRegistryRequest{
		Hostname:              &hostname,
		ConfirmHostnameChange: &hostname,
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	return registryFromGen(resp.JSON200), nil
}

// DeleteRegistry removes (soft-deletes) registryID: it stops serving, stays
// restorable for its retention period, and its slug is never reused.
func (c *Client) DeleteRegistry(ctx context.Context, tenantID, registryID string) error {
	resp, err := c.gen.DeleteApiV1TenantsTenantIdRegistriesRegistryIdWithResponse(ctx, tenantID, registryID)
	if err != nil {
		return err
	}
	if resp.StatusCode() != http.StatusNoContent {
		return parseError(resp.StatusCode(), resp.Body)
	}
	return nil
}

func registryFromGen(r *gen.Registry) *Registry {
	out := &Registry{
		ID:                    r.Id,
		TenantID:              r.TenantId,
		Ecosystem:             r.Ecosystem,
		Kind:                  string(r.Kind),
		Slug:                  r.Slug,
		DisplayName:           r.DisplayName,
		Addressing:            string(r.Addressing),
		Hostname:              deref(r.Hostname),
		State:                 string(r.State),
		UpstreamURL:           deref(r.UpstreamUrl),
		UpstreamCredentialID:  deref(r.UpstreamCredentialId),
		StrictMode:            r.StrictMode,
		RetentionDays:         r.RetentionDays,
		Settings:              r.Settings,
		CredentialRecommended: deref(r.CredentialRecommended),
		CreatedAt:             r.CreatedAt,
		UpdatedAt:             r.UpdatedAt,
	}
	if r.Warnings != nil {
		out.Warnings = *r.Warnings
	}
	if r.Hostnames != nil {
		for _, h := range *r.Hostnames {
			out.Hostnames = append(out.Hostnames, h.Hostname)
		}
	}
	return out
}
