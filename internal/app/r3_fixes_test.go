package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/navi-crwn/imperium/internal/db"
	"github.com/navi-crwn/imperium/internal/fakehub"
)

// IMP2-01: a sign-in, a sign-out and a registry sync that worked are written as done, not as failures,
// and the activity log says so in words.
func TestAuditMarksSuccessfulSessionEventsDone(t *testing.T) {
	hop := newFakeHop(t)
	a, srv := newApp(t, hop)
	defer srv.Close()
	hop.ticket = map[string]any{"sub": "1", "username": "boss", "name": "Boss", "email": "b@x", "roles": []string{"owner"}, "mfa": true, "status": "active"}
	c := client(t)
	body(login(t, c, srv))
	res, err := c.PostForm(srv.URL+"/apps/sync", nil)
	if err != nil {
		t.Fatal(err)
	}
	body(res)
	for _, act := range []string{"login", "apps.sync"} {
		if row := lastAudit(t, a, act); !row.OK {
			t.Errorf("%s audit row has OK=false, want true", act)
		}
	}
	page := mustGet(t, c, srv.URL+"/audit")
	if strings.Contains(page, `chip suspended">login`) {
		t.Error("a successful sign-in is still painted as a failure")
	}
	if !strings.Contains(page, tl("en", "audit.done")) {
		t.Errorf("the activity log does not say %q for a successful row", tl("en", "audit.done"))
	}
	res, err = c.PostForm(srv.URL+"/logout", nil)
	if err != nil {
		t.Fatal(err)
	}
	body(res)
	if row := lastAudit(t, a, "logout"); !row.OK {
		t.Error("logout audit row has OK=false, want true")
	}
}

// ownerApp signs an owner in and returns the client and the server, for the page tests below.
func ownerApp(t *testing.T) (*fakeHop, *App, *http.Client, string) {
	t.Helper()
	hop := newFakeHop(t)
	a, srv := newApp(t, hop)
	t.Cleanup(srv.Close)
	hop.ticket = map[string]any{"sub": "1", "username": "boss", "name": "Boss", "email": "b@x", "roles": []string{"owner"}, "mfa": true, "status": "active"}
	c := client(t)
	body(login(t, c, srv))
	return hop, a, c, srv.URL
}

// IMP2-02: Visit and Copy link sit in a cell of their own, not inside the clipped ("cut") title cell.
func TestVisitButtonsHaveTheirOwnColumn(t *testing.T) {
	_, _, c, base := ownerApp(t)
	page := mustGet(t, c, base+"/apps/pixelhop/content")
	i := strings.Index(page, `class="visit-links"`)
	if i < 0 {
		t.Fatal("no Visit / Copy link on the content row")
	}
	td := page[strings.LastIndex(page[:i], "<td"):i]
	if strings.Contains(td, "cut") {
		t.Fatalf("Visit / Copy link is inside a clipped cell: %s", td)
	}
	if !strings.Contains(td, "w-visit") {
		t.Fatalf("Visit / Copy link is not in its own column: %s", td)
	}
}

// IMP2-06: thousands follow the language: 1,532 in English, 1.532 in Indonesian.
func TestNumbersFollowTheLanguage(t *testing.T) {
	for l, want := range map[string]string{"en": "1,532", "id": "1.532", "de": "1.532", "ja": "1,532", "en ": "1,532"} {
		if got := humanIntL(strings.TrimSpace(l), 1532); got != want {
			t.Errorf("%s: %q, want %q", l, got, want)
		}
	}
	if got := humanIntL("en", 1234567); got != "1,234,567" {
		t.Errorf("en millions: %q", got)
	}
	if got := humanIntL("en", 999); got != "999" {
		t.Errorf("en small: %q", got)
	}
}

