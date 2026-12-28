package app

import (
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/navi-crwn/imperium/cmd/imperium/webfs"
)

// searchEnv is a signed-in session with LinkHop (links, bio pages) and PixelHop (images, albums) both answering
// content lists, and every content or report action recorded.
type searchEnv struct {
	*annEnv
	mu      sync.Mutex
	queries []string
	posts   []map[string]any
}

func (e *searchEnv) recorded() []map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]map[string]any(nil), e.posts...)
}

func newSearchEnv(t *testing.T, roles ...string) *searchEnv {
	t.Helper()
	e := &searchEnv{annEnv: newAnnEnv(t, roles...)}
	hop := e.hop
	mux := hop.srv.Config.Handler.(*http.ServeMux)
	signedBy := func(sec string, h func(w http.ResponseWriter, r *http.Request, body []byte)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			if err := hop.nonces.Verify(r, b, "imperium", []string{sec}, time.Minute); err != nil {
				w.WriteHeader(401)
				return
			}
			h(w, r, b)
		}
	}
	record := func(w http.ResponseWriter, r *http.Request, b []byte) {
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		m["path"] = r.URL.Path
		e.mu.Lock()
		e.posts = append(e.posts, m)
		e.mu.Unlock()
		_, _ = w.Write([]byte(`{"ok":true,"data":{}}`))
	}
	mux.HandleFunc("GET /api/hop/manifest", signedBy(secret, func(w http.ResponseWriter, r *http.Request, _ []byte) {
		_, _ = w.Write([]byte(`{"ok":true,"data":{"app":"linkhop","name":"LinkHop","capabilities":["admin_api","reports","settings"],"content_types":[{"type":"link","label":"Links","actions":["disable","enable","delete","rescan"]},{"type":"bio","label":"Bio pages","actions":["unpublish","publish","delete"]}],"settings_schema":[{"key":"alerts.server_error_email","type":"string"}]}}`))
	}))
	mux.HandleFunc("GET /api/hop/content", signedBy(secret, func(w http.ResponseWriter, r *http.Request, _ []byte) {
		e.mu.Lock()
		e.queries = append(e.queries, r.URL.RawQuery)
		e.mu.Unlock()
		if r.URL.Query().Get("type") == "bio" {
			_, _ = w.Write([]byte(`{"ok":true,"data":[{"id":"7","type":"bio","title":"Rani bio","owner":{"sub":"26","username":"rani"},"status":"published","created_at":"2026-10-19T10:00:00Z","url":"https://hel.ink/b/rani"}],"page":{"next":null,"total":1}}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"data":[{"id":"9","type":"link","title":"/promo-spam","owner":{"sub":"26","username":"rani"},"status":"live","clicks":5,"created_at":"2026-10-22T00:00:00Z","url":"https://hel.ink/promo-spam"}],"page":{"next":null,"total":1}}`))
	}))
	mux.HandleFunc("GET /api/hop/settings", signedBy(secret, func(w http.ResponseWriter, r *http.Request, _ []byte) {
		_, _ = w.Write([]byte(`{"ok":true,"data":[{"key":"alerts.server_error_email","type":"string","value":"ops@example.test","description":"Email for server errors"},{"key":"turnstile","type":"bool","value":true,"readonly":true,"description":".env / config"},{"key":"seo.page_setting_0","type":"string","value":"x"},{"key":"guest_ttl_days","type":"int","value":30,"description":"Days a guest upload stays (PIXELHOP_GUEST_TTL_DAYS)"}]}`))
	}))
	mux.HandleFunc("POST /api/hop/content/{type}/{id}/actions", signedBy(secret, record))
	mux.HandleFunc("POST /api/hop/reports/{kind}/{id}/actions", signedBy(secret, record))
	hop.pxmux.HandleFunc("POST /hop/content/{type}/{id}/actions", signedBy(pxSecret, record))
	waitRegistrySynced(t, e.a, hop)
	return e
}

