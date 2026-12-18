package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// kurra_upstream_credential's upstream_rate_limit: set with a defaulted
// burst, changed in place, and removed (an explicit null to kurra).
func TestAccUpstreamCredential_rateLimit(t *testing.T) {
	f, url := newFakeKurra(t)
	cfg := func(limit string) string {
		return fakeProviderConfig(url) + fmt.Sprintf(`
resource "kurra_upstream_credential" "c" {
  tenant_id = "tenant_1"
  name      = "hub"
  scheme    = "bearer"
  secret    = "s"

  allowed_upstreams = ["https://registry-1.docker.io/"]
  %s
}
`, limit)
	}
	const addr = "kurra_upstream_credential.c"
	onKurra := func(want bool) resource.TestCheckFunc {
		return func(*terraform.State) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			for _, m := range f.coll["creds"] {
				if _, has := m["upstream_rate_limit"]; has != want {
					return fmt.Errorf("kurra holds rate limit = %v, want present = %v", m["upstream_rate_limit"], want)
				}
			}
			return nil
		}
	}
	creates := func() int { return len(f.requestsMatching("POST /api/v1/tenants/tenant_1/upstream-credentials")) }
	slow := `upstream_rate_limit = { requests_per_second = 0.5 }`
	fast := `upstream_rate_limit = {
    requests_per_second = 5
    burst               = 10
  }`
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg(slow),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "upstream_rate_limit.requests_per_second", "0.5"),
					resource.TestCheckResourceAttr(addr, "upstream_rate_limit.burst", "1"), // kurra's default: rounded up
					onKurra(true),
				),
			},
			{Config: cfg(slow), PlanOnly: true},
			{
				Config: cfg(fast),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "upstream_rate_limit.requests_per_second", "5"),
					resource.TestCheckResourceAttr(addr, "upstream_rate_limit.burst", "10"),
					func(*terraform.State) error {
						if n := creates(); n != 1 {
							return fmt.Errorf("a rate limit change recreated the credential: %d creates", n)
						}
						return nil
					},
				),
			},
			{Config: cfg(fast), PlanOnly: true},
			{
				// Removing the block removes the cap on kurra.
				Config: cfg(""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr(addr, "upstream_rate_limit.requests_per_second"),
					onKurra(false),
				),
			},
			{Config: cfg(""), PlanOnly: true},
			{
				Config: cfg(fast),
				Check:  onKurra(true),
			},
			{
				ResourceName:            addr,
				ImportState:             true,
				ImportStateIdFunc:       importIDFrom(addr, "tenant_id", "id"),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"secret", "secret_version"},
			},
		},
		CheckDestroy: noneLeft(f, "creds"),
	})
}
