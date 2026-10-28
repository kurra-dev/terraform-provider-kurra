package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeKurra is a small stateful in-memory stand-in for the slice of kurra's
// admin API the lifecycle tests exercise: service principals, their tokens,
// tenant tokens and workload identity trust policies. It lets the TestAcc*
// tests drive real `terraform` runs without a live kurra instance.
type fakeKurra struct {
	mu       sync.Mutex
	next     int
	sps      map[string]map[string]any // by id
	tokens   map[string]map[string]any // by id; includes sp tokens
	policies map[string]map[string]any
	// requests records "METHOD path" for every call, for assertions.
	requests []string
	// auth records the Authorization header of every request.
	auth   []string
	bodies map[string]map[string]any // last JSON body per "METHOD path"
	// coll holds every other collection, keyed by collection name (see
	// fake_kurra_more_test.go), then by object id.
	coll map[string]map[string]map[string]any
	// faults are consulted before routing; see inject.
	faults []*fault
}

// fault makes matching requests fail with a kurra error envelope.
type fault struct {
	method, pathContains string
	code                 int
	errCode, message     string
	details              []map[string]any
	remaining            int // matches left; negative means forever
}

// inject makes the next n (or, with n < 0, every) request whose method matches
// and whose path contains pathContains fail with the given status and error
// code. An empty method matches any.
func (f *fakeKurra) inject(method, pathContains string, code int, errCode string, n int) *fault {
	f.mu.Lock()
	defer f.mu.Unlock()
	ft := &fault{method: method, pathContains: pathContains, code: code, errCode: errCode, message: "injected " + errCode, remaining: n}
	f.faults = append(f.faults, ft)
	return ft
}

func (f *fakeKurra) clearFaults() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.faults = nil
}

// matchFault returns the first live fault for the request, consuming one use.
func (f *fakeKurra) matchFault(r *http.Request) *fault {
	for _, ft := range f.faults {
		if ft.remaining == 0 || (ft.method != "" && ft.method != r.Method) || !strings.Contains(r.URL.Path, ft.pathContains) {
			continue
		}
		if ft.remaining > 0 {
			ft.remaining--
		}
		return ft
	}
	return nil
}