// dialogFor finds the dialog form of an action on a page: its address, action and hidden fields.
func dialogFor(t *testing.T, page, action string) (string, bool) {
	t.Helper()
	re := regexp.MustCompile(`<form method="post" action="([^"]+)">\s*<h2[^>]*>[^<]*(?:<span[^>]*>[^<]*</span>)?</h2><p class="dlg-what">[^<]*</p>\s*<input type="hidden" name="action" value="` + regexp.QuoteMeta(action) + `">`)
	m := re.FindStringSubmatch(page)
	if m == nil {
		return "", false
	}
	return m[1], true
}

func TestSearchFindsPeopleAndContentInEveryApp(t *testing.T) {
	e := newSearchEnv(t, "owner")
	code, page := e.get(t, "/search?q=promo")
	if code != 200 {
		t.Fatalf("search: %d", code)
	}
	for _, want := range []string{`data-group="people"`, `data-group="link"`, `data-group="bio"`, `data-group="image"`, "/promo-spam", "Rani bio", "cat.jpg", "@rani"} {
		if !strings.Contains(page, want) {
			t.Errorf("search results lack %q", want)
		}
	}
	// Groups follow the order people look for things in: people, links, bio pages, images.
	order := []int{strings.Index(page, `data-group="people"`), strings.Index(page, `data-group="link"`), strings.Index(page, `data-group="bio"`), strings.Index(page, `data-group="image"`)}
	for i := 1; i < len(order); i++ {
		if order[i] < order[i-1] {
			t.Errorf("groups out of order: %v", order)
		}
	}
	// Every content list was asked with the words searched for.
	e.mu.Lock()
	qs := strings.Join(e.queries, " ")
	e.mu.Unlock()
	if !strings.Contains(qs, "q=promo") || !strings.Contains(qs, "type=bio") || !strings.Contains(qs, "type=link") {
		t.Errorf("LinkHop was not searched: %s", qs)
	}
	e.hop.mu.Lock()
	pq := strings.Join(e.hop.contentQueries, " ")
	e.hop.mu.Unlock()
	if !strings.Contains(pq, "q=promo") {
		t.Errorf("PixelHop was not searched: %v", e.hop.contentQueries)
	}
	// The rows carry their own actions, each in its dialog: Suspend for the person, Disable for the link, Hide
	// for the image, Unpublish for the bio page, plus an Open link and a "See all" for the merged list.
	for action, url := range map[string]string{"suspend": "/users/26/actions", "disable": "/apps/linkhop/content/link/9/actions", "hide": "/apps/pixelhop/content/image/img1/actions", "unpublish": "/apps/linkhop/content/bio/7/actions"} {
		got, ok := dialogFor(t, page, action)
		if !ok || got != url {
			t.Errorf("no %s dialog posting to %s (got %q)", action, url, got)
		}
		if !strings.Contains(page, `data-dialog="`) {
			t.Error("no inline action buttons")
		}
	}
	for _, want := range []string{`href="/apps/linkhop/content/link/9" data-result`, `href="/content?q=promo&amp;type=link"`, `data-reason-fill=`, `name="target_label" value="/promo-spam"`} {
		if !strings.Contains(page, want) {
			t.Errorf("search results lack %q", want)
		}
	}
	// "Visit" and "Copy link" for an item with a public address.
	if !strings.Contains(page, `data-copy="https://hel.ink/promo-spam"`) {
		t.Error("no Copy link on the link row")
	}
}

func TestSearchActionsFollowTheRole(t *testing.T) {
	e := newSearchEnv(t, "moderator")
	_, page := e.get(t, "/search?q=promo")
	if _, ok := dialogFor(t, page, "suspend"); ok {
		t.Error("a moderator is offered Suspend; HOP ID accounts are for admins")
	}
	if _, ok := dialogFor(t, page, "disable"); !ok {
		t.Error("a moderator should be able to disable a link from the results")
	}
	// The owner's own account and other owners are never offered Suspend.
	e2 := newSearchEnv(t, "owner")
	e2.hop.users = func(url.Values) string {
		return `{"ok":true,"data":[{"sub":"26","username":"rani","status":"active","roles":["owner"]}]}`
	}
	_, page = e2.get(t, "/search?q=rani")
	if _, ok := dialogFor(t, page, "suspend"); ok {
		t.Error("an owner is offered for suspension")
	}
}

