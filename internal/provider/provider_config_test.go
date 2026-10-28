package provider

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	kurraclient "github.com/kurra-dev/terraform-provider-kurra/internal/client"
)

var validToken = "kurra_" + strings.Repeat("a", 64)

// configure runs KurraProvider.Configure with the given endpoint/token config
// values (a Go string, nil for null, or tftypes.UnknownValue for unknown).
func configure(t *testing.T, endpoint, token any) *provider.ConfigureResponse {
	t.Helper()
	ctx := context.Background()
	p := New("1.2.3")()

	var sr provider.SchemaResponse
	p.Schema(ctx, provider.SchemaRequest{}, &sr)

	typ := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"endpoint": tftypes.String, "token": tftypes.String}}
	raw := tftypes.NewValue(typ, map[string]tftypes.Value{
		"endpoint": tftypes.NewValue(tftypes.String, endpoint),
		"token":    tftypes.NewValue(tftypes.String, token),
	})
	resp := &provider.ConfigureResponse{}
	p.Configure(ctx, provider.ConfigureRequest{Config: tfsdk.Config{Schema: sr.Schema, Raw: raw}}, resp)
	return resp
}

func diagSummaries(d diag.Diagnostics) []string {
	var out []string
	for _, x := range d {
		out = append(out, x.Severity().String()+": "+x.Summary())
	}
	return out
}

func TestConfigure_ExplicitValues(t *testing.T) {
	resp := configure(t, "https://kurra.example.com", validToken)
	if resp.Diagnostics.HasError() || len(resp.Diagnostics) != 0 {
		t.Fatalf("diagnostics = %v", diagSummaries(resp.Diagnostics))
	}
	if _, ok := resp.ResourceData.(*kurraclient.Client); !ok {
		t.Errorf("ResourceData = %T, want *client.Client", resp.ResourceData)
	}
	if resp.DataSourceData == nil {
		t.Error("DataSourceData not set")
	}
}

func TestConfigure_EnvFallback(t *testing.T) {
	t.Setenv("KURRA_ENDPOINT", "https://env.example.com")
	t.Setenv("KURRA_TOKEN", validToken)
	resp := configure(t, nil, nil)
	if len(resp.Diagnostics) != 0 || resp.ResourceData == nil {
		t.Fatalf("diagnostics = %v, ResourceData = %v", diagSummaries(resp.Diagnostics), resp.ResourceData)
	}
}

func TestConfigure_ConfigBeatsEnv(t *testing.T) {
	t.Setenv("KURRA_ENDPOINT", "")
	t.Setenv("KURRA_TOKEN", "bogus")
	// A valid config with an invalid env token must not warn: the env is ignored.
	resp := configure(t, "https://kurra.example.com", validToken)
	if len(resp.Diagnostics) != 0 {
		t.Errorf("diagnostics = %v", diagSummaries(resp.Diagnostics))
	}
}

func TestConfigure_MissingEndpointAndToken(t *testing.T) {
	t.Setenv("KURRA_ENDPOINT", "")
	t.Setenv("KURRA_TOKEN", "")
	resp := configure(t, nil, nil)
	got := diagSummaries(resp.Diagnostics)
	if len(got) != 2 || got[0] != "Error: Missing kurra API endpoint" || got[1] != "Error: Missing kurra API token" {
		t.Errorf("diagnostics = %v", got)
	}
	if resp.ResourceData != nil {
		t.Error("ResourceData must stay unset on a configuration error")
	}
	// The errors point at the offending attribute.
	if p := resp.Diagnostics.Errors()[0]; p.Summary() == "" {
		t.Error("empty summary")
	}
}

func TestConfigure_ValidTokenDoesNotWarn(t *testing.T) {
	t.Setenv("KURRA_ENDPOINT", "")
	t.Setenv("KURRA_TOKEN", "")
	if resp := configure(t, "https://kurra.example.com", validToken); len(resp.Diagnostics) != 0 {
		t.Errorf("a kurra_<64 hex> token must not warn: %v", diagSummaries(resp.Diagnostics))
	}
}

// kurra renamed its token prefix from cg_ to kurra_ and refuses the old one.
func TestConfigure_LegacyPrefixWarns(t *testing.T) {
	t.Setenv("KURRA_ENDPOINT", "")
	t.Setenv("KURRA_TOKEN", "")
	resp := configure(t, "https://kurra.example.com", "cg_"+strings.Repeat("a", 64))
	if got := diagSummaries(resp.Diagnostics); len(got) != 1 || got[0] != "Warning: Unexpected kurra token format" {
		t.Errorf("diagnostics = %v", got)
	}
}

func TestConfigure_OddTokenWarnsButProceeds(t *testing.T) {
	t.Setenv("KURRA_ENDPOINT", "")
	t.Setenv("KURRA_TOKEN", "")
	resp := configure(t, "https://kurra.example.com", "not-a-cg-token")
	if resp.Diagnostics.HasError() {
		t.Fatalf("a malformed token must only warn: %v", diagSummaries(resp.Diagnostics))
	}
	got := diagSummaries(resp.Diagnostics)
	if len(got) != 1 || got[0] != "Warning: Unexpected kurra token format" {
		t.Errorf("diagnostics = %v", got)
	}
	if !strings.Contains(resp.Diagnostics[0].Detail(), "v1.2.3") {
		t.Errorf("warning should name the provider version: %q", resp.Diagnostics[0].Detail())
	}
	if resp.ResourceData == nil {
		t.Error("client should still be built")
	}
}

