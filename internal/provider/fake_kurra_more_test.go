package provider

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
)

// applyRateLimit applies an upstream credential's upstream_rate_limit from a
// create or update body as kurra does: absent leaves it, null removes it, and
// a missing burst defaults to requests_per_second rounded up.
func applyRateLimit(m, body map[string]any) {
	v, sent := body["upstream_rate_limit"]
	if !sent {
		return
	}
	limit, _ := v.(map[string]any)
	if limit == nil {
		delete(m, "upstream_rate_limit")
		return
	}
	rps, _ := limit["requests_per_second"].(float64)
	burst, ok := limit["burst"].(float64)
	if !ok {
		burst = math.Ceil(rps)
	}
	m["upstream_rate_limit"] = map[string]any{"requests_per_second": rps, "burst": burst}
}

// serveMore handles the rest of the resources' endpoints (the first set is
// in fake_kurra_test.go). f.mu is held by the caller. It reports whether it
// recognised the route.
func (f *fakeKurra) serveMore(w http.ResponseWriter, r *http.Request, seg []string, body map[string]any) bool {
	reply := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		if v != nil {
			_ = json.NewEncoder(w).Encode(v)
		}
	}
	notFound := func() {
		reply(http.StatusNotFound, map[string]any{"error": map[string]any{"code": "not_found", "message": "not found"}})
	}
	c := func(name string) map[string]map[string]any {
		if f.coll[name] == nil {
			f.coll[name] = map[string]map[string]any{}
		}
		return f.coll[name]
	}
	merge := func(dst, src map[string]any, keys ...string) {
		for _, k := range keys {
			if v, ok := src[k]; ok {
				dst[k] = v
			}
		}
	}
	list := func(name string, scope string) {
		data := []map[string]any{}
		for _, v := range c(name) {
			if scope == "" || v["_scope"] == scope {
				out := map[string]any{}
				for k, x := range v {
					if !strings.HasPrefix(k, "_") {
						out[k] = x
					}
				}
				data = append(data, out)
			}
		}
		reply(http.StatusOK, map[string]any{"data": data, "meta": map[string]any{"has_more": false}})
	}
	view := func(m map[string]any) map[string]any {
		out := map[string]any{}
		for k, x := range m {
			if !strings.HasPrefix(k, "_") {
				out[k] = x
			}
		}
		return out
	}

	if len(seg) < 4 || seg[0] != "api" {
		return false
	}
	scopeKind, scope, rest := seg[2], seg[3], seg[4:]

	switch scopeKind {
	case "organizations":
		switch {
		case len(rest) == 0:
			org, ok := c("orgs")[scope]
			if !ok {
				// Organizations are bootstrap-created in kurra; the fake has
				// one per id on first touch.
				org = map[string]any{"id": scope, "name": "acme", "created_at": "2026-01-01T00:00:00Z"}
				c("orgs")[scope] = org
			}
			switch r.Method {
			case http.MethodGet:
				reply(200, org)
			case http.MethodPut:
				merge(org, body, "name")
				reply(200, org)
			case http.MethodDelete:
				delete(c("orgs"), scope)
				w.WriteHeader(204)
			}
			return true
		case rest[0] == "settings":
			key := "org-settings/" + scope
			switch r.Method {
			case http.MethodGet:
				reply(200, orMap(c("settings")[key]))
			case http.MethodPut:
				c("settings")[key], _ = body["settings"].(map[string]any)
				w.WriteHeader(204)
			}
			return true
		case rest[0] == "tenants":
			switch {
			case r.Method == http.MethodPost && len(rest) == 1:
				id := f.id("ten")
				slug := body["slug"]
				if slug == nil || slug == "" {
					slug = "derived-" + id // kurra derives one from the name with a random suffix
				}
				t := map[string]any{"id": id, "organization_id": scope, "name": body["name"], "slug": slug, "created_at": "2026-01-01T00:00:00Z", "_scope": scope}
				c("tenants")[id] = t
				reply(201, view(t))
			case r.Method == http.MethodGet && len(rest) == 1:
				list("tenants", scope)
			case len(rest) == 2:
				t, ok := c("tenants")[rest[1]]
				if !ok {
					notFound()
					return true
				}
				switch r.Method {
				case http.MethodPut:
					merge(t, body, "name")
					reply(200, view(t))
				case http.MethodDelete:
					delete(c("tenants"), rest[1])
					w.WriteHeader(204)
				}
			}
			return true
		case rest[0] == "memberships":
			switch {
			case r.Method == http.MethodPost:
				m := map[string]any{"organization_id": scope, "user_id": body["user_id"], "role": body["role"], "created_at": "2026-01-01T00:00:00Z", "_scope": scope}
				c("memberships")[scope+"/"+body["user_id"].(string)] = m
				reply(201, view(m))
			case r.Method == http.MethodGet:
				list("memberships", scope)
			case r.Method == http.MethodDelete && len(rest) == 2:
				delete(c("memberships"), scope+"/"+rest[1])
				w.WriteHeader(204)
			}
			return true
		case rest[0] == "sso-connections":
			return f.ssoRoutes(w, r, scope, rest, body)
		case rest[0] == "network-allowlist":
			return f.simpleOrgCollection(w, r, "netallow", "na", scope, rest, body, func(m map[string]any) { m["created_by"] = "user_1" })
		}
	case "tenants":
		switch {
		case rest[0] == "settings" && len(rest) == 1:
			key := "tenant-settings/" + scope
			switch r.Method {
			case http.MethodGet:
				own := orMap(c("settings")[key])
				if r.URL.Query().Get("include") == "own" {
					reply(200, map[string]any{"effective": own, "own": own})
				} else {
					reply(200, own)
				}
			case http.MethodPut:
				c("settings")[key], _ = body["settings"].(map[string]any)
				w.WriteHeader(204)
			}
			return true
		case rest[0] == "registries":
			return f.registryRoutes(w, r, scope, rest, body, view, list)
		case rest[0] == "image-advisories" && len(rest) >= 2 && rest[1] == "exceptions":
			switch {
			case r.Method == http.MethodPost && len(rest) == 2:
				if body["reason"] == "" || body["vulnerability_id"] == "" {
					reply(422, map[string]any{"error": map[string]any{"code": "validation_error", "message": "reason is required", "field": "reason"}})
					return true
				}
				id := f.id("exc")
				m := map[string]any{"id": id, "tenant_id": scope, "created_at": "2026-01-01T00:00:00Z", "created_by": "user_1"}
				merge(m, body, "vulnerability_id", "digest", "component", "reason")
				// kurra stores the expiry in UTC.
				if at, err := time.Parse(time.RFC3339Nano, fmt.Sprint(body["expires_at"])); err == nil {
					m["expires_at"] = at.UTC().Format(time.RFC3339)
				}
				c("imgexc")[id] = m
				reply(201, m)
			case r.Method == http.MethodGet && len(rest) == 2:
				out := []map[string]any{}
				for _, m := range c("imgexc") {
					if m["tenant_id"] == scope {
						out = append(out, m)
					}
				}
				reply(200, map[string]any{"exceptions": out})
			case r.Method == http.MethodDelete && len(rest) == 3:
				if _, ok := c("imgexc")[rest[2]]; !ok {
					notFound()
					return true
				}
				delete(c("imgexc"), rest[2])
				w.WriteHeader(204)
			}
			return true
		case rest[0] == "upstream-credentials":
			switch {
			case r.Method == http.MethodPost && len(rest) == 1:
				id := f.id("cred")
				m := map[string]any{"id": id, "tenant_id": scope, "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "registries": []any{}}
				merge(m, body, "name", "scheme", "username", "description", "allowed_upstreams")
				applyRateLimit(m, body)
				c("creds")[id] = m
				c("credsecret")[id] = map[string]any{"secret": body["secret"]}
				reply(201, m)
			case len(rest) == 2:
				m, ok := c("creds")[rest[1]]
				if !ok {
					notFound()
					return true
				}
				switch r.Method {
				case http.MethodGet:
					reply(200, m)
				case http.MethodPatch:
					merge(m, body, "name", "scheme", "username", "description", "allowed_upstreams")
					applyRateLimit(m, body)
					if sec, ok := body["secret"]; ok {
						c("credsecret")[rest[1]] = map[string]any{"secret": sec}
						m["secret_rotated_at"] = "2026-02-01T00:00:00Z"
					}
					m["updated_at"] = "2026-02-01T00:00:00Z"
					reply(200, m)
				case http.MethodDelete:
					delete(c("creds"), rest[1])
					w.WriteHeader(204)
				}
			}
			return true
		case rest[0] == "bucket" && len(rest) == 1:
			switch r.Method {
			case http.MethodPut:
				b := map[string]any{"tenant_id": scope, "created_at": "2026-01-01T00:00:00Z", "can_presign": body["auth_mode"] == "static", "has_content": false}
				merge(b, body, "bucket", "region", "auth_mode", "endpoint", "force_path_style", "role_arn", "access_key_id", "public_endpoint", "allow_private_endpoint")
				if body["auth_mode"] == "assume_role" {
					b["external_id"] = "ext-123"
					b["trust_policy"] = "{trust}"
					b["bucket_policy"] = "{bucket}"
				}
				c("buckets")[scope] = b
				c("bucketsecret")[scope] = map[string]any{"secret": body["secret_access_key"]}
				reply(200, b)
			case http.MethodGet:
				if b, ok := c("buckets")[scope]; ok {
					reply(200, b)
				} else {
					notFound()
				}
			case http.MethodDelete:
				delete(c("buckets"), scope)
				w.WriteHeader(204)
			}
			return true
		case rest[0] == "roles":
			switch {
			case r.Method == http.MethodPost && len(rest) == 1:
				id := f.id("role")
				m := map[string]any{"id": id, "tenant_id": scope, "is_system": false, "member_count": 0, "token_count": 0, "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z"}
				merge(m, body, "name", "description", "permissions")
				c("roles")[id] = m
				reply(201, m)
			case len(rest) == 2:
				m, ok := c("roles")[rest[1]]
				if !ok {
					notFound()
					return true
				}
				switch r.Method {
				case http.MethodGet:
					reply(200, m)
				case http.MethodPut:
					merge(m, body, "name", "description", "permissions")
					m["updated_at"] = "2026-02-01T00:00:00Z"
					reply(200, m)
				case http.MethodDelete:
					delete(c("roles"), rest[1])
					w.WriteHeader(204)
				}
			}
			return true
		case rest[0] == "license-policy" && len(rest) == 1:
			switch r.Method {
			case http.MethodPut:
				c("license")[scope] = map[string]any{"mode": body["mode"], "expressions": body["expressions"], "unknown_action": body["unknown_action"], "updated_at": "2026-01-01T00:00:00Z", "updated_by": "user_1"}
				reply(200, c("license")[scope])
			case http.MethodGet:
				if m, ok := c("license")[scope]; ok {
					reply(200, m)
				} else {
					notFound()
				}
			case http.MethodDelete:
				delete(c("license"), scope)
				w.WriteHeader(204)
			}
			return true
		}
	}
	return false
}

func orMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

// simpleOrgCollection serves POST (201) / list GET / DELETE {id} for an
// org-scoped collection of objects with generated ids. decorate adds
// server-side fields to a created object.
func (f *fakeKurra) simpleOrgCollection(w http.ResponseWriter, r *http.Request, name, idPrefix, org string, rest []string, body map[string]any, decorate func(map[string]any)) bool {
	reply := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		if v != nil {
			_ = json.NewEncoder(w).Encode(v)
		}
	}
	if f.coll[name] == nil {
		f.coll[name] = map[string]map[string]any{}
	}
	switch {
	case r.Method == http.MethodPost && len(rest) == 1:
		id := f.id(idPrefix)
		m := map[string]any{"id": id, "organization_id": org, "created_at": "2026-01-01T00:00:00Z"}
		for k, v := range body {
			m[k] = v
		}
		decorate(m)
		f.coll[name][id] = m
		reply(201, m)
	case r.Method == http.MethodGet && len(rest) == 1:
		data := []map[string]any{}
		for _, m := range f.coll[name] {
			data = append(data, m)
		}
		reply(200, map[string]any{"data": data})
	case r.Method == http.MethodDelete && len(rest) == 2:
		delete(f.coll[name], rest[1])
		w.WriteHeader(204)
	}
	return true
}