func TestSearchShowsSuspendedPeopleWithActivate(t *testing.T) {
	e := newSearchEnv(t, "owner")
	e.hop.users = func(url.Values) string {
		return `{"ok":true,"data":[{"sub":"26","username":"rani","status":"suspended","roles":[]}]}`
	}
	_, page := e.get(t, "/search?q=rani")
	if _, ok := dialogFor(t, page, "activate"); !ok {
		t.Error("a suspended person should be offered Activate")
	}
	if _, ok := dialogFor(t, page, "suspend"); ok {
		t.Error("a suspended person is offered Suspend again")
	}
}

func TestContentIsOneListAcrossApps(t *testing.T) {
	e := newSearchEnv(t, "owner")
	code, page := e.get(t, "/content")
	if code != 200 {
		t.Fatalf("/content: %d", code)
	}
	for _, want := range []string{"/promo-spam", "Rani bio", "cat.jpg", "LinkHop · Links", "PixelHop · Images", `data-copy="https://hel.ink/promo-spam"`, `name="type"`, `name="app"`, `name="sort"`} {
		if !strings.Contains(page, want) {
			t.Errorf("/content lacks %q", want)
		}
	}
	// Newest first: the link (Oct 22) before the image (Oct 21) before the bio page (Oct 19); oldest first reverses it.
	if !(strings.Index(page, "/promo-spam") < strings.Index(page, "cat.jpg") && strings.Index(page, "cat.jpg") < strings.Index(page, "Rani bio")) {
		t.Error("the merged list is not newest first")
	}
	_, old := e.get(t, "/content?sort=old")
	if !(strings.Index(old, "Rani bio") < strings.Index(old, "cat.jpg") && strings.Index(old, "cat.jpg") < strings.Index(old, "/promo-spam")) {
		t.Error("oldest first does not reverse the list")
	}
	// The type filter keeps one kind, the app filter one app.
	_, img := e.get(t, "/content?type=image")
	if !strings.Contains(img, "cat.jpg") || strings.Contains(img, "/promo-spam") || strings.Contains(img, "Rani bio") {
		t.Error("type=image shows other kinds")
	}
	_, lh := e.get(t, "/content?app=linkhop")
	if strings.Contains(lh, "cat.jpg") || !strings.Contains(lh, "/promo-spam") {
		t.Error("app=linkhop shows other apps")
	}
	// Each row has the app's own actions in a dialog.
	if got, ok := dialogFor(t, page, "hide"); !ok || got != "/apps/pixelhop/content/image/img1/actions" {
		t.Errorf("no Hide dialog for the image: %q", got)
	}
	// One app's list still works, with its bulk form, and the chips lead back to the merged list.
	code, one := e.get(t, "/apps/pixelhop/content")
	if code != 200 || !strings.Contains(one, `id="bulk-form"`) || !strings.Contains(one, `href="/content"`) {
		t.Errorf("the per-app list lost its bulk form or the way back: %d", code)
	}
}

func TestSettingsAreGroupedWithPlainLabels(t *testing.T) {
	e := newSearchEnv(t, "owner")
	e.c.Jar.SetCookies(mustURL(t, e.srv.URL), []*http.Cookie{{Name: "hop_lang", Value: "id", Path: "/"}})
	code, page := e.get(t, "/apps/linkhop/settings")
	if code != 200 {
		t.Fatalf("settings: %d", code)
	}
	for _, want := range []string{"Email untuk error server", "Pemeriksaan Cloudflare Turnstile", "Page setting 0", "Lama unggahan pengunjung tetap online (hari)", "Peringatan", "Perlindungan dari penyalahgunaan", "Pengunjung tanpa akun", ">Aktif</span>", "Ada perubahan yang belum disimpan."} {
		if !strings.Contains(page, want) {
			t.Errorf("settings page lacks %q", want)
		}
	}
	// The app's keys and server variables are only inside the owner's technical fold.
	fold := strings.Index(page, `<details class="tech`)
	if fold < 0 {
		t.Fatal("the owner has no technical fold")
	}
	for _, raw := range []string{"<code>seo.page_setting_0</code>", "<code>PIXELHOP_GUEST_TTL_DAYS</code>"} {
		if i := strings.Index(page, raw); i < fold {
			t.Errorf("%s is shown outside the technical fold (%d < %d)", raw, i, fold)
		}
	}
	if strings.Contains(page, ".env / config") {
		t.Error(`the meaningless ".env / config" is shown`)
	}
	// An admin who is not the owner gets the same page without the fold.
	a := newSearchEnv(t, "admin")
	_, page = a.get(t, "/apps/linkhop/settings")
	if strings.Contains(page, `<details class="tech`) || strings.Contains(page, "<code>") {
		t.Error("a non-owner sees the technical keys")
	}
}

