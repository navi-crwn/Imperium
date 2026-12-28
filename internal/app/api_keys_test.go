package app

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"
)

// personWith is HOP ID's answer for a person with these API keys; extra is more top-level JSON.
func personWith(tokens, counts, extra string) func(string) (int, string) {
	return func(sub string) (int, string) {
		return 200, `{"ok":true,"data":{"profile":{"sub":"` + sub + `","username":"sari","name":"Sari","status":"active"},"counts":` + counts + `,"tokens":` + tokens + extra + `,"sessions":{"count":0},"logins":[],"activity":[],"roles":[],"notes":[]}}`
	}
}

// The person page counts a person's own keys and the ones apps made apart, leaves expired keys out of the count, and
// works with a HOP ID that sends none of this.
func TestPersonPageCountsApiKeys(t *testing.T) {
	past, soon := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), time.Now().Add(48*time.Hour).UTC().Format(time.RFC3339)
	split := fmt.Sprintf(`[{"id":"1","name":"laptop","service":null,"scopes":["link:read"],"expires_at":null,"created_at":"2026-10-01T09:00:00Z"},
		{"id":"2","name":"ShareX","service":null,"scopes":["pixel:upload"],"expires_at":%q,"created_at":"2026-10-01T09:00:00Z"},
		{"id":"3","name":"old","service":null,"scopes":[],"expires_at":%q,"created_at":"2026-10-01T09:00:00Z"},
		{"id":"4","name":"internal","service":"biohop","scopes":["link:create"],"expires_at":null,"created_at":"2026-10-01T09:00:00Z"}]`, soon, past)
	plain := `[{"id":"1","name":"laptop","last_used_at":null,"created_at":"2026-10-01T09:00:00Z"},{"id":"2","name":"BioHop","last_used_at":null,"created_at":"2026-10-01T09:00:00Z"}]`
	for _, c := range []struct {
		name, tokens, extra        string
		profile, sessions, content []string
		never                      string
	}{
		{"new", split, `,"api_limits":{"max_keys":10}`, []string{`?tab=sessions">2 of 10 · 1 more made by apps</a>`},
			[]string{"API keys · 2 of 10", "API keys made by apps · 1", "Made by BioHop", "pixel:upload", "Expires"}, []string{"API keys made by apps"}, "internal"},
		{"old", plain, "", []string{`?tab=sessions">2</a>`}, []string{"API keys · 2", "laptop", "BioHop"}, []string{"API keys"}, "made by apps"},
		{"none", `[]`, `,"api_limits":{"max_keys":10}`, []string{`?tab=sessions">0 of 10</a>`}, []string{"API keys · 0 of 10"}, nil, "made by apps"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newAnnEnv(t, "owner")
			e.hop.member = personWith(c.tokens, `{"links":3,"api_tokens":4}`, c.extra)
			for tab, wants := range map[string][]string{"profile": c.profile, "sessions": c.sessions, "content": c.content} {
				code, page := e.get(t, "/users/28?tab="+tab)
				if code != 200 {
					t.Fatalf("%s: %d", tab, code)
				}
				for _, want := range wants {
					if !strings.Contains(page, want) {
						t.Errorf("%s lacks %q", tab, want)
					}
				}
				if strings.Contains(page, c.never) {
					t.Errorf("%s has %q", tab, c.never)
				}
			}
		})
	}
	// A hub from before the list only has the number.
	e := newAnnEnv(t, "owner")
	e.hop.member = func(sub string) (int, string) {
		return 200, `{"ok":true,"data":{"profile":{"sub":"28","username":"sari","status":"active"},"counts":{"api_tokens":4},"sessions":{"count":0}}}`
	}
	if _, page := e.get(t, "/users/28?tab=content"); !strings.Contains(page, "API keys") || !strings.Contains(page, ">4<") {
		t.Error("the number of an older HOP ID is not shown")
	}
}

// The dialog names what stops working, BioHop's key included.
func TestRevokeDialogSaysWhatStops(t *testing.T) {
	e := newAnnEnv(t, "owner")
	_, page := e.get(t, "/users/26")
	for _, want := range []string{"Scripts, ShareX and other tools", "BioHop makes a new one when it needs it"} {
		if !strings.Contains(page, want) {
			t.Errorf("the dialog lacks %q", want)
		}
	}
}