// extraApp registers an app in Imperium's registry, served by its own small server: with the admin API it
// answers /hop/health and /hop/manifest with the given manifest; without it, it is a plain registry entry.
func extraApp(t *testing.T, a *App, hop *fakeHop, slug, name string, adminAPI bool, manifest string) *db.App {
	t.Helper()
	waitRegistrySynced(t, a, hop)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hop/health":
			_, _ = w.Write([]byte(`{"ok":true,"data":{"version":"1.0.0","db":"ok"}}`))
		case "/hop/manifest":
			_, _ = w.Write([]byte(`{"ok":true,"data":` + manifest + `}`))
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
			_, _ = w.Write([]byte(`{"ok":false,"error":"http_405"}`))
		}
	}))
	t.Cleanup(srv.Close)
	ap := &db.App{Slug: slug, Name: name, URL: srv.URL, Prefix: "/hop", Status: "active"}
	if adminAPI {
		ap.Capabilities, ap.Secret = []string{"admin_api", "zero_knowledge"}, "zk-secret-that-is-long-enough-1234567890"
	} else {
		ap.URL, ap.Capabilities = "http://127.0.0.1:9", []string{"account_api"}
	}
	if err := a.db.UpsertApp(t.Context(), ap); err != nil {
		t.Fatal(err)
	}
	return ap
}

// IMP2-03: an app whose manifest declares no content, reports or settings is not offered those pages, and asking
// for them anyway is a plain 404, not a raw "http_405".
func TestAppsOfferOnlyTheModulesAnAppHas(t *testing.T) {
	hop, a, c, base := ownerApp(t)
	extraApp(t, a, hop, "zkhop", "ZkHop", true, `{"app":"zkhop","name":"ZkHop","capabilities":["admin_api","zero_knowledge"]}`)
	page := mustGet(t, c, base+"/apps")
	for _, bad := range []string{`/apps/zkhop/content"`, `/apps/zkhop/reports"`, `/apps/zkhop/settings"`} {
		if strings.Contains(page, bad) {
			t.Errorf("Apps links %s for an app without that page", bad)
		}
	}
	if !strings.Contains(page, `href="/apps/zkhop"`) {
		t.Error("Apps has no overview link for ZkHop")
	}
	for _, p := range []string{"/apps/zkhop/content", "/apps/zkhop/reports", "/apps/zkhop/settings", "/apps/pixelhop/x/nope"} {
		res, err := c.Get(base + p)
		if err != nil {
			t.Fatal(err)
		}
		b := body(res)
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s: %d, want 404", p, res.StatusCode)
		}
		if strings.Contains(b, "Run an action") || !strings.Contains(b, "doesn&#39;t offer this page") {
			t.Errorf("GET %s does not say in words that the app has no such page", p)
		}
	}
	res, err := c.PostForm(base+"/apps/zkhop/settings", url.Values{"s_x": {"1"}})
	if err != nil {
		t.Fatal(err)
	}
	body(res)
	if res.StatusCode != http.StatusNotFound {
		t.Errorf("POST settings of an app without settings: %d, want 404", res.StatusCode)
	}
}

// IMP2-04: an app without the admin API has one page, reached the same way from the home tile and the side menu,
// that says in words that it can't be managed and whether it is up; the raw Go error is not on the home page.
func TestAppWithoutAdminAPIHasAPlainPage(t *testing.T) {
	hop, a, _, base := ownerApp(t)
	extraApp(t, a, hop, "remotehop", "RemoteHop", false, "")
	// An admin, not the owner: the owner alone gets the raw reason in a tooltip.
	hop.ticket = map[string]any{"sub": "5", "username": "adi", "name": "Adi", "email": "a@x", "roles": []string{"admin"}, "mfa": true, "status": "active"}
	c := client(t)
	body(login(t, c, &httptest.Server{URL: base}))
	home := mustGet(t, c, base+"/")
	if strings.Contains(home, "dial tcp") || strings.Contains(home, "connection refused") {
		t.Error("the home tile shows a raw network error")
	}
	if !strings.Contains(home, "Can&#39;t be reached since") {
		t.Error("the home tile does not say in words that RemoteHop is offline")
	}
	if !strings.Contains(home, `href="/apps/remotehop"`) {
		t.Error("tile or side menu does not link to the app's own page")
	}
	if strings.Contains(home, `href="/apps" `) {
		t.Error("the side menu still sends RemoteHop to the app list")
	}
	res, err := c.Get(base + "/apps/remotehop")
	if err != nil {
		t.Fatal(err)
	}
	b := body(res)
	if res.StatusCode != 200 || !strings.Contains(b, "can&#39;t be managed from Imperium") || strings.Contains(b, "unknown app or no admin API") {
		t.Errorf("RemoteHop page: %d, does not explain itself", res.StatusCode)
	}
}