func (f *fakeKurra) registryRoutes(w http.ResponseWriter, r *http.Request, tenant string, rest []string, body map[string]any, view func(map[string]any) map[string]any, _ func(string, string)) bool {
	reply := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		if v != nil {
			_ = json.NewEncoder(w).Encode(v)
		}
	}
	if f.coll["registries"] == nil {
		f.coll["registries"] = map[string]map[string]any{}
	}
	if f.coll["regallow"] == nil {
		f.coll["regallow"] = map[string]map[string]any{}
	}
	regs := f.coll["registries"]

	if r.Method == http.MethodPost && len(rest) == 1 {
		id := f.id("reg")
		m := map[string]any{
			"id": id, "tenant_id": tenant, "state": "active", "addressing": "path", "hostname": "",
			"retention_days": 30, "warnings": []any{}, "credential_recommended": false,
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
		}
		for _, k := range []string{"ecosystem", "kind", "slug", "upstream_url", "upstream_credential_id", "retention_days", "settings"} {
			if v, ok := body[k]; ok {
				m[k] = v
			}
		}
		if h, _ := body["hostname"].(string); h != "" {
			// kurra derives the slug from the hostname when none is given, and
			// keeps the platform host serving next to the custom one.
			if body["slug"] == nil || body["slug"] == "" {
				m["slug"] = strings.ReplaceAll(h, ".", "-")
			}
			m["addressing"] = "hostname"
			m["hostname"] = h
			m["hostnames"] = []any{
				map[string]any{"hostname": h, "kind": "custom", "primary": true, "created_at": "2026-01-01T00:00:00Z"},
				map[string]any{"hostname": m["slug"].(string) + ".registry.example.com", "kind": "platform", "primary": false, "created_at": "2026-01-01T00:00:00Z"},
			}
		}
		m["display_name"] = m["slug"]
		if v, ok := body["display_name"]; ok {
			m["display_name"] = v
		}
		if body["kind"] == "hosted" {
			m["strict_mode"] = true
		}
		regs[id] = m
		reply(201, m)
		return true
	}
	if len(rest) >= 2 && rest[1] != "" {
		id := rest[1]
		if len(rest) == 4 && rest[2] == "access" && rest[3] == "allowlist" {
			switch r.Method {
			case http.MethodPost:
				e := map[string]any{"cidr": body["cidr"], "_scope": id}
				f.coll["regallow"][id+"/"+body["cidr"].(string)] = e
				reply(201, view(e))
			case http.MethodGet:
				data := []map[string]any{}
				for _, e := range f.coll["regallow"] {
					if e["_scope"] == id {
						data = append(data, view(e))
					}
				}
				reply(200, map[string]any{"data": data})
			case http.MethodDelete:
				delete(f.coll["regallow"], id+"/"+r.URL.Query().Get("cidr"))
				w.WriteHeader(204)
			}
			return true
		}
		m, ok := regs[id]
		if !ok {
			reply(404, map[string]any{"error": map[string]any{"code": "not_found", "message": "not found"}})
			return true
		}
		if len(rest) == 2 {
			switch r.Method {
			case http.MethodGet:
				reply(200, m)
			case http.MethodPatch:
				if h, ok := body["hostname"].(string); ok {
					// A primary-hostname change is the only field of its request
					// and must be confirmed.
					if len(body) != 2 || body["confirm_hostname_change"] != h {
						reply(422, map[string]any{"error": map[string]any{"code": "validation_error", "message": "hostname must be the only field and be confirmed"}})
						return true
					}
					hosts, _ := m["hostnames"].([]any)
					found := false
					for _, e := range hosts {
						e := e.(map[string]any)
						e["primary"] = e["hostname"] == h
						found = found || e["primary"] == true
					}
					if !found {
						hosts = append(hosts, map[string]any{"hostname": h, "kind": "custom", "primary": true, "created_at": "2026-01-01T00:00:00Z"})
					}
					// primary first
					sort.SliceStable(hosts, func(i, j int) bool {
						return hosts[i].(map[string]any)["primary"] == true && hosts[j].(map[string]any)["primary"] != true
					})
					m["hostnames"] = hosts
					m["hostname"] = h
					m["updated_at"] = "2026-02-01T00:00:00Z"
					reply(200, m)
					return true
				}
				for _, k := range []string{"display_name", "upstream_url", "upstream_credential_id", "strict_mode", "retention_days", "settings"} {
					if v, ok := body[k]; ok {
						if k == "upstream_credential_id" && v == "" {
							delete(m, k)
							continue
						}
						m[k] = v
					}
				}
				m["updated_at"] = "2026-02-01T00:00:00Z"
				reply(200, m)
			case http.MethodDelete:
				m["state"] = "removed"
				w.WriteHeader(204)
			}
			return true
		}
	}
	return false
}

