package app

import (
	"fmt"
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
