package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Lifecycle tests for kurra_sso_binding_order and
// kurra_image_advisory_exception.

func TestAccSSOBindingOrder_lifecycle(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(order string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_sso_connection" "s" {
  organization_id    = "org_1"
  protocol           = "oidc"
  name               = "Okta"
  oidc_issuer        = "https://idp.example.com"
  oidc_client_id     = "c"
  oidc_client_secret = "s"
}

resource "kurra_sso_binding" "a" {
  organization_id = "org_1"
  connection_id   = kurra_sso_connection.s.id
  attribute       = "groups"
  value           = "a"
  tenant_id       = "tenant_1"
  role            = "reader"
}

resource "kurra_sso_binding" "b" {
  organization_id = "org_1"
  connection_id   = kurra_sso_connection.s.id
  attribute       = "groups"
  value           = "b"
  tenant_id       = "tenant_1"
  role            = "publisher"
}

resource "kurra_sso_binding_order" "t1" {
  organization_id = "org_1"
  connection_id   = kurra_sso_connection.s.id
  tenant_id       = "tenant_1"
  binding_ids     = %s
}
`, order)
	}
	const addr = "kurra_sso_binding_order.t1"
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg(`[kurra_sso_binding.b.id, kurra_sso_binding.a.id]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(addr, "binding_ids.0", "kurra_sso_binding.b", "id"),
					resource.TestCheckResourceAttrPair(addr, "binding_ids.1", "kurra_sso_binding.a", "id"),
					resource.TestCheckResourceAttr(addr, "id", "org_1/sso_1/tenant_1"),
				),
			},
			{Config: cfg(`[kurra_sso_binding.b.id, kurra_sso_binding.a.id]`), PlanOnly: true},
			{
				Config: cfg(`[kurra_sso_binding.a.id, kurra_sso_binding.b.id]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(addr, "binding_ids.0", "kurra_sso_binding.a", "id"),
					func(*terraform.State) error {
						f.mu.Lock()
						defer f.mu.Unlock()
						for _, b := range f.coll["ssorules"] {
							if want := map[string]int{"a": 1, "b": 2}[b["value"].(string)]; b["position"] != want {
								return fmt.Errorf("binding %v at position %v, want %d", b["value"], b["position"], want)
							}
						}
						return nil
					},
				),
			},
			{
				// kurra refuses an order that leaves a binding out.
				Config:      cfg(`[kurra_sso_binding.a.id]`),
				ExpectError: regexpMust(`(?s)422.*binding_ids|binding_ids.*422|list each explicit binding`),
			},
			{
				ResourceName:      addr,
				ImportState:       true,
				ImportStateId:     "org_1/sso_1/tenant_1",
				ImportStateVerify: true,
				Config:            cfg(`[kurra_sso_binding.a.id, kurra_sso_binding.b.id]`),
			},
		},
		CheckDestroy: noneLeft(f, "ssorules"),
	})
}

func TestAccImageAdvisoryException_lifecycle(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(reason, expires string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_image_advisory_exception" "e" {
  tenant_id        = "tenant_1"
  vulnerability_id = "CVE-2026-0001"
  component        = "pkg:deb/debian/openssl"
  reason           = %q
  expires_at       = %q
}
`, reason, expires)
	}
	const addr = "kurra_image_advisory_exception.e"
	creates := func() int {
		return len(f.requestsMatching("POST /api/v1/tenants/tenant_1/image-advisories/exceptions"))
	}
	// kurra answers in UTC; the configured offset form must not drift.
	const expires = "2027-01-01T12:00:00+12:00"
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      cfg("accepted", "next tuesday"),
				ExpectError: regexpMust(`RFC 3339`),
			},
			{
				Config: cfg("not reachable: openssl is not linked", expires),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "expires_at", expires),
					resource.TestCheckResourceAttr(addr, "digest", ""),
					resource.TestCheckResourceAttr(addr, "created_by", "user_1"),
					func(*terraform.State) error {
						f.mu.Lock()
						defer f.mu.Unlock()
						for _, m := range f.coll["imgexc"] {
							if m["expires_at"] != "2027-01-01T00:00:00Z" {
								return fmt.Errorf("kurra holds expires_at %v", m["expires_at"])
							}
						}
						return nil
					},
				),
			},
			{Config: cfg("not reachable: openssl is not linked", expires), PlanOnly: true},
			{
				// No update on kurra: a new reason replaces the exception.
				Config: cfg("accepted until the base image moves", expires),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "reason", "accepted until the base image moves"),
					func(*terraform.State) error {
						if n := creates(); n != 2 {
							return fmt.Errorf("%d creates, want 2", n)
						}
						if n := f.count(f.coll["imgexc"]); n != 1 {
							return fmt.Errorf("%d exceptions on kurra, want 1", n)
						}
						return nil
					},
				),
			},
			{
				ResourceName:      addr,
				ImportState:       true,
				ImportStateIdFunc: importIDFrom(addr, "tenant_id", "id"),
				ImportStateVerify: true,
				// Imported, it reads kurra's UTC form of the same instant.
				ImportStateVerifyIgnore: []string{"expires_at"},
			},
		},
		CheckDestroy: noneLeft(f, "imgexc"),
	})
}
