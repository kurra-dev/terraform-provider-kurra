package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Lifecycle tests for kurra_sso_org_role_rules, kurra_org_roles and
// kurra_tenant_roles. Each reads one populated and one empty list, which must
// render as length 0.

func TestAccDataSources_SSOOrgRoleRules(t *testing.T) {
	_, srvURL := newCannedKurra(t, map[string]any{
		"/api/v1/organizations/org_1/sso-connections/conn_1/org-role-rules": map[string]any{"data": []map[string]any{
			{"attribute": "groups", "value": "kurra-admins", "org_role": "owner"},
			{"attribute": "groups", "value": "kurra-readers", "org_role": "viewer"},
		}},
		// A connection not managed by a config file answers an empty list.
		"/api/v1/organizations/org_1/sso-connections/conn_2/org-role-rules": map[string]any{"data": []map[string]any{}},
	})
	rules := "data.kurra_sso_org_role_rules.config"
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(srvURL) + `
data "kurra_sso_org_role_rules" "config" {
  organization_id = "org_1"
  connection_id   = "conn_1"
}
data "kurra_sso_org_role_rules" "api" {
  organization_id = "org_1"
  connection_id   = "conn_2"
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(rules, "id", "org_1/conn_1"),
				resource.TestCheckResourceAttr(rules, "rules.#", "2"),
				resource.TestCheckResourceAttr(rules, "rules.0.attribute", "groups"),
				resource.TestCheckResourceAttr(rules, "rules.0.value", "kurra-admins"),
				resource.TestCheckResourceAttr(rules, "rules.0.org_role", "owner"),
				resource.TestCheckResourceAttr(rules, "rules.1.org_role", "viewer"),
				resource.TestCheckResourceAttr("data.kurra_sso_org_role_rules.api", "rules.#", "0"),
			),
		}},
	})
}

func TestAccDataSources_OrgRoles(t *testing.T) {
	_, srvURL := newCannedKurra(t, map[string]any{
		"/api/v1/organizations/org_1/roles": map[string]any{"data": []map[string]any{
			{"role": "owner", "permissions": []string{"organizations:read", "organizations:write"}, "licensed": true},
			{"role": "auditor", "permissions": []string{}, "licensed": false},
		}},
		"/api/v1/organizations/org_2/roles": map[string]any{"data": []map[string]any{}},
	})
	roles := "data.kurra_org_roles.this"
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(srvURL) + `
data "kurra_org_roles" "this" { organization_id = "org_1" }
data "kurra_org_roles" "empty" { organization_id = "org_2" }
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(roles, "id", "org_1"),
				resource.TestCheckResourceAttr(roles, "roles.#", "2"),
				resource.TestCheckResourceAttr(roles, "roles.0.name", "owner"),
				resource.TestCheckResourceAttr(roles, "roles.0.licensed", "true"),
				resource.TestCheckResourceAttr(roles, "roles.0.permissions.#", "2"),
				resource.TestCheckResourceAttr(roles, "roles.0.permissions.1", "organizations:write"),
				resource.TestCheckResourceAttr(roles, "roles.1.name", "auditor"),
				resource.TestCheckResourceAttr(roles, "roles.1.licensed", "false"),
				resource.TestCheckResourceAttr(roles, "roles.1.permissions.#", "0"),
				resource.TestCheckResourceAttr("data.kurra_org_roles.empty", "roles.#", "0"),
			),
		}},
	})
}

func TestAccDataSources_TenantRoles(t *testing.T) {
	_, srvURL := newCannedKurra(t, map[string]any{
		"/api/v1/organizations/org_1/tenants/tenant_1/roles": map[string]any{"data": []map[string]any{
			{
				"id": "role_admin", "name": "admin", "is_system": true, "permissions": []string{"registries:read", "npm:push"},
				"member_count": 2, "token_count": 1, "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
			},
			{
				"id": "role_pub", "name": "publisher", "description": "CI publish", "is_system": false,
				"permissions": []string{"npm:push"}, "tenant_id": "tenant_1", "member_count": 0, "token_count": 3,
				"created_at": "2026-02-01T00:00:00Z", "updated_at": "2026-03-01T00:00:00Z",
			},
		}},
		"/api/v1/organizations/org_1/tenants/tenant_2/roles": map[string]any{"data": []map[string]any{}},
	})
	roles := "data.kurra_tenant_roles.staging"
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fakeProviderConfig(srvURL) + `
data "kurra_tenant_roles" "staging" {
  organization_id = "org_1"
  tenant_id       = "tenant_1"
}
data "kurra_tenant_roles" "empty" {
  organization_id = "org_1"
  tenant_id       = "tenant_2"
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(roles, "id", "org_1/tenant_1"),
				resource.TestCheckResourceAttr(roles, "roles.#", "2"),
				resource.TestCheckResourceAttr(roles, "roles.0.id", "role_admin"),
				resource.TestCheckResourceAttr(roles, "roles.0.is_system", "true"),
				resource.TestCheckResourceAttr(roles, "roles.0.tenant_id", ""),
				resource.TestCheckResourceAttr(roles, "roles.0.description", ""),
				resource.TestCheckResourceAttr(roles, "roles.0.member_count", "2"),
				resource.TestCheckResourceAttr(roles, "roles.0.permissions.#", "2"),
				resource.TestCheckResourceAttr(roles, "roles.1.id", "role_pub"),
				resource.TestCheckResourceAttr(roles, "roles.1.name", "publisher"),
				resource.TestCheckResourceAttr(roles, "roles.1.description", "CI publish"),
				resource.TestCheckResourceAttr(roles, "roles.1.is_system", "false"),
				resource.TestCheckResourceAttr(roles, "roles.1.permissions.0", "npm:push"),
				resource.TestCheckResourceAttr(roles, "roles.1.tenant_id", "tenant_1"),
				resource.TestCheckResourceAttr(roles, "roles.1.member_count", "0"),
				resource.TestCheckResourceAttr(roles, "roles.1.token_count", "3"),
				resource.TestCheckResourceAttr(roles, "roles.1.created_at", "2026-02-01T00:00:00Z"),
				resource.TestCheckResourceAttr(roles, "roles.1.updated_at", "2026-03-01T00:00:00Z"),
				resource.TestCheckResourceAttr("data.kurra_tenant_roles.empty", "roles.#", "0"),
			),
		}},
	})
}
