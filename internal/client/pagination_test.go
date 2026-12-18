package client

import (
	"encoding/json"
	"net/http"
	"testing"
)

// kurra has no single-item GET for tenants, service principal tokens or
// trust policies, so Get* pages through the list. These pin that the loop follows
// next_cursor, finds an item on a later page, stops when has_more is false,
// and reports not-found only after the last page.

// pagedServer serves pages keyed by the request's cursor ("" for the first),
// recording every cursor it was asked for.
func pagedServer(t *testing.T, pages map[string]map[string]any) (*Client, *[]string) {
	t.Helper()
	var cursors []string
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		cur := r.URL.Query().Get("cursor")
		cursors = append(cursors, cur)
		page, ok := pages[cur]
		if !ok {
			t.Errorf("unexpected cursor %q", cur)
			w.WriteHeader(http.StatusTeapot)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(page)
	})
	return c, &cursors
}

func page(next string, ids ...string) map[string]any {
	data := []map[string]any{}
	for _, id := range ids {
		data = append(data, map[string]any{"id": id, "name": "n-" + id})
	}
	meta := map[string]any{"has_more": next != ""}
	if next != "" {
		meta["next_cursor"] = next
	}
	return map[string]any{"data": data, "meta": meta}
}

func TestGetTrustPolicy_FindsItemOnLaterPage(t *testing.T) {
	c, cursors := pagedServer(t, map[string]map[string]any{
		"":   page("c2", "pol_1", "pol_2"),
		"c2": page("c3", "pol_3"),
		"c3": page("", "pol_4"),
	})
	got, err := c.GetWorkloadIdentityTrustPolicy(t.Context(), "ten_1", "pol_3")
	if err != nil || got.ID != "pol_3" {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	if len(*cursors) != 2 || (*cursors)[1] != "c2" {
		t.Errorf("cursors requested = %v, want to stop after the page holding the item", *cursors)
	}
}

func TestGetTrustPolicy_NotFoundAfterLastPage(t *testing.T) {
	c, cursors := pagedServer(t, map[string]map[string]any{
		"":   page("c2", "pol_1"),
		"c2": page("", "pol_2"),
	})
	_, err := c.GetWorkloadIdentityTrustPolicy(t.Context(), "ten_1", "pol_missing")
	if !IsNotFound(err) {
		t.Fatalf("err = %v, want not-found", err)
	}
	if len(*cursors) != 2 {
		t.Errorf("cursors requested = %v, want every page", *cursors)
	}
}

func TestGetTenant_PagesThroughOrgTenants(t *testing.T) {
	c, _ := pagedServer(t, map[string]map[string]any{
		"":   page("c2", "ten_1"),
		"c2": page("", "ten_2"),
	})
	got, err := c.GetTenant(t.Context(), "org_1", "ten_2")
	if err != nil || got.ID != "ten_2" {
		t.Fatalf("GetTenant = %+v, %v", got, err)
	}
	if _, err := c.GetTenant(t.Context(), "org_1", "ten_9"); !IsNotFound(err) {
		t.Errorf("missing tenant err = %v, want not-found", err)
	}
}

func TestGetServicePrincipalToken_PagesThroughList(t *testing.T) {
	c, _ := pagedServer(t, map[string]map[string]any{
		"":   page("c2", "tok_1"),
		"c2": page("", "tok_2"),
	})
	got, err := c.GetServicePrincipalToken(t.Context(), "tenant_1", "sp_1", "tok_2")
	if err != nil || got.ID != "tok_2" {
		t.Fatalf("Get = %+v, %v", got, err)
	}
}

// A server that says has_more but gives no cursor must not loop forever.
func TestGetTenant_HasMoreWithoutCursorStops(t *testing.T) {
	calls := 0
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls > 3 {
			t.Errorf("still paging after %d calls", calls)
			w.WriteHeader(http.StatusTeapot)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{}, "meta": map[string]any{"has_more": true}})
	})
	_, err := c.GetTenant(t.Context(), "org_1", "ten_1")
	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestPageMeta(t *testing.T) {
	if got := pageMetaFromGen(nil); got != (PageMeta{}) {
		t.Errorf("nil meta = %+v", got)
	}
	if got := pageMetaFromSecurityAdvisoryMeta(nil); got.Total != nil || got.HasMore {
		t.Errorf("nil advisory meta = %+v", got)
	}
}

func TestAPIErrorFromListIsReported(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "forbidden", "message": "no"}})
	})
	_, err := c.GetTenant(t.Context(), "org_1", "ten_1")
	if err == nil || IsNotFound(err) {
		t.Errorf("a 403 while listing must not look like not-found: %v", err)
	}
}