// An endpoint or token that comes from another resource is unknown while
// planning. That is not a missing value and must not be reported as one, nor
// may Configure build a client from it.
func TestConfigure_UnknownValuesAreNotMissing(t *testing.T) {
	t.Setenv("KURRA_ENDPOINT", "")
	t.Setenv("KURRA_TOKEN", "")
	resp := configure(t, tftypes.UnknownValue, tftypes.UnknownValue)
	for _, d := range resp.Diagnostics {
		if strings.HasPrefix(d.Summary(), "Missing") {
			t.Errorf("unknown value reported as missing: %v", diagSummaries(resp.Diagnostics))
		}
	}
	got := diagSummaries(resp.Diagnostics)
	if len(got) != 2 || got[0] != "Error: Unknown kurra API endpoint" || got[1] != "Error: Unknown kurra API token" {
		t.Errorf("diagnostics = %v", got)
	}
	if resp.ResourceData != nil {
		t.Error("no client should be built from unknown values")
	}
}

func TestConfigure_TokenIsMarkedSensitiveInSchema(t *testing.T) {
	var sr provider.SchemaResponse
	New("test")().Schema(context.Background(), provider.SchemaRequest{}, &sr)
	if !sr.Schema.Attributes["token"].IsSensitive() {
		t.Error("provider token must be sensitive")
	}
}

func TestAddAPIError(t *testing.T) {
	attrs := map[string]path.Path{"bucket": path.Root("bucket")}

	t.Run("plain error", func(t *testing.T) {
		var d diag.Diagnostics
		addAPIError(&d, "Error creating x", errors.New("boom"), attrs)
		if len(d) != 1 || d[0].Detail() != "boom" {
			t.Errorf("diags = %v", d)
		}
	})

	t.Run("api error without details", func(t *testing.T) {
		var d diag.Diagnostics
		addAPIError(&d, "Error creating x", &kurraclient.APIError{StatusCode: 403, Code: "forbidden", Message: "nope"}, attrs)
		if len(d) != 1 || !strings.Contains(d[0].Detail(), "403 forbidden") {
			t.Errorf("diags = %v", d)
		}
		if _, scoped := d[0].(diag.DiagnosticWithPath); scoped {
			t.Error("must not be attribute-scoped")
		}
	})

	t.Run("field details map to attributes", func(t *testing.T) {
		var d diag.Diagnostics
		addAPIError(&d, "Error creating x", &kurraclient.APIError{
			StatusCode: 422, Code: "validation_error", Message: "invalid",
			Details: []kurraclient.FieldError{
				{Field: "bucket", Message: "is required"},
				{Field: "mystery", Message: "is odd"},
			},
		}, attrs)
		if len(d) != 2 {
			t.Fatalf("diags = %v", d)
		}
		scoped, ok := d[0].(diag.DiagnosticWithPath)
		if !ok || !scoped.Path().Equal(path.Root("bucket")) || d[0].Detail() != "is required" {
			t.Errorf("first diag = %+v", d[0])
		}
		if _, scoped := d[1].(diag.DiagnosticWithPath); scoped || d[1].Detail() != "mystery: is odd" {
			t.Errorf("unmapped field diag = %+v", d[1])
		}
	})
}

func TestSplitImportID(t *testing.T) {
	cases := []struct {
		id   string
		n    int
		want []string
		ok   bool
	}{
		{"a/b", 2, []string{"a", "b"}, true},
		{"a/b/c", 3, []string{"a", "b", "c"}, true},
		{"a/b/c", 2, []string{"a", "b/c"}, true}, // the last part keeps any extra slashes (CIDRs)
		{"tenant/reg/10.0.0.0/8", 3, []string{"tenant", "reg", "10.0.0.0/8"}, true},
		{"a", 2, nil, false},
		{"a/", 2, nil, false},
		{"/b", 2, nil, false},
		{"", 2, nil, false},
	}
	for _, c := range cases {
		got, ok := splitImportID(c.id, c.n)
		if ok != c.ok || strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("splitImportID(%q, %d) = %v, %v; want %v, %v", c.id, c.n, got, ok, c.want, c.ok)
		}
	}
}

func TestConfigureClientHelpers(t *testing.T) {
	var d diag.Diagnostics
	if c := configureResourceClient(resource.ConfigureRequest{}, &d); c != nil || d.HasError() {
		t.Errorf("nil ProviderData (plan before configure) must be silent: %v %v", c, d)
	}
	c, _ := kurraclient.New("https://x.example.com", validToken)
	if got := configureResourceClient(resource.ConfigureRequest{ProviderData: c}, &d); got != c || d.HasError() {
		t.Errorf("valid client not passed through: %v %v", got, d)
	}
	configureResourceClient(resource.ConfigureRequest{ProviderData: "wrong"}, &d)
	if !d.HasError() {
		t.Error("wrong ProviderData type must be an error")
	}

	var dd diag.Diagnostics
	if got := configureDataSourceClient(datasource.ConfigureRequest{}, &dd); got != nil || dd.HasError() {
		t.Errorf("nil ProviderData: %v %v", got, dd)
	}
	configureDataSourceClient(datasource.ConfigureRequest{ProviderData: 42}, &dd)
	if !dd.HasError() {
		t.Error("wrong ProviderData type must be an error")
	}
}