// ssoRoutes serves /organizations/{o}/sso-connections and everything under it.
func (f *fakeKurra) ssoRoutes(w http.ResponseWriter, r *http.Request, org string, rest []string, body map[string]any) bool {
	reply := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		if v != nil {
			_ = json.NewEncoder(w).Encode(v)
		}
	}
	notFound := func() {
		reply(http.StatusNotFound, map[string]any{"error": map[string]any{"code": "not_found", "message": "not found"}})
	}
	for _, name := range []string{"sso", "ssosecret", "ssorules"} {
		if f.coll[name] == nil {
			f.coll[name] = map[string]map[string]any{}
		}
	}
	conns := f.coll["sso"]
	apply := func(m map[string]any) {
		for _, k := range []string{"name", "enabled", "oidc_issuer", "oidc_client_id", "oidc_scopes",
			"saml_idp_sso_url", "saml_idp_entity_id", "saml_idp_cert_pem", "saml_sp_entity_id"} {
			if v, ok := body[k]; ok {
				m[k] = v
			}
		}
		// A metadata document stands in for the values kurra reads out of it.
		if x, _ := body["saml_idp_metadata_xml"].(string); x != "" {
			m["saml_idp_sso_url"] = "https://idp.example.com/from-metadata"
			m["saml_idp_entity_id"] = "https://idp.example.com/entity"
			m["saml_idp_cert_pem"] = "-----BEGIN CERTIFICATE-----from-metadata"
			m["saml_idp_cert_expires_at"] = "2030-01-01T00:00:00Z"
		}
		if m["enabled"] == false {
			m["status"] = "disabled"
		} else {
			m["status"] = "active"
		}
	}

	switch {
	case r.Method == http.MethodPost && len(rest) == 1:
		id := f.id("sso")
		m := map[string]any{
			"id": id, "organization_id": org, "protocol": body["protocol"], "enabled": true, "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
			"login_url": "https://kurra.example.com/sso/" + id + "/login", "has_client_secret": false, "managed": false,
		}
		if body["protocol"] == "oidc" {
			m["callback_url"] = "https://kurra.example.com/sso/" + id + "/callback"
			m["oidc_scopes"] = []any{"openid", "email"}
			m["has_client_secret"] = body["oidc_client_secret"] != nil && body["oidc_client_secret"] != ""
			f.coll["ssosecret"][id] = map[string]any{"secret": body["oidc_client_secret"]}
		} else {
			m["acs_url"] = "https://kurra.example.com/sso/" + id + "/acs"
			m["metadata_url"] = "https://kurra.example.com/sso/" + id + "/metadata"
			m["saml_sp_entity_id"] = m["metadata_url"]
		}
		apply(m)
		conns[id] = m
		reply(http.StatusCreated, m)
	case r.Method == http.MethodGet && len(rest) == 1:
		data := []map[string]any{}
		for _, m := range conns {
			data = append(data, m)
		}
		reply(http.StatusOK, map[string]any{"data": data})
	case len(rest) >= 2:
		id := rest[1]
		m, ok := conns[id]
		if !ok {
			notFound()
			return true
		}
		switch {
		case len(rest) == 2 && r.Method == http.MethodGet:
			reply(http.StatusOK, m)
		case len(rest) == 2 && r.Method == http.MethodPatch:
			if _, sent := body["oidc_client_secret"]; sent {
				reply(http.StatusUnprocessableEntity, map[string]any{"error": map[string]any{"code": "validation_error", "message": "rotate the secret through rotate-secret"}})
				return true
			}
			apply(m)
			m["updated_at"] = "2026-02-01T00:00:00Z"
			reply(http.StatusOK, m)
		case len(rest) == 2 && r.Method == http.MethodDelete:
			delete(conns, id)
			w.WriteHeader(http.StatusNoContent)
		case len(rest) == 3 && rest[2] == "rotate-secret" && r.Method == http.MethodPost:
			f.coll["ssosecret"][id] = map[string]any{"secret": body["oidc_client_secret"]}
			m["has_client_secret"] = true
			w.WriteHeader(http.StatusNoContent)
		case len(rest) == 3 && rest[2] == "bindings" && r.Method == http.MethodPost:
			attr, _ := body["attribute"].(string)
			val, _ := body["value"].(string)
			if (attr == "") != (val == "") {
				reply(http.StatusUnprocessableEntity, map[string]any{"error": map[string]any{"code": "validation_error", "message": "attribute and value go together", "field": "value"}})
				return true
			}
			targets, _ := body["targets"].([]any)
			data := []map[string]any{}
			for _, t := range targets {
				tm, _ := t.(map[string]any)
				tenantID, _ := tm["tenant_id"].(string)
				role, _ := tm["role"].(string)
				if f.ssoBindingClash(id, tenantID, attr, val, "") {
					reply(http.StatusConflict, map[string]any{"error": map[string]any{"code": "conflict", "message": "the tenant already has a binding for that value"}})
					return true
				}
				position := 0
				if attr != "" {
					position = f.ssoBindingCount(id, tenantID) + 1
				}
				bid := f.id("bind")
				b := map[string]any{
					"id": bid, "connection_id": id, "attribute": attr, "value": val, "catch_all": attr == "", "position": position,
					"tenant": map[string]any{"id": tenantID, "name": tenantID}, "role": map[string]any{"id": "role_" + role, "name": role},
					"created_at": "2026-01-01T00:00:00Z", "created_by": "user_1", "updated_at": "2026-01-01T00:00:00Z",
				}
				f.coll["ssorules"][bid] = b
				data = append(data, b)
			}
			reply(http.StatusCreated, map[string]any{"data": data})
		case len(rest) == 3 && rest[2] == "bindings" && r.Method == http.MethodGet:
			data := []map[string]any{}
			for _, b := range f.coll["ssorules"] {
				if b["connection_id"] == id {
					data = append(data, b)
				}
			}
			reply(http.StatusOK, map[string]any{"data": data})
		case len(rest) == 4 && rest[2] == "bindings" && r.Method == http.MethodPatch:
			b, ok := f.coll["ssorules"][rest[3]]
			if !ok || b["connection_id"] != id {
				notFound()
				return true
			}
			attr, val := b["attribute"].(string), b["value"].(string)
			if v, ok := body["attribute"].(string); ok {
				attr = v
			}
			if v, ok := body["value"].(string); ok {
				val = v
			}
			if (attr == "") != (val == "") || (attr == "") != (b["catch_all"] == true) {
				reply(http.StatusUnprocessableEntity, map[string]any{"error": map[string]any{"code": "validation_error", "message": "attribute and value go together", "field": "value"}})
				return true
			}
			tenantID, _ := b["tenant"].(map[string]any)["id"].(string)
			if f.ssoBindingClash(id, tenantID, attr, val, rest[3]) {
				reply(http.StatusConflict, map[string]any{"error": map[string]any{"code": "conflict", "message": "the tenant already has a binding for that value"}})
				return true
			}
			b["attribute"], b["value"] = attr, val
			if role, ok := body["role"].(string); ok {
				b["role"] = map[string]any{"id": "role_" + role, "name": role}
			}
			b["updated_at"] = "2026-02-01T00:00:00Z"
			reply(http.StatusOK, b)
		case len(rest) == 5 && rest[2] == "tenants" && rest[4] == "binding-order" && r.Method == http.MethodPut:
			// Every explicit binding of the tenant, exactly once, as on kurra.
			tenantID := rest[3]
			ids, _ := body["binding_ids"].([]any)
			want := f.ssoBindingCount(id, tenantID)
			seen := map[string]bool{}
			for _, v := range ids {
				bid, _ := v.(string)
				b, ok := f.coll["ssorules"][bid]
				if !ok || seen[bid] || b["connection_id"] != id || b["tenant"].(map[string]any)["id"] != tenantID || b["catch_all"] == true {
					want = -1
					break
				}
				seen[bid] = true
			}
			if want != len(ids) {
				reply(http.StatusUnprocessableEntity, map[string]any{"error": map[string]any{"code": "validation_error", "message": "list each explicit binding of the tenant once", "field": "binding_ids"}})
				return true
			}
			data := []map[string]any{}
			for i, v := range ids {
				b := f.coll["ssorules"][v.(string)]
				b["position"] = i + 1
				data = append(data, b)
			}
			reply(http.StatusOK, map[string]any{"data": data})
		case len(rest) == 4 && rest[2] == "bindings" && r.Method == http.MethodDelete:
			b, ok := f.coll["ssorules"][rest[3]]
			if !ok {
				notFound()
				return true
			}
			delete(f.coll["ssorules"], rest[3])
			// Later explicit bindings of the tenant move up one, as on kurra.
			if pos, _ := b["position"].(int); pos > 0 {
				tenantID := b["tenant"].(map[string]any)["id"]
				for _, o := range f.coll["ssorules"] {
					if o["connection_id"] == id && o["tenant"].(map[string]any)["id"] == tenantID {
						if p, _ := o["position"].(int); p > pos {
							o["position"] = p - 1
						}
					}
				}
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}
	return true
}

// ssoBindingClash reports whether tenantID already has, on connectionID, a
// binding for the same attribute value (or a catch-all, with both empty)
// other than except. kurra answers 409 for that. Called with f.mu held.
func (f *fakeKurra) ssoBindingClash(connectionID, tenantID, attr, val, except string) bool {
	for bid, b := range f.coll["ssorules"] {
		if bid != except && b["connection_id"] == connectionID && b["tenant"].(map[string]any)["id"] == tenantID &&
			b["attribute"] == attr && b["value"] == val {
			return true
		}
	}
	return false
}

// ssoBindingCount is how many explicit bindings tenantID has on connectionID.
// Called with f.mu held.
func (f *fakeKurra) ssoBindingCount(connectionID, tenantID string) int {
	n := 0
	for _, b := range f.coll["ssorules"] {
		if b["connection_id"] == connectionID && b["tenant"].(map[string]any)["id"] == tenantID && b["catch_all"] != true {
			n++
		}
	}
	return n
}
