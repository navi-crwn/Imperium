package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/navi-crwn/imperium/internal/db"
)

// pixelAnswers registers a PixelHop that gives these answers (path to data) and "not_found" for the rest.
func pixelAnswers(t *testing.T, e *annEnv, answers map[string]string) {
	t.Helper()
	const sec = "pixelhop-test-secret-that-is-long-enough-123456"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if err := e.hop.nonces.Verify(r, b, "imperium", []string{sec}, time.Minute); err != nil {
			w.WriteHeader(401)
			return
		}
		out, ok := answers[r.URL.Path]
		if !ok {
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"ok":false,"error":"not_found"}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"data":` + out + `}`))
	}))
	t.Cleanup(srv.Close)
	waitRegistrySynced(t, e.a, e.hop)
	if err := e.a.db.UpsertApp(t.Context(), &db.App{Slug: "pixelhop", Name: "PixelHop", URL: srv.URL, Prefix: "/hop", Secret: sec, Status: "active", Capabilities: []string{"admin_api"}}); err != nil {
		t.Fatal(err)
	}
}

// chattyApp is a PixelHop that puts somebody's address (203.0.113.x, 2001:db8::x) in every answer it can.
func chattyApp(t *testing.T, e *annEnv) {
	t.Helper()
	item := `{"id":"img1","type":"image","title":"cat.jpg","owner":{"sub":"26","username":"rani","last_ip":"203.0.113.9"},"status":"live","ip":"203.0.113.7","size":20480,"created_at":"2026-10-21T10:00:00Z","sum":123456789012,"seen":{"uploader_ip":"2001:db8::7","from":["203.0.113.8"]},"reports":[{"id":"r1","reason":"spam","ip":"203.0.113.6"}]}`
	answers := map[string]string{
		"/hop/manifest":           `{"app":"pixelhop","name":"PixelHop","version":"3.15.0","content_types":[{"type":"image","label":"Images","actions":["hide","ban_ip"]}],"settings_schema":[{"key":"guest_uploads","type":"bool"}],"extensions":["ip","storage"],"actions":{"user":["suspend"],"report":["dismiss"]}}`,
		"/hop/content":            `[` + item + `]`,
		"/hop/content/image/img1": item,
		"/hop/reports":            `[{"id":"r1","reason":"spam","note":"look","ip":"203.0.113.6","status":"open","created":"2026-10-21T11:00:00Z","content":` + item + `}]`,
		"/hop/users":              `[{"sub":"26","username":"rani","status":"active","last_ip":"203.0.113.9"}]`,
		"/hop/users/26":           `{"sub":"26","username":"rani","status":"active","last_ip":"203.0.113.9"}`,
		"/hop/settings":           `[{"key":"guest_uploads","type":"bool","value":true}]`,
		"/hop/stats":              `{"kpi":{"images":3},"last_ip":"203.0.113.5"}`,
		"/hop/x/ip":               `{"bans":[{"ip":"203.0.113.4","covers":"203.0.113.0/24","reason":"spam"}]}`,
		"/hop/x/storage":          `{"used":3,"busiest_ip":"203.0.113.3","top":[{"client":"203.0.113.2","files":3}]}`,
	}
	pixelAnswers(t, e, answers)
	e.hop.member = func(sub string) (int, string) {
		return 200, `{"ok":true,"data":{"profile":{"sub":"` + sub + `","username":"rani","status":"active","last_ip":"203.0.113.9"},"counts":{},"roles":[],"sessions":{"count":1},
			"logins":[{"at":"2026-10-21T10:00:00Z","ip":"203.0.113.1","country":"ID","city":"Bandung","browser":"Firefox"}],"activity":[{"at":"2026-10-21T10:00:00Z","action":"login","model":"","description":"203.0.113.1"}]}}`
	}
	e.hop.audit = func(url.Values) string {
		return `{"ok":true,"data":[{"created_at":"2026-10-21T10:00:00Z","actor":"1:boss","app_slug":"linkhop","action":"ip.ban","target_type":"ip","target_id":"203.0.113.4","reason":"port scan"}]}`
	}
	for _, ip := range []string{"203.0.113.4", "2001:db8::4"} {
		e.a.db.AddAudit(t.Context(), &db.Audit{ActorSub: "1", ActorName: "boss", IP: "198.51.100.1", App: "pixelhop", Action: "ip.ban", Target: ip, Detail: map[string]any{"reason": "port scan", "params": map[string]any{"ip": ip}}, OK: true})
	}
}

var addressPages = []string{"/apps/pixelhop", "/apps/pixelhop/content?type=image", "/apps/pixelhop/content/image/img1", "/apps/pixelhop/reports", "/apps/pixelhop/x/storage",
	"/apps/pixelhop/x/ip", "/apps/pixelhop/people", "/content", "/reports", "/search?q=cat", "/users/30", "/users/30?tab=content", "/users/30?tab=sessions", "/users/30?tab=activity", "/audit", "/audit?tab=hop",
	"/audit?q=203.0.113", "/audit?tab=hop&q=203.0.113.4", "/"}

func addressIn(page string) string {
	for _, a := range []string{"203.0.113.", "2001:db8::", "198.51.100."} {
		if i := strings.Index(page, a); i >= 0 {
			return page[max(0, i-80):min(len(page), i+30)]
		}
	}
	return ""
}

// The address of an uploader, a reporter or somebody who signed in is for owners and admins, on every page and in the
// raw answer too.
func TestAddressesAreForOwnersAndAdmins(t *testing.T) {
	typed := func(e *annEnv) {
		e.a.db.AddAudit(t.Context(), &db.Audit{ActorSub: "1", ActorName: "helena", App: "pixelhop", Action: "image.suspend", Target: "img1", Detail: map[string]any{"reason": "came from 203.0.113.77, also 2001:db8::77."}, OK: true})
	}
	for _, role := range []string{"moderator", "support", "admin:pixelhop"} {
		t.Run(role, func(t *testing.T) {
			e := newAnnEnv(t, role)
			chattyApp(t, e)
			typed(e)
			for _, p := range addressPages {
				_, page := e.get(t, p)
				page = strings.NewReplacer(`value="203.0.113`, "", `q=203.0.113`, "").Replace(page) // what the reader typed
				if at := addressIn(page); at != "" {
					t.Errorf("%s shows an address: …%s…", p, at)
				}
			}
			code, page := e.get(t, "/apps/pixelhop/content/image/img1")
			if code != 200 || !strings.Contains(page, "<pre") || !strings.Contains(page, "123456789012") {
				t.Errorf("the item page lost more than the addresses: %d", code)
			}
			if code, _ := e.get(t, "/apps/pixelhop/x/ip"); code != 403 {
				t.Errorf("the list of blocked addresses: status %d, want 403", code)
			}
			if _, page := e.get(t, "/apps/pixelhop"); strings.Contains(page, `href="/apps/pixelhop/x/ip"`) || !strings.Contains(page, `href="/apps/pixelhop/x/storage"`) {
				t.Error("the menu offers the list of blocked addresses, or lost the other page")
			}
			if role != "admin:pixelhop" {
				if _, page := e.get(t, "/audit"); strings.Count(page, "port scan") != 2 {
					t.Error("the activity log lost the lines themselves")
				}
				if _, page := e.get(t, "/audit"); !strings.Contains(page, "came from [IP], also [IP].") {
					t.Error("the reason with an address in it is gone, or shows it")
				}
				if _, page := e.get(t, "/audit?q=came+from"); !strings.Contains(page, "[IP]") {
					t.Error("the line is not found by its words")
				}
				if _, page := e.get(t, "/audit?q=203.0.113"); strings.Contains(page, "port scan") || strings.Contains(page, "came from") {
					t.Error("a search for an address says that it is in the log")
				}
			}
		})
	}
	for _, role := range []string{"admin", "owner"} {
		e := newAnnEnv(t, role)
		chattyApp(t, e)
		typed(e)
		if _, page := e.get(t, "/audit?q=203.0.113.77"); !strings.Contains(page, "came from 203.0.113.77, also 2001:db8::77.") {
			t.Errorf("%s no longer finds or sees an address in a reason", role)
		}
		for _, p := range []string{"/apps/pixelhop/content/image/img1", "/apps/pixelhop/x/ip", "/users/30?tab=sessions", "/audit", "/audit?tab=hop", "/audit?q=203.0.113"} {
			if code, page := e.get(t, p); code != 200 || !strings.Contains(page, "203.0.113.") {
				t.Errorf("%s no longer sees the address on %s (%d)", role, p, code)
			}
		}
	}
}

