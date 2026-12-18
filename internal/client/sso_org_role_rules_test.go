package client

import (
	"net/http"
	"reflect"
	"testing"
)

func TestListSSOOrgRoleRules_MapsEveryFieldAndEmpty(t *testing.T) {
	var path string
	c := serveJSON(t, `{"data":[{"attribute":"groups","value":"kurra-admins","org_role":"owner"}]}`, func(r *http.Request) { path = r.URL.Path })

	got, err := c.ListSSOOrgRoleRules(t.Context(), "org_1", "c1")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/api/v1/organizations/org_1/sso-connections/c1/org-role-rules" {
		t.Errorf("path = %q", path)
	}
	if !reflect.DeepEqual(got, []SSOOrgRoleRule{{Attribute: "groups", Value: "kurra-admins", OrgRole: "owner"}}) {
		t.Errorf("got %+v", got)
	}

	// A connection not managed by a config file answers an empty list.
	empty := serveJSON(t, `{"data":[]}`, nil)
	got, err = empty.ListSSOOrgRoleRules(t.Context(), "org_1", "c2")
	if err != nil || len(got) != 0 {
		t.Errorf("empty = %+v, %v", got, err)
	}
}