// IMP2-05: the first row of Apps is HOP ID, linked to HOP ID's own page; LinkHop is listed once.
func TestAppsListsHopIDUnderItsOwnName(t *testing.T) {
	_, _, c, base := ownerApp(t)
	page := mustGet(t, c, base+"/apps")
	if !strings.Contains(page, `<a href="/apps/hub">HOP ID (accounts)</a>`) {
		t.Error("Apps does not list HOP ID under its own name, linked to /apps/hub")
	}
	if n := strings.Count(page, ">LinkHop</a>"); n != 1 {
		t.Errorf("LinkHop is listed %d times, want once", n)
	}
}

// IMP-10: pages that fail answer with a real status and a sentence; the raw code is for the owner's fold only.
func TestErrorPagesHaveAStatusAndASentence(t *testing.T) {
	hop, _, c, base := ownerApp(t)
	res, err := c.Get(base + "/apps/nosuchapp")
	if err != nil {
		t.Fatal(err)
	}
	if b := body(res); res.StatusCode != 404 || strings.Contains(b, "unknown app or no admin API") {
		t.Errorf("unknown app: %d", res.StatusCode)
	}
	hop.ann.FailWith(&fakehub.ErrSpec{Status: 404, Code: "not_found"})
	res, err = c.Get(base + "/announcements/99")
	if err != nil {
		t.Fatal(err)
	}
	b := body(res)
	if res.StatusCode != 404 || !strings.Contains(b, "doesn&#39;t exist any more") || !strings.Contains(b, "Technical details") {
		t.Errorf("missing announcement: %d, want 404 with a sentence and the owner's technical fold", res.StatusCode)
	}
	// An admin who is not the owner sees the sentence without the raw code.
	hop.ticket = map[string]any{"sub": "5", "username": "adi", "name": "Adi", "email": "a@x", "roles": []string{"admin"}, "mfa": true, "status": "active"}
	c2 := client(t)
	body(login(t, c2, &httptest.Server{URL: base}))
	b = mustGet(t, c2, base+"/announcements/99")
	if strings.Contains(b, "not_found") || strings.Contains(b, "Technical details") {
		t.Error("a non-owner sees the raw error code")
	}
}

// IMP2-07: an unconfirmed email is said in the Status column, outside the clipped email cell.
func TestUnconfirmedEmailIsInTheStatusColumn(t *testing.T) {
	hop := newFakeHop(t)
	a, srv := newApp(t, hop)
	defer srv.Close()
	r := httptest.NewRequest("GET", "/users", nil)
	r = r.WithContext(context.WithValue(r.Context(), ctxSession, &db.Session{Sub: "1", Username: "boss", Roles: []string{"owner"}}))
	p := a.usersPage(r, []userRow{{Sub: "9", Username: "rani", Email: "rani1@example.test", Status: "active", Verified: false}}, "", "", nil)
	cells := p.Rows[0].Cells
	for _, c := range cells {
		if strings.Contains(c.Class, "cut") && strings.Contains(string(c.HTML), "chip") {
			t.Errorf("a chip sits in a clipped cell: %s", c.HTML)
		}
	}
	if !strings.Contains(string(cells[3].HTML), "Email not confirmed") {
		t.Errorf("status cell %q does not say the email is not confirmed", cells[3].HTML)
	}
}

