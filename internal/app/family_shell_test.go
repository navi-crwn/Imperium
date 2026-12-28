package app

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/navi-crwn/imperium/internal/db"
)

// The side menu names the jobs in the order of the plan, and no longer lists every app.
func TestMenuNamesTheJobs(t *testing.T) {
	_, _, c, base := ownerApp(t)
	page := mustGet(t, c, base+"/")
	side := page[strings.Index(page, `<aside class="side"`):strings.Index(page, `</aside>`)]
	last := -1
	for _, want := range []string{"Today", "People", "Content", "Reports", "Announcements", "Apps", "Problems", "Feedback", "Activity log"} {
		i := strings.Index(side, `<span class="name">`+want+`</span>`)
		if i < 0 {
			t.Fatalf("menu lacks %q", want)
		}
		if i < last {
			t.Errorf("%q is out of order", want)
		}
		last = i
	}
	if strings.Contains(side, `href="/apps/linkhop"`) {
		t.Error("the menu still lists the apps one by one")
	}
	if !strings.Contains(side, `name="palette" value="mist"`) {
		t.Error("the menu has no colour picker")
	}
}

// The colour set is stored like the hub's (cookie hop_palette) and set on <html>.
func TestPaletteIsStoredAndApplied(t *testing.T) {
	_, _, c, base := ownerApp(t)
	res, err := c.PostForm(base+"/prefs", url.Values{"palette": {"sand"}, "next": {"/"}})
	if err != nil {
		t.Fatal(err)
	}
	if page := body(res); !strings.Contains(page, `data-palette="sand"`) {
		t.Fatal("the chosen colour set is not on the page")
	}
	res, _ = c.PostForm(base+"/prefs", url.Values{"palette": {"classic"}, "next": {"/"}})
	if page := body(res); strings.Contains(page, `data-palette=`) {
		t.Fatal("Classic must clear the colour set")
	}
}

// Statuses and roles show as words, never as keys, and app admin roles read "LinkHop admin".
func TestLabelsAreWords(t *testing.T) {
	if got := keyLabel("en", "admin:linkhop"); got != "LinkHop admin" {
		t.Errorf("admin:linkhop = %q", got)
	}
	if got := keyLabel("id", "suspended"); got != "Ditangguhkan" {
		t.Errorf("suspended in Indonesian = %q", got)
	}
	_, _, c, base := ownerApp(t)
	page := mustGet(t, c, base+"/users")
	if strings.Contains(page, `chip active">active<`) || strings.Contains(page, `>suspended</span>`) {
		t.Error("the user list still shows raw status keys")
	}
}

// The activity log reads as sentences; the raw key and the JSON are in a fold for the owner only.
func TestActivityLogIsSentences(t *testing.T) {
	e := db.Audit{Action: "user.suspend", Target: "5:adi", Detail: map[string]any{"reason": "spam"}}
	if got := auditText("en", e); got != "Suspend adi — spam" {
		t.Errorf("auditText = %q", got)
	}
	if got := auditText("en", db.Audit{Action: "settings.update", App: "linkhop"}); got != "Changed LinkHop settings" {
		t.Errorf("settings line = %q", got)
	}
	_, _, c, base := ownerApp(t)
	page := mustGet(t, c, base+"/audit")
	if !strings.Contains(page, "Signed in") {
		t.Error("the sign-in is not written as a sentence")
	}
	if strings.Contains(page, `<span class="chip">login</span>`) {
		t.Error("the raw action key is still a chip")
	}
}

// Today starts with one "Needs attention" row that links to the lists.
func TestTodayHasANeedsAttentionRow(t *testing.T) {
	l := "en"
	got := needsAttention(l, 3, 2, 0, []Health{{Known: true, OK: false}, {Known: true, OK: true}})
	if len(got) != 3 || got[0].Href != "/reports" || got[1].Href != "/feedback" || got[2].Href != "/apps" {
		t.Fatalf("needsAttention = %+v", got)
	}
	if g := greeting(l, "rani", time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)); g != "Good morning, rani" {
		t.Errorf("greeting = %q", g)
	}
	_, _, c, base := ownerApp(t)
	page := mustGet(t, c, base+"/")
	if !strings.Contains(page, `class="todo"`) || !strings.Contains(page, "Needs attention") {
		t.Error("Today has no Needs attention row")
	}
}