func TestSettingsLinkInTheMenuIsForTheOwner(t *testing.T) {
	e := newSearchEnv(t, "owner")
	_, page := e.get(t, "/")
	if !strings.Contains(page, `href="/settings"`) {
		t.Fatal("the owner's menu has no Settings link")
	}
	res, err := e.noFollow().Get(e.srv.URL + "/settings")
	if err != nil {
		t.Fatal(err)
	}
	if loc := res.Header.Get("Location"); res.StatusCode != http.StatusFound || !strings.HasSuffix(loc, "/settings") || !strings.HasPrefix(loc, "/apps/") {
		t.Errorf("/settings: %d %q", res.StatusCode, loc)
	}
	_, page = e.get(t, "/apps/pixelhop/settings")
	if !strings.Contains(page, `class="node node-sm on" href="/settings" aria-current="page"`) {
		t.Error("Settings is not marked as the current page on an app's settings")
	}
	adm := newSearchEnv(t, "admin")
	_, page = adm.get(t, "/")
	if strings.Contains(page, `href="/settings"`) {
		t.Error("a non-owner sees the Settings link")
	}
	if code, _ := adm.get(t, "/settings"); code != http.StatusForbidden {
		t.Errorf("/settings for an admin: %d, want 403", code)
	}
}

// postFrom posts a form as if sent from the page at from (the Referer), following the redirect.
func (e *searchEnv) postFrom(t *testing.T, from, path string, v url.Values) string {
	t.Helper()
	req, _ := http.NewRequest("POST", e.srv.URL+path, strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", e.srv.URL+from)
	res, err := e.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return body(res)
}

var undoForm = regexp.MustCompile(`<div class="toast"[^>]*>.*?<form method="post" action="([^"]+)"><input type="hidden" name="action" value="([^"]+)">.*?name="reason" value="([^"]*)"`)

func TestUndoAfterHidingAnImage(t *testing.T) {
	e := newSearchEnv(t, "owner")
	page := e.postFrom(t, "/search?q=cat", "/apps/pixelhop/content/image/img1/actions", url.Values{"action": {"hide"}, "reason": {"spam"}, "target_label": {"cat.jpg"}})
	m := undoForm.FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("no Undo after hiding:\n%s", page)
	}
	if m[1] != "/apps/pixelhop/content/image/img1/actions" || m[2] != "unhide" || m[3] != "Undo: spam" {
		t.Errorf("undo form = %q", m[1:])
	}
	if !strings.Contains(page, "cat.jpg") || !strings.Contains(page, `name="undo" value="1"`) {
		t.Error("the notice does not say what was done")
	}
	// The notice is shown once.
	if _, again := e.get(t, "/search?q=cat"); strings.Contains(again, `class="toast"`) {
		t.Error("the Undo notice comes back on the next page")
	}
	page = e.postFrom(t, "/search?q=cat", m[1], url.Values{"action": {m[2]}, "reason": {m[3]}, "ack": {"yes"}, "undo": {"1"}})
	if strings.Contains(page, `class="toast"`) || !strings.Contains(page, "Undone.") {
		t.Error("an undo should say Undone and offer no further undo")
	}
	posts := e.recorded()
	if len(posts) != 2 || posts[0]["action"] != "hide" || posts[1]["action"] != "unhide" || posts[1]["reason"] != "Undo: spam" {
		t.Errorf("upstream calls: %v", posts)
	}
	if n, last, _ := auditCount(t, e.a, "image.unhide"); n != 1 || last["reason"] != "Undo: spam" {
		t.Errorf("the undo is not in the activity log: %d %v", n, last)
	}
}