// IMP2-10: telling a moderator they can't save is a neutral note, not the green "Done" banner.
func TestReadOnlySettingsNoteIsNeutral(t *testing.T) {
	hop := newFakeHop(t)
	_, srv := newApp(t, hop)
	defer srv.Close()
	hop.ticket = map[string]any{"sub": "3", "username": "dewi", "name": "Dewi", "email": "d@x", "roles": []string{"moderator"}, "mfa": true, "status": "active"}
	c := client(t)
	body(login(t, c, srv))
	page := mustGet(t, c, srv.URL+"/apps/pixelhop/settings")
	if strings.Contains(page, `<p class="flash">`+tl("en", "settings.only_admin")) {
		t.Error("the read-only notice uses the success banner")
	}
	if !strings.Contains(page, `class="note"`) {
		t.Error("the read-only notice is not a neutral note")
	}
}

// IMP-14: the item page leaves out what is already shown or empty, keeps the uploader's address for admins, and a
// local install may show the http previews of apps on the same machine.
func TestItemPageSkipsDuplicatesEmptiesAndIPForModerators(t *testing.T) {
	hop := newFakeHop(t)
	a, srv := newApp(t, hop)
	defer srv.Close()
	it := row{ID: "img1", Type: "image", Title: "cat.jpg", Status: "live", Created: "2026-10-21T10:00:00Z",
		Extra: map[string]any{"actions": []any{"hide"}, "created": "2026-10-21T10:00:00Z", "note": nil, "tags": []any{}, "uploader_ip": "203.0.113.9", "width": 640.0}}
	m := &Manifest{ContentTypes: []ContentType{{Type: "image", Actions: []string{"hide"}}}}
	for role, wantIP := range map[string]bool{"moderator": false, "admin": true} {
		r := httptest.NewRequest("GET", "/apps/pixelhop/content/image/img1", nil)
		r = r.WithContext(context.WithValue(r.Context(), ctxSession, &db.Session{Sub: "1", Username: "x", Roles: []string{role}}))
		d := a.itemDetailPage(r, &db.App{Slug: "pixelhop", Name: "PixelHop"}, m, "image", "img1", it, "", true)
		var keys []string
		for _, kv := range d.Sections[0].KV {
			keys = append(keys, kv.K)
		}
		all := strings.Join(keys, "|")
		for _, bad := range []string{"Actions", "Note", "Tags"} {
			if strings.Contains(all, bad) {
				t.Errorf("%s: item page still lists %q (%s)", role, bad, all)
			}
		}
		if strings.Count(all, "Created") > 1 {
			t.Errorf("%s: Created is listed twice (%s)", role, all)
		}
		if got := strings.Contains(all, "Uploader ip") || strings.Contains(all, "IP"); got != wantIP {
			t.Errorf("%s: uploader IP shown=%v, want %v (%s)", role, got, wantIP, all)
		}
	}
	res, err := http.Get(srv.URL + "/login")
	if err != nil {
		t.Fatal(err)
	}
	body(res)
	if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "img-src 'self' https: data: http://localhost:*") {
		t.Errorf("a local http install blocks http previews: %s", csp)
	}
	a.cfg.Secure = true
	res, _ = http.Get(srv.URL + "/login")
	body(res)
	if csp := res.Header.Get("Content-Security-Policy"); strings.Contains(csp, "http://localhost") {
		t.Errorf("a secure install allows http images: %s", csp)
	}
}

// IMP-04: HOP ID's role=owner filter misses the owner named by SUPERADMIN_EMAIL; Imperium finds them in the
// unfiltered list instead of saying "Nothing matches".
func TestOwnerRoleFilterFindsTheOwner(t *testing.T) {
	hop, _, c, base := ownerApp(t)
	hop.users = func(q url.Values) string {
		if q.Get("role") == "owner" {
			return `{"ok":true,"data":[],"page":{"next":null}}`
		}
		return `{"ok":true,"data":[{"sub":"2","username":"owner.test","name":"Owner","email":"o@x","status":"active","roles":["owner"],"verified":true},{"sub":"26","username":"rani","name":"Rani","email":"r@x","status":"active","roles":[],"verified":true}],"page":{"next":null}}`
	}
	page := mustGet(t, c, base+"/users?role=owner")
	if !strings.Contains(page, "@owner.test") {
		t.Error("role=owner does not list the owner")
	}
	if strings.Contains(page, "@rani") {
		t.Error("role=owner lists a person who is not an owner")
	}
}