func newFakeKurra(t *testing.T) (*fakeKurra, string) {
	t.Helper()
	f := &fakeKurra{
		sps:      map[string]map[string]any{},
		tokens:   map[string]map[string]any{},
		policies: map[string]map[string]any{},
		bodies:   map[string]map[string]any{},
		coll:     map[string]map[string]map[string]any{},
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv.URL
}

func (f *fakeKurra) id(prefix string) string {
	f.next++
	return fmt.Sprintf("%s_%d", prefix, f.next)
}

func (f *fakeKurra) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	key := r.Method + " " + r.URL.Path
	f.requests = append(f.requests, key)
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	var body map[string]any
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.bodies[key] = body
	}

	reply := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		if v != nil {
			_ = json.NewEncoder(w).Encode(v)
		}
	}
	if ft := f.matchFault(r); ft != nil {
		env := map[string]any{"code": ft.errCode, "message": ft.message}
		if len(ft.details) > 0 {
			env["details"] = ft.details
		}
		reply(ft.code, map[string]any{"error": env})
		return
	}
	notFound := func() {
		reply(http.StatusNotFound, map[string]any{"error": map[string]any{"code": "not_found", "message": "not found"}})
	}
	list := func(m map[string]map[string]any, keep func(map[string]any) bool) {
		data := []map[string]any{}
		for _, v := range m {
			if keep == nil || keep(v) {
				data = append(data, v)
			}
		}
		reply(http.StatusOK, map[string]any{"data": data, "meta": map[string]any{"has_more": false}})
	}

	seg := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	// /api/v1/me/tokens[/{id}]: personal tokens of the caller, minted in the
	// caller's current tenant (fixed here).
	if len(seg) >= 4 && seg[2] == "me" && seg[3] == "tokens" {
		switch {
		case r.Method == http.MethodPost && len(seg) == 4:
			id := f.id("tok")
			scope := "all"
			if ids, _ := body["registry_ids"].([]any); len(ids) > 0 {
				scope = "selected"
			}
			tok := map[string]any{
				"id": id, "tenant_id": "tenant_1", "name": body["name"], "role": "admin",
				"plaintext": "kurra_" + strings.Repeat("b", 64), "created_at": "2026-01-01T00:00:00Z", "created_by": "user_1",
				"scope": map[string]any{"permissions": body["permissions"], "registry_scope": scope, "registry_ids": orEmpty(body["registry_ids"])},
			}
			if body["never_expires"] != true {
				tok["expires_at"] = "2026-04-01T00:00:00Z"
			}
			f.tokens[id] = tok
			reply(http.StatusCreated, tok)
		case r.Method == http.MethodGet && len(seg) == 4:
			data := []map[string]any{}
			for _, t := range f.tokens {
				if _, owned := t["service_principal_id"]; !owned {
					c := map[string]any{}
					for k, v := range t {
						c[k] = v
					}
					delete(c, "plaintext") // list responses never carry it
					data = append(data, c)
				}
			}
			reply(http.StatusOK, map[string]any{"data": data})
		case r.Method == http.MethodDelete && len(seg) == 5:
			if _, ok := f.tokens[seg[4]]; !ok {
				reply(http.StatusNotFound, map[string]any{"error": map[string]any{"code": "not_found", "message": "not found"}})
				return
			}
			delete(f.tokens, seg[4])
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	// /api/v1/tenants/{t}/...
	if len(seg) >= 5 && seg[2] == "tenants" {
		tenant := seg[3]
		rest := seg[4:]
		switch {
		case rest[0] == "service-principals" && len(rest) == 1:
			switch r.Method {
			case http.MethodPost:
				id := f.id("sp")
				sp := map[string]any{
					"id": id, "tenant_id": tenant, "name": body["name"], "description": body["description"],
					"role": body["role"], "disabled": false, "token_count": 0,
					"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
				}
				f.sps[id] = sp
				reply(http.StatusCreated, sp)
			case http.MethodGet:
				list(f.sps, nil)
			}
			return
		case rest[0] == "service-principals" && len(rest) == 2:
			sp, ok := f.sps[rest[1]]
			if !ok {
				notFound()
				return
			}
			switch r.Method {
			case http.MethodGet:
				reply(http.StatusOK, sp)
			case http.MethodPatch:
				for _, k := range []string{"name", "description", "role", "disabled"} {
					if v, ok := body[k]; ok {
						sp[k] = v
					}
				}
				reply(http.StatusOK, sp)
			case http.MethodDelete:
				delete(f.sps, rest[1])
				for id, t := range f.tokens {
					if t["service_principal_id"] == rest[1] {
						delete(f.tokens, id)
					}
				}
				w.WriteHeader(http.StatusNoContent)
			}
			return
		case rest[0] == "service-principals" && len(rest) >= 3 && rest[2] == "tokens":
			spID := rest[1]
			if _, ok := f.sps[spID]; !ok {
				notFound()
				return
			}
			switch {
			case r.Method == http.MethodPost && len(rest) == 3:
				id := f.id("tok")
				tok := map[string]any{
					"id": id, "tenant_id": tenant, "name": body["name"], "service_principal_id": spID,
					"plaintext": "kurra_" + strings.Repeat("a", 64), "created_at": "2026-01-01T00:00:00Z",
					"scope": map[string]any{
						"permissions": body["permissions"], "registry_scope": body["registry_scope"],
						"registry_ids": orEmpty(body["registry_ids"]),
					},
				}
				if body["never_expires"] != true {
					tok["expires_at"] = "2026-04-01T00:00:00Z"
				}
				f.tokens[id] = tok
				reply(http.StatusCreated, tok)
			case r.Method == http.MethodGet && len(rest) == 3:
				list(f.tokens, func(t map[string]any) bool { return t["service_principal_id"] == spID })
			case r.Method == http.MethodDelete && len(rest) == 4:
				delete(f.tokens, rest[3])
				w.WriteHeader(http.StatusNoContent)
			}
			return
		}
	}

	// /api/v1/organizations/{o}/workload-identity/trust-policies[/{id}]
	if len(seg) >= 6 && seg[2] == "organizations" && seg[4] == "workload-identity" && seg[5] == "trust-policies" {
		switch {
		case r.Method == http.MethodPost && len(seg) == 6:
			id := f.id("pol")
			p := map[string]any{"id": id, "organization_id": seg[3], "created_at": "2026-01-01T00:00:00Z"}
			for k, v := range body {
				p[k] = v
			}
			if _, ok := p["registry_ids"]; !ok {
				p["registry_ids"] = []string{}
			}
			f.policies[id] = p
			reply(http.StatusCreated, p)
		case r.Method == http.MethodGet && len(seg) == 6:
			list(f.policies, nil)
		case r.Method == http.MethodPatch && len(seg) == 7:
			p, ok := f.policies[seg[6]]
			if !ok {
				notFound()
				return
			}
			for _, k := range []string{"repository", "ref", "environment", "repository_id", "repository_owner_id", "service_principal_id", "permissions", "registry_scope", "registry_ids"} {
				if v, ok := body[k]; ok {
					p[k] = v
				}
			}
			reply(http.StatusOK, p)
		case r.Method == http.MethodDelete && len(seg) == 7:
			delete(f.policies, seg[6])
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}

	if f.serveMore(w, r, seg, body) {
		return
	}

	t := fmt.Sprintf("fakeKurra: unhandled %s", key)
	reply(http.StatusTeapot, map[string]any{"error": map[string]any{"code": "unhandled", "message": t}})
}

func orEmpty(v any) any {
	if v == nil {
		return []string{}
	}
	return v
}

func (f *fakeKurra) body(method, path string) map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.bodies[method+" "+path]
}

func (f *fakeKurra) count(m map[string]map[string]any) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(m)
}

// requestsMatching returns the recorded requests equal to "METHOD path".
func (f *fakeKurra) requestsMatching(key string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, r := range f.requests {
		if r == key {
			out = append(out, r)
		}
	}
	return out
}

// lastIDSuffix returns the numeric suffix of the highest id handed out with
// the given prefix still present in coll[name].
func (f *fakeKurra) lastIDSuffix(name string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for id := range f.coll[name] {
		return strings.TrimPrefix(id, strings.SplitN(id, "_", 2)[0]+"_")
	}
	return ""
}
