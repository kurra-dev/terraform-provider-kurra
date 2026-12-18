package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

// TestSchemas_Valid runs the framework's own implementation checks on every
// schema (attribute names, defaults vs. Computed, plan-modifier types, ...)
// and pins that type names are unique. It needs no network or terraform
// binary.
func TestSchemas_Valid(t *testing.T) {
	ctx := context.Background()
	p := New("test")()

	var pm provider.MetadataResponse
	p.Metadata(ctx, provider.MetadataRequest{}, &pm)

	var ps provider.SchemaResponse
	p.Schema(ctx, provider.SchemaRequest{}, &ps)
	if diags := ps.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Errorf("provider schema: %v", diags)
	}

	seen := map[string]bool{}
	for _, newResource := range p.Resources(ctx) {
		r := newResource()
		var m resource.MetadataResponse
		r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: pm.TypeName}, &m)
		if seen[m.TypeName] {
			t.Errorf("duplicate type name %s", m.TypeName)
		}
		seen[m.TypeName] = true

		var s resource.SchemaResponse
		r.Schema(ctx, resource.SchemaRequest{}, &s)
		if diags := s.Schema.ValidateImplementation(ctx); diags.HasError() {
			t.Errorf("%s schema: %v", m.TypeName, diags)
		}
		if _, ok := r.(resource.ResourceWithConfigure); !ok {
			t.Errorf("%s does not implement Configure", m.TypeName)
		}
	}

	for _, newDS := range p.DataSources(ctx) {
		d := newDS()
		var m datasource.MetadataResponse
		d.Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: pm.TypeName}, &m)
		if seen[m.TypeName] {
			t.Errorf("duplicate type name %s", m.TypeName)
		}
		seen[m.TypeName] = true

		var s datasource.SchemaResponse
		d.Schema(ctx, datasource.SchemaRequest{}, &s)
		if diags := s.Schema.ValidateImplementation(ctx); diags.HasError() {
			t.Errorf("%s schema: %v", m.TypeName, diags)
		}
	}

	for _, want := range []string{"kurra_service_principal", "kurra_service_principal_token", "kurra_token", "kurra_workload_identity_trust_policy",
		"kurra_sso_binding", "kurra_sso_binding_order", "kurra_image_advisory_exception",
		"kurra_sso_org_role_rules", "kurra_org_roles", "kurra_tenant_roles",
		"kurra_image_advisories", "kurra_oci_build_info", "kurra_signing_keys"} {
		if !seen[want] {
			t.Errorf("%s is not registered", want)
		}
	}
	for _, want := range []string{"kurra_blocked_artifacts", "kurra_delivery_capabilities", "kurra_workload_identity_providers"} {
		if !seen[want] {
			t.Errorf("%s is not registered", want)
		}
	}
	for _, gone := range []string{"kurra_registry_token_scope", "kurra_storage", "kurra_sso_mapping_rule",
		"kurra_sso_pending_links", "kurra_sso_unclaimed_accounts"} {
		if seen[gone] {
			t.Errorf("%s should have been removed", gone)
		}
	}
}