func TestMaskAddresses(t *testing.T) {
	for in, want := range map[string]string{
		"scans from 203.0.113.9.": "scans from [IP].", "2001:db8::1: a scan": "[IP]: a scan", "10.0.0.0/8 and [2001:db8::/32]": "[IP] and [[IP]]", "203.0.113.9:443": "[IP]:443",
		"at 10:30:45, see v1.4.0 :: ok": "at 10:30:45, see v1.4.0 :: ok", "reason: abuse": "reason: abuse", "": "", "a::b": "[IP]", "999.1.1.1": "999.1.1.1",
	} {
		if got := maskAddresses(in); got != want {
			t.Errorf("maskAddresses(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWithoutAddressesKeepsTheRest(t *testing.T) {
	in := `{"id":"1.1.1.1","title":"10.0.0.1","n":9007199254740993,"ip_allow":true,"per_ip_mb":5,"ip":"10.0.0.1","url":"http://10.0.0.1/a?b=1&c=<x>","version":"3.15.0","at":"2026-10-21T10:00:00Z","ips":["10.0.0.1","x"],"net":"10.0.0.0/8","empty_ip":null}`
	want := `{"at":"2026-10-21T10:00:00Z","empty_ip":null,"id":"1.1.1.1","ip_allow":true,"ips":["x"],"n":9007199254740993,"per_ip_mb":5,"title":"10.0.0.1","url":"http://10.0.0.1/a?b=1&c=<x>","version":"3.15.0"}`
	if got := string(withoutAddresses(json.RawMessage(in))); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
