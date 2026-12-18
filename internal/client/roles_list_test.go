package client

import (
	"net/http"
	"reflect"
	"testing"
)

func TestListOrgRoles_MapsEveryField(t *testing.T) {
	var path string
	c := serveJSON(t, `{"data":[
		{"role":"owner","permissions":["organizations:read","organizations:write"],"licensed":true},
		{"role":"auditor","permissions":["organizations:read"],"licensed":false}
	]}`, func(r *http.Request) { path = r.URL.Path })

	got, err := c.ListOrgRoles(t.Context(), "org_1")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/api/v1/organizations/org_1/roles" {
		t.Errorf("path = %q", path)
	}
	want := []OrgRoleDefinition{
		{Role: "owner", Permissions: []string{"organizations:read", "organizations:write"}, Licensed: true},
		{Role: "auditor", Permissions: []string{"organizations:read"}, Licensed: false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestListOrgTenantRoles_MapsEveryField(t *testing.T) {
	var path string
	c := serveJSON(t, `{"data":[
		{"id":"r1","name":"admin","is_system":true,"permissions":["*"],"member_count":2,"token_count":1,"created_at":"c","updated_at":"u"},
		{"id":"r2","name":"publisher","description":"CI publish","is_system":false,"permissions":["npm:push"],"tenant_id":"ten_1",
		 "member_count":0,"token_count":3,"created_at":"c2","updated_at":"u2"}
	]}`, func(r *http.Request) { path = r.URL.Path })

	got, err := c.ListOrgTenantRoles(t.Context(), "org_1", "ten_1")
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if path != "/api/v1/organizations/org_1/tenants/ten_1/roles" {
		t.Errorf("path = %q", path)
	}
	want := Role{
		ID: "r2", TenantID: "ten_1", Name: "publisher", Description: "CI publish", IsSystem: false,
		Permissions: []string{"npm:push"}, CreatedAt: "c2", UpdatedAt: "u2", MemberCount: 0, TokenCount: 3,
	}
	if !reflect.DeepEqual(got[1], want) {
		t.Errorf("role 1 = %+v\nwant %+v", got[1], want)
	}
	// A system role belongs to no tenant.
	if !got[0].IsSystem || got[0].TenantID != "" || got[0].MemberCount != 2 || got[0].TokenCount != 1 {
		t.Errorf("role 0 = %+v", got[0])
	}
}