func TestUndoAfterSuspendAndReports(t *testing.T) {
	e := newSearchEnv(t, "owner")
	page := e.postFrom(t, "/search?q=rani", "/users/26/actions", url.Values{"action": {"suspend"}, "reason": {"spam"}, "ack": {"yes"}})
	m := undoForm.FindStringSubmatch(page)
	if m == nil || m[1] != "/users/26/actions" || m[2] != "activate" {
		t.Fatalf("no Activate undo after suspend: %q", m)
	}
	if !strings.Contains(page, "The API keys deleted with the suspension don&#39;t come back.") {
		t.Error("the notice should say the tokens stay revoked")
	}
	// LinkHop's visitor reports can be reopened, so closing one offers Undo; PixelHop has no reopen.
	page = e.postFrom(t, "/reports", "/apps/linkhop/reports/12/actions", url.Values{"action": {"close"}, "kind": {"report"}, "reason": {"handled"}, "next": {"/reports"}})
	m = undoForm.FindStringSubmatch(page)
	if m == nil || m[2] != "reopen" || m[1] != "/apps/linkhop/reports/12/actions" || !strings.Contains(page, `name="kind" value="report"`) {
		t.Fatalf("no Reopen undo after closing a report: %q", m)
	}
	page = e.postFrom(t, "/reports", "/apps/pixelhop/reports/r1/actions", url.Values{"action": {"dismiss"}, "kind": {"image"}, "reason": {"fine"}, "next": {"/reports"}})
	if strings.Contains(page, `class="toast"`) {
		t.Error("PixelHop cannot reopen a report; no Undo may be offered")
	}
	// Delete cannot be undone.
	page = e.postFrom(t, "/content", "/apps/linkhop/content/link/9/actions", url.Values{"action": {"delete"}, "reason": {"spam"}, "ack": {"yes"}})
	if strings.Contains(page, `class="toast"`) {
		t.Error("a delete offers Undo")
	}
}

