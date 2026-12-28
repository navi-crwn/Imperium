package app

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/navi-crwn/imperium/internal/db"
	"github.com/navi-crwn/imperium/internal/fakehub"
)

// deploy/imperium.env.example promises the alias on every screen, audit row and alert. HOP ID names the actor of a line
// as "26:rani", and writes the name into some activity lines: those showed the real one.
func TestAliasCoversActorsNotesAndActivity(t *testing.T) {
	e := newAnnEnv(t, "owner")
	id := strconv.Itoa(e.hop.ann.Seed(fakehub.Row{Title: "Notice", Body: "b", Level: "info", Author: "26:rani"}))
	e.hop.audit = func(url.Values) string {
		return `{"ok":true,"data":[{"created_at":"2026-10-21T10:00:00Z","actor":"26:rani","app_slug":"imperium","action":"link.disable","target_type":"link","target_id":"1","reason":"asked by Rani, r@x"},
			{"created_at":"2026-10-21T10:00:00Z","actor":"9:tirani","app_slug":"imperium","action":"link.disable","target_type":"link","target_id":"2"}]}`
	}
	e.hop.member = func(string) (int, string) {
		return 200, `{"ok":true,"data":{"profile":{"sub":"30","username":"rani","name":"Rani","email":"r@x","status":"active"},"roles":[],
			"activity":[{"at":"2026-10-21T10:00:00Z","action":"login","model":"User","description":"rani signed in"}],
			"notes":[{"created_at":"2026-10-21T10:00:00Z","author":"26:rani","text":"called rani back"}]}}`
	}
	pages := []string{"/announcements/" + id, "/audit?tab=hop", "/users/30?tab=activity"}
	for _, path := range pages { // without an alias they do name the person
		if code, b := e.get(t, path); code != 200 || !strings.Contains(b, "@rani") || strings.Contains(b, "26:rani<") {
			t.Fatalf("control: GET %s: %d, or the actor is not shown as @rani", path, code)
		}
	}
	e.a.cfg.Aliases = envAliasesFrom("rani=superadmin,r@x=superadmin")
	for _, path := range pages {
		_, b := e.get(t, path)
		for _, leak := range []string{"@rani", ":rani", "rani signed", "called rani", "by Rani", "r@x"} {
			if strings.Contains(b, leak) {
				t.Errorf("GET %s shows %q", path, leak)
			}
		}
		if !strings.Contains(b, "superadmin") {
			t.Errorf("GET %s does not show the alias", path)
		}
	}
	if _, b := e.get(t, "/audit?tab=hop"); !strings.Contains(b, "@tirani") {
		t.Error("another name that ends the same way is changed too")
	}

	// The dialog asks for the name on the page. HOP ID gets the real one, the log here does not.
	e.post(t, "/users/26/actions", url.Values{"action": {"delete"}, "reason": {"left"}, "ack": {"yes"}, "confirm": {"@superadmin"}})
	if n := len(e.hop.actions); n != 1 || str(e.hop.actions[0]["params"].(map[string]any)["confirm"]) != "@rani" {
		t.Errorf("delete with the name on the page: HOP ID got %v", e.hop.actions)
	}
	if _, b := e.get(t, "/audit"); strings.Contains(b, "@rani") {
		t.Error("the activity log has the real name")
	}
	// A reason somebody typed, and lines from before the alias was set.
	e.a.db.AddAudit(t.Context(), &db.Audit{ActorSub: "26", ActorName: "rani", Action: "user.suspend", Target: "9:tirani", Detail: map[string]any{"reason": "Rani asked for it, see r@x", "changes": map[string]any{"mail": []any{"r@x", "tirani@x"}}}, OK: true})
	_, b := e.get(t, "/audit")
	for _, leak := range []string{"Rani asked", "r@x,", "r@x ", "@rani", "&#34;r@x&#34;"} {
		if strings.Contains(b, leak) {
			t.Errorf("the activity log shows %q", leak)
		}
	}
	if !strings.Contains(b, "superadmin asked for it") || !strings.Contains(b, "tirani") {
		t.Error("the activity log lost the line or somebody else's name")
	}
}