// HOP ID lets only the owner suspend, activate or delete somebody who holds a role, so an admin gets no button that can
// only fail, and a posted form is answered with the reason.
func TestAdminSeesNoButtonThatHopIdRefuses(t *testing.T) {
	for role, sees := range map[string]bool{"admin": false, "owner": true} {
		e := newAnnEnv(t, role)
		e.hop.member = func(sub string) (int, string) {
			return 200, `{"ok":true,"data":{"profile":{"sub":"` + sub + `","username":"sari","status":"active"},"counts":{},"roles":["moderator"]}}`
		}
		e.hop.users = func(url.Values) string {
			return `{"ok":true,"data":[{"sub":"28","username":"sari","status":"active","roles":["moderator"],"verified":true}],"page":{"next":null,"total":1}}`
		}
		for _, path := range []string{"/users/28", "/users"} {
			_, page := e.get(t, path)
			if strings.Contains(page, `name="action" value="suspend"`) != sees {
				t.Errorf("%s as %s: suspend shown = %t", path, role, !sees)
			}
			if !strings.Contains(page, `name="action" value="revoke_sessions"`) {
				t.Errorf("%s as %s lacks signing out everywhere", path, role)
			}
		}
	}
	e := newAnnEnv(t, "admin")
	e.hop.member = func(sub string) (int, string) {
		return 200, `{"ok":true,"data":{"profile":{"sub":"` + sub + `","username":"sari","status":"active"},"counts":{},"roles":["moderator"]}}`
	}
	_, loc, _ := e.post(t, "/users/28/actions", url.Values{"action": {"suspend"}, "reason": {"spam"}, "ack": {"yes"}})
	if _, page := e.get(t, loc); !strings.Contains(page, "only the owner can suspend") {
		t.Error("the refusal does not say why")
	}
}

// An admin of an app without content and reports has no such links in the menu; both pages would be a 404.
func TestMenuLeavesOutPagesTheAppDoesNotHave(t *testing.T) {
	e := newAnnEnv(t, "admin:pixelhop")
	waitRegistrySynced(t, e.a, e.hop)
	has := func(page string) bool {
		return strings.Contains(page, `href="/content"`) || strings.Contains(page, `href="/reports"`)
	}
	e.a.manifests.Lock()
	e.a.manifests.m = map[string]*Manifest{"pixelhop": {App: "pixelhop"}}
	e.a.manifests.Unlock()
	if _, page := e.get(t, "/me"); has(page) {
		t.Error("the menu links to pages the app does not have")
	}
	e.a.manifests.Lock()
	delete(e.a.manifests.m, "pixelhop")
	e.a.manifests.Unlock()
	if _, page := e.get(t, "/me"); !has(page) {
		t.Error("the links go missing while nobody knows what the app has")
	}
}

// A key made before permissions existed names none, and HOP ID lets it do everything with links and bio pages. An empty
// cell would read as a key that may do nothing.
func TestKeyWithoutPermissionsSaysWhatItMayDo(t *testing.T) {
	for name, scopes := range map[string]string{"none": `null`, "empty": `[]`, "star": `["*"]`} {
		e := newAnnEnv(t, "owner")
		e.hop.member = func(sub string) (int, string) {
			return 200, `{"ok":true,"data":{"profile":{"sub":"` + sub + `","username":"rani","status":"active"},"counts":{"api_tokens":1},"roles":[],
				"tokens":[{"id":"1","name":"old script","service":null,"scopes":` + scopes + `,"expires_at":null,"last_used_at":null,"created_at":"2026-01-01T00:00:00Z"}]}}`
		}
		if _, page := e.get(t, "/users/28?tab=sessions"); !strings.Contains(page, "All links and bio pages") {
			t.Errorf("%s: the page does not say what the key may do", name)
		}
	}
}

// A release is built with its tag, "v1.4.0"; the foot of the page used to put another v before it.
func TestFootShowsTheVersionOnce(t *testing.T) {
	e := newAnnEnv(t, "owner")
	e.a.cfg.Version = "v1.4.0"
	if _, page := e.get(t, "/me"); strings.Contains(page, "vv1.4.0") || !strings.Contains(page, "· v1.4.0</footer>") {
		t.Error("the foot does not show the version as v1.4.0")
	}
}