// reportsApp registers an app with an admin API whose queue holds one open report, and records the actions.
func reportsApp(t *testing.T, a *App, hop *fakeHop, slug, name, when string, posted *[]string) {
	t.Helper()
	waitRegistrySynced(t, a, hop)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/hop/health":
			_, _ = w.Write([]byte(`{"ok":true,"data":{"version":"1"}}`))
		case r.URL.Path == "/hop/manifest":
			_, _ = w.Write([]byte(`{"ok":true,"data":{"app":"` + slug + `","capabilities":["admin_api","reports"],"content_types":[{"type":"note","label":"Notes"}],"actions":{"report":["dismiss","delete"]}}}`))
		case r.URL.Path == "/hop/reports":
			_, _ = w.Write([]byte(`{"ok":true,"data":[{"id":"7","kind":"note","subject":{"type":"note","id":"42"},"reason":"spam from ` + slug + `","status":"open","created_at":"` + when + `"}]}`))
		case r.Method == "POST":
			*posted = append(*posted, slug+" "+r.URL.Path)
			_, _ = w.Write([]byte(`{"ok":true,"data":{}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	ap := &db.App{Slug: slug, Name: name, URL: srv.URL, Prefix: "/hop", Status: "active", Capabilities: []string{"admin_api"}, Secret: "rp-secret-that-is-long-enough-1234567890"}
	if err := a.db.UpsertApp(t.Context(), ap); err != nil {
		t.Fatal(err)
	}
}

// Reports gathers every app's open reports in one queue, newest first; an action goes back to the queue.
func TestReportsQueueAcrossApps(t *testing.T) {
	hop, a, c, base := ownerApp(t)
	var posted []string
	reportsApp(t, a, hop, "onehop", "OneHop", "2026-01-01T10:00:00Z", &posted)
	reportsApp(t, a, hop, "twohop", "TwoHop", "2026-01-02T10:00:00Z", &posted)
	page := mustGet(t, c, base+"/reports")
	i, j := strings.Index(page, "spam from twohop"), strings.Index(page, "spam from onehop")
	if i < 0 || j < 0 {
		t.Fatalf("the queue lacks a report of one of the apps")
	}
	if i > j {
		t.Error("the queue is not newest first")
	}
	if !strings.Contains(page, `href="/apps/onehop/content/note/42"`) {
		t.Error("the subject is not a link to the item")
	}
	if !strings.Contains(page, tl("en", "rsn.spam")) || !strings.Contains(page, "Keep it (close report)") {
		t.Error("the queue's dialogs lack quick reasons or the plain Keep wording")
	}
	cl := *c
	cl.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := cl.PostForm(base+"/apps/onehop/reports/7/actions", url.Values{"action": {"dismiss"}, "kind": {"note"}, "reason": {"fine"}, "ack": {"yes"}, "next": {"/reports"}})
	if err != nil {
		t.Fatal(err)
	}
	body(res)
	if loc := res.Header.Get("Location"); loc != "/reports" {
		t.Errorf("after an action from the queue the reader lands on %q", loc)
	}
	if len(posted) != 1 || !strings.HasPrefix(posted[0], "onehop ") {
		t.Errorf("posted = %v", posted)
	}
	if got := mustGet(t, c, base+"/reports?app=twohop"); strings.Contains(got, "spam from onehop") {
		t.Error("the app filter does not filter")
	}
}

// Dialogs open with a sentence that says what will happen, offer quick reasons, and the button says the action.
func TestDialogsSayWhatHappens(t *testing.T) {
	if got := dlgWhat("en", "suspend", "@adi"); !strings.HasPrefix(got, "@adi can't sign in") {
		t.Errorf("dlgWhat suspend = %q", got)
	}
	if got := dlgWhat("en", "nosuch", "x"); got != tl("en", "dlg.what.generic") {
		t.Errorf("unknown action = %q", got)
	}
	_, _, c, base := ownerApp(t)
	page := mustGet(t, c, base+"/users")
	if !strings.Contains(page, `class="dlg-what"`) || !strings.Contains(page, `data-reason-fill="Spam"`) {
		t.Error("the user dialogs lack the sentence or the quick reasons")
	}
	if strings.Contains(page, `type="submit">`+tl("en", "act.confirm")+`</button>`) {
		t.Error("a dialog button still says a generic word instead of the action")
	}
}

// Extension actions are one button and one dialog each; Release asks for the name and builds the path.
func TestExtensionActionsAreOneDialogEach(t *testing.T) {
	a, srv, calls := namesExtSetup(t)
	_ = a
	c := client(t)
	body(login(t, c, srv))
	page := body(bulkGet(t, c, srv.URL+"/apps/linkhop/x/ip"))
	for _, id := range []string{"dlg-0-x-ip-ban", "dlg-0-x-ip-unban", "dlg-0-x-ip-unwatch"} {
		if !strings.Contains(page, `id="`+id+`"`) {
			t.Errorf("no dialog %s", id)
		}
	}
	if strings.Contains(page, `name="path"`) || strings.Contains(page, "run-action") {
		t.Error("the free-form action form with a sub-path is still there")
	}
	res, _ := c.PostForm(srv.URL+"/apps/linkhop/x/names/actions", url.Values{"action": {"release"}, "p_slug": {"bad-slug"}, "ack": {"yes"}, "reason": {"appeal"}})
	body(res)
	if len(*calls) != 1 || (*calls)[0]["path"] != "/api/hop/x/names/holds/bad-slug/actions" {
		t.Fatalf("release by name: calls = %+v", *calls)
	}
}

// People: filters apply on change (no OK button with JavaScript), the pager is at the top and the bottom, dates
// are relative, and the list carries column names for the phone cards.
func TestPeopleListIsFriendly(t *testing.T) {
	_, _, c, base := ownerApp(t)
	page := mustGet(t, c, base+"/users")
	for _, want := range []string{`data-autosubmit`, `class="btn nojs-only"`, `data-label="`, `table class="fit list cards"`} {
		if !strings.Contains(page, want) {
			t.Errorf("user list lacks %s", want)
		}
	}
	if got := string(relText("en", time.Now().Add(-50*time.Hour).UTC().Format(time.RFC3339))); !strings.Contains(got, "2 days ago") || !strings.Contains(got, "data-rel") {
		t.Errorf("relative date = %s", got)
	}
	if strings.Count(page, `class="pager`) == 1 {
		t.Error("the pager is only at one end")
	}
}

// The footer is plain: no doors, no version for anyone but the owner.
func TestFooterIsPlain(t *testing.T) {
	_, _, c, base := ownerApp(t)
	page := mustGet(t, c, base+"/")
	if strings.Contains(page, "Tailscale") {
		t.Error("the footer still talks about doors")
	}
	if !strings.Contains(page, "Every change you make is recorded.") {
		t.Error("the plain footer is missing")
	}
}

// Every content list has a Status choice (never a box to guess "disabled" in), and content
// types and statuses are in the reader's language.
func TestContentStatusIsAChoiceInTheReadersLanguage(t *testing.T) {
	if got := contentStatuses([]row{{Status: "phishing"}}, "odd"); !contains(got, "live") || !contains(got, "phishing") || !contains(got, "odd") {
		t.Errorf("contentStatuses = %v", got)
	}
	if got := typeLabel("id", "image", &ContentType{Label: "Images"}); got != "Gambar" {
		t.Errorf("image in Indonesian = %q", got)
	}
	hop, a, c, base := ownerApp(t)
	waitRegistrySynced(t, a, hop)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hop/manifest":
			_, _ = w.Write([]byte(`{"ok":true,"data":{"app":"texthop","capabilities":["admin_api"],"content_types":[{"type":"link","label":"Links","actions":["disable"]}]}}`))
		case "/hop/content":
			_, _ = w.Write([]byte(`{"ok":true,"data":[{"id":"1","title":"a","status":"phishing"}]}`))
		default:
			_, _ = w.Write([]byte(`{"ok":true,"data":{}}`))
		}
	}))
	t.Cleanup(srv.Close)
	if err := a.db.UpsertApp(t.Context(), &db.App{Slug: "texthop", Name: "TextHop", URL: srv.URL, Prefix: "/hop", Status: "active", Capabilities: []string{"admin_api"}, Secret: "tx-secret-that-is-long-enough-1234567890"}); err != nil {
		t.Fatal(err)
	}
	page := mustGet(t, c, base+"/apps/texthop/content")
	if strings.Contains(page, `type="text" name="status"`) || !strings.Contains(page, `<select id="f-status" name="status">`) || !strings.Contains(page, `>Phishing</option>`) {
		t.Error("a content list without a status list from the app still has a text box for Status")
	}
}

// Extension tables leave out the internal id column; ISO times read as dates.
func TestExtensionTablesAreReadable(t *testing.T) {
	got := tables("en", map[string]any{"bans": []any{map[string]any{"id": 1.0, "ip": "203.0.113.9", "created_at": "2026-12-23T00:00:00Z"}}})
	if len(got) != 1 || contains(got[0].Cols, "id") {
		t.Fatalf("tables = %+v", got)
	}
	for _, v := range got[0].Rows[0] {
		if strings.Contains(v, "T00:00:00Z") {
			t.Errorf("raw ISO time %q", v)
		}
	}
}

// Words that came through raw in Indonesian are translated.
func TestIndonesianLeftovers(t *testing.T) {
	for k, want := range map[string]string{"dash.title": "Ringkasan", "lbl.last_attempt_at": "Percobaan terakhir"} {
		if got := tl("id", k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if got := keyLabel("id", "flag"); got != "Ditandai otomatis" {
		t.Errorf("flag = %q", got)
	}
}
