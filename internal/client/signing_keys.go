package client

import (
	"context"
	"net/http"
)

// TenantSigningKeyRegistry is one registry a tenant signing key is
// registered on.
type TenantSigningKeyRegistry struct {
	RegistryID string
	// KeyID is the id of the key's row on this registry, the one to revoke
	// there.
	KeyID       string
	Slug        string
	DisplayName string
	Label       string
	Ecosystem   string
	Kind        string
	AddedAt     string
	// RevokedAt is set when the key was revoked on this registry only; nil
	// when it is not revoked.
	RevokedAt *string
}

// TenantSigningKey is one public key (a key type and fingerprint) with every
// active registry of the tenant it is registered on.
type TenantSigningKey struct {
	KeyID       string
	KeyType     string
	Algorithm   string
	Bits        int
	Fingerprint string
	// ExpiresAt is when the key itself expires; nil when it does not.
	ExpiresAt *string
	// Registries lists where the key is registered, revoked rows included,
	// ordered by registry name.
	Registries []TenantSigningKeyRegistry
}

// ListSigningKeys returns the signing keys registered on tenantID's
// registries, each key once. The list is unpaged.
func (c *Client) ListSigningKeys(ctx context.Context, tenantID string) ([]TenantSigningKey, error) {
	resp, err := c.gen.GetApiV1TenantsTenantIdSigningKeysWithResponse(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, parseError(resp.StatusCode(), resp.Body)
	}
	var out []TenantSigningKey
	for _, k := range deref(resp.JSON200.Data) {
		key := TenantSigningKey{
			KeyID:       k.KeyId,
			KeyType:     k.KeyType,
			Algorithm:   k.Algorithm,
			Bits:        k.Bits,
			Fingerprint: k.Fingerprint,
			ExpiresAt:   k.ExpiresAtKey,
		}
		for _, r := range k.Registries {
			key.Registries = append(key.Registries, TenantSigningKeyRegistry{
				RegistryID:  r.RegistryId,
				KeyID:       r.KeyId,
				Slug:        r.Slug,
				DisplayName: r.DisplayName,
				Label:       r.Label,
				Ecosystem:   r.Ecosystem,
				Kind:        string(r.Kind),
				AddedAt:     r.AddedAt,
				RevokedAt:   r.RevokedAt,
			})
		}
		out = append(out, key)
	}
	return out, nil
}