func TestUndoOfferExpires(t *testing.T) {
	a := &App{}
	o := undoOffer{URL: "/users/26/actions", Action: "activate", At: time.Now().Add(-time.Minute).Unix()}
	b, _ := json.Marshal(o)
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: "imp_undo", Value: hex.EncodeToString(b)})
	if a.takeUndo(httptest.NewRecorder(), r) != nil {
		t.Error("an Undo from a minute ago is still offered")
	}
	o.At, o.URL = time.Now().Unix(), "//evil.example/x"
	b, _ = json.Marshal(o)
	r = httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: "imp_undo", Value: hex.EncodeToString(b)})
	if a.takeUndo(httptest.NewRecorder(), r) != nil {
		t.Error("an Undo to another site is accepted")
	}
	for in, want := range map[string]string{"hide": "unhide", "unhide": "hide", "disable": "enable", "unpublish": "publish", "suspend": "activate", "activate": "suspend", "delete": "", "confirm": "", "mark_nsfw": ""} {
		if got := reverseAction(in); got != want {
			t.Errorf("reverseAction(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSettingLabelsAndHelp(t *testing.T) {
	if got := setLabel("en", "x", "seo.page_setting_0"); got != "Page setting 0" {
		t.Errorf("unknown key label = %q", got)
	}
	if got := setLabel("id", "x", "guest_uploads"); got != "Unggah tanpa akun" {
		t.Errorf("known key label = %q", got)
	}
	help, env := setHelp("Largest picture, in MB (PIXELHOP_MAX_UPLOAD_MB)")
	if help != "Largest picture, in MB" || env != "PIXELHOP_MAX_UPLOAD_MB" {
		t.Errorf("setHelp = %q %q", help, env)
	}
	g := settingGroups("en", "x", []SettingDef{{Key: "zzz"}, {Key: "seo_title"}, {Key: "abuse.threshold_disable"}, {Key: "custom.thing"}})
	var titles []string
	for _, x := range g {
		titles = append(titles, x.Title)
	}
	if strings.Join(titles, "|") != "Site and search engines|Abuse protection|Custom|Other" {
		t.Errorf("groups = %v", titles)
	}
}

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestRelativeTimeSaysOneDay(t *testing.T) {
	if got := string(relTime("en", time.Now().Add(-40*time.Hour))); !strings.Contains(got, ">1 day ago<") {
		t.Errorf("40 hours ago reads %q", got)
	}
	if got := string(relTime("en", time.Now().Add(-75*time.Hour))); !strings.Contains(got, ">3 days ago<") {
		t.Errorf("75 hours ago reads %q", got)
	}
}

func TestSettingsSubTabsShowOneGroupAtATime(t *testing.T) {
	e := newSearchEnv(t, "owner")
	_, page := e.get(t, "/apps/linkhop/settings")
	if !strings.Contains(page, `role="tablist"`) {
		t.Fatal("no sub-tab row")
	}
	// One tab per group that has settings, in the page order; the first is selected by default.
	tabs := regexp.MustCompile(`role="tab" id="st-([a-z0-9_-]+)" href="/apps/linkhop/settings\?group=([a-z0-9_-]+)" aria-controls="sg-[a-z0-9_-]+" aria-selected="(true|false)"`).FindAllStringSubmatch(page, -1)
	var ids, selected []string
	for _, m := range tabs {
		ids = append(ids, m[1])
		if m[3] == "true" {
			selected = append(selected, m[1])
		}
	}
	if strings.Join(ids, ",") != "site,guests,protection,alerts" || strings.Join(selected, ",") != "site" {
		t.Fatalf("tabs %v, selected %v", ids, selected)
	}
	// Every field stays in the one form, whichever group is shown; only the other groups are marked inactive.
	for _, name := range []string{`name="s_alerts.server_error_email"`, `name="s_seo.page_setting_0"`, `name="s_guest_ttl_days"`} {
		if !strings.Contains(page, name) {
			t.Errorf("the form lacks %s", name)
		}
	}
	if n := strings.Count(page, `class="set-group tab-inactive"`); n != 3 {
		t.Errorf("%d inactive groups, want 3", n)
	}
	// ?group= picks the tab, so a reload or Back keeps it; an unknown group falls back to the first.
	_, page = e.get(t, "/apps/linkhop/settings?group=alerts")
	if !strings.Contains(page, `id="st-alerts" href="/apps/linkhop/settings?group=alerts" aria-controls="sg-alerts" aria-selected="true"`) || !strings.Contains(page, `name="group" value="alerts"`) {
		t.Error("?group=alerts is not the selected tab")
	}
	_, page = e.get(t, "/apps/linkhop/settings?group=nope")
	if !strings.Contains(page, `id="st-site" href="/apps/linkhop/settings?group=site" aria-controls="sg-site" aria-selected="true"`) {
		t.Error("an unknown group should fall back to the first")
	}
	// The technical fold sits at the bottom of each group.
	sec := page[strings.Index(page, `id="sg-alerts"`):]
	sec = sec[:strings.Index(sec, "</section>")]
	if !strings.Contains(sec, `<details class="tech`) || !strings.Contains(sec, "<code>alerts.server_error_email</code>") || strings.Contains(sec, "<code>turnstile</code>") {
		t.Error("the alerts group does not end with its own technical fold")
	}
	// A save this app does not take comes back with the same sub-tab open (one that goes through: settings_changed_test.go).
	res, err := e.noFollow().PostForm(e.srv.URL+"/apps/linkhop/settings", url.Values{"group": {"alerts"}, "t_alerts.server_error_email": {"string"}, "s_alerts.server_error_email": {"a@example.test"}})
	if err != nil {
		t.Fatal(err)
	}
	if p := body(res); res.StatusCode != 502 || !strings.Contains(p, `name="group" value="alerts"`) || !strings.Contains(p, `value="a@example.test"`) {
		t.Errorf("after a refused save: %d, the sub-tab or the typed address is gone", res.StatusCode)
	}
	res, _ = e.noFollow().PostForm(e.srv.URL+"/apps/linkhop/settings", url.Values{"group": {"x/../y"}})
	if loc := res.Header.Get("Location"); loc != "/apps/linkhop/settings" {
		t.Errorf("an odd group went into the address: %q", loc)
	}
	// An app with one group gets no tab row.
	_, page = e.get(t, "/apps/pixelhop/settings")
	if strings.Contains(page, `role="tablist"`) || strings.Contains(page, "tab-inactive") {
		t.Error("one group must not get a tab row")
	}
}

// Without JavaScript the tab row is hidden and every group is shown; the script hides the inactive ones.
func TestSettingsSubTabsAreProgressive(t *testing.T) {
	css, err := fs.ReadFile(webfs.FS, "web/static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{".set-tabs { display:none; }", ".js .set-tabs {", "overflow-x:auto", ".js .tab-inactive { display:none; }", ".set-tab.dirty .set-dot", "table.cards td[data-label]:not([data-label=\"\"]) { position:relative; padding-inline-start:36%;"} {
		if !strings.Contains(string(css), want) {
			t.Errorf("app.css lacks %q", want)
		}
	}
	js, _ := fs.ReadFile(webfs.FS, "web/static/app.js")
	for _, want := range []string{"[data-set-tabs], [data-tabs]", "history.pushState", "'ArrowLeft', 'ArrowRight', 'Home', 'End'", "classList.add('dirty')", "popstate"} {
		if !strings.Contains(string(js), want) {
			t.Errorf("app.js lacks %q", want)
		}
	}
}

// An extension page with two or more lists (NoteHop's held and reserved names, LinkHop's bans and watch list)
// shows one list at a time behind sub-tabs, picked with ?t=; with one list there is no tab row.
func TestExtensionListsAreSubTabs(t *testing.T) {
	e := newSearchEnv(t, "owner")
	mux := e.hop.srv.Config.Handler.(*http.ServeMux)
	mux.HandleFunc("GET /api/hop/x/ip", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		_, _ = w.Write([]byte(`{"ok":true,"data":{"bans":[{"ip":"203.0.113.9","reason":"spam"}],"watchlist":[{"ip":"198.51.100.4","attempts":14}]}}`))
	})
	mux.HandleFunc("GET /api/hop/x/domains", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"data":[{"domain":"bad.example"}]}`))
	})
	// LinkHop's manifest with the two extensions, as the cache holds it.
	e.a.manifests.Lock()
	e.a.manifests.m["linkhop"] = &Manifest{App: "linkhop", Name: "LinkHop", Capabilities: []string{"admin_api"}, Extensions: []string{"ip", "domains"}, FetchedAt: time.Now()}
	e.a.manifests.Unlock()
	code, page := e.get(t, "/apps/linkhop/x/ip")
	if code != 200 || !strings.Contains(page, `role="tablist"`) {
		t.Fatalf("no sub-tabs on a page with two lists: %d", code)
	}
	if !strings.Contains(page, `id="xtab-bans" href="/apps/linkhop/x/ip?t=bans" aria-controls="xt-bans" aria-selected="true"`) || !strings.Contains(page, `class="x-panel tab-inactive" id="xt-watchlist"`) {
		t.Error("the first list should be the selected tab and the other hidden")
	}
	if !strings.Contains(page, "203.0.113.9") || !strings.Contains(page, "198.51.100.4") {
		t.Error("both lists must stay in the page (shown without JavaScript)")
	}
	_, page = e.get(t, "/apps/linkhop/x/ip?t=watchlist")
	if !strings.Contains(page, `aria-controls="xt-watchlist" aria-selected="true"`) || !strings.Contains(page, `class="x-panel tab-inactive" id="xt-bans"`) {
		t.Error("?t=watchlist is not the selected tab")
	}
	_, page = e.get(t, "/apps/linkhop/x/domains")
	if strings.Contains(page, `role="tablist"`) || strings.Contains(page, "tab-inactive") {
		t.Error("one list must not get a tab row")
	}
}
