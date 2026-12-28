package app

import (
	"encoding/json"
	"html"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/navi-crwn/imperium/internal/db"
)

// acctApp is an app that keeps accounts and items in memory and answers like PixelHop or NoteHop.
type acctApp struct {
	mu       sync.Mutex
	manifest string
	accounts map[string]map[string]any
	items    map[string]map[string]any
	posts    []map[string]any
	refuse   bool
	extra    map[string]any // added to the answer of every action
}

func (f *acctApp) sent() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.posts)
}

func (f *acctApp) set(id, key string, v any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.accounts[id][key] = v
}

func (f *acctApp) start(t *testing.T, e *annEnv, slug, name string) {
	t.Helper()
	sec := slug + "-test-secret-that-is-long-enough-123456"
	mux := http.NewServeMux()
	on := func(p string, h func(w http.ResponseWriter, r *http.Request, body []byte)) {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			if err := e.hop.nonces.Verify(r, b, "imperium", []string{sec}, time.Minute); err != nil {
				w.WriteHeader(401)
				return
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			h(w, r, b)
		})
	}
	answer := func(w http.ResponseWriter, v any) {
		if m, ok := v.(map[string]any); ok && m == nil {
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"ok":false,"error":"not_found"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "data": v})
	}
	post := func(w http.ResponseWriter, r *http.Request, b []byte) {
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		m["path"] = r.URL.Path
		f.posts = append(f.posts, m)
		if f.refuse {
			w.WriteHeader(500)
			_, _ = w.Write([]byte(`{"ok":false,"error":"db_locked"}`))
			return
		}
		out := map[string]any{"deleted_notes": 3}
		maps.Copy(out, f.extra)
		answer(w, out)
	}
	on("GET /hop/manifest", func(w http.ResponseWriter, r *http.Request, _ []byte) {
		_, _ = w.Write([]byte(`{"ok":true,"data":` + f.manifest + `}`))
	})
	on("GET /hop/users", func(w http.ResponseWriter, r *http.Request, _ []byte) {
		rows := []any{}
		for _, id := range []string{"26", "40", "local:7"} {
			if u := f.accounts[id]; u != nil {
				rows = append(rows, u)
			}
		}
		answer(w, rows)
	})
	on("GET /hop/users/{id}", func(w http.ResponseWriter, r *http.Request, _ []byte) { answer(w, f.accounts[r.PathValue("id")]) })
	on("POST /hop/users/{id}/actions", post)
	on("GET /hop/content", func(w http.ResponseWriter, r *http.Request, _ []byte) {
		rows := []any{}
		for _, it := range f.items {
			rows = append(rows, it)
		}
		answer(w, rows)
	})
	on("GET /hop/content/{type}/{id}", func(w http.ResponseWriter, r *http.Request, _ []byte) { answer(w, f.items[r.PathValue("id")]) })
	on("POST /hop/content/{type}/{id}/actions", post)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	if err := e.a.db.UpsertApp(t.Context(), &db.App{Slug: slug, Name: name, URL: srv.URL, Prefix: "/hop", Secret: sec, Status: "active", Capabilities: []string{"admin_api"}}); err != nil {
		t.Fatal(err)
	}
}

type acctEnv struct {
	*annEnv
	px, nh *acctApp
}

// newAcctEnv: Rani (26) has an account in both apps, Sari (40) is a moderator, and local:7 lives only in NoteHop.
func newAcctEnv(t *testing.T, roles ...string) *acctEnv {
	t.Helper()
	e := &acctEnv{annEnv: newAnnEnv(t, roles...)}
	waitRegistrySynced(t, e.a, e.hop)
	e.hop.member = func(sub string) (int, string) {
		who := map[string]string{"26": `"rani","roles":[]`, "40": `"sari","roles":["moderator"]`, "5": `"boss","roles":[]`}[sub]
		if who == "" {
			return 404, `{"ok":false,"error":"not_found"}`
		}
		name, rest, _ := strings.Cut(who, ",")
		return 200, `{"ok":true,"data":{"profile":{"sub":"` + sub + `","username":` + name + `,"status":"active"},"counts":{},` + rest + `}}`
	}
	pixel := func(sub, name string) map[string]any {
		return map[string]any{"sub": sub, "username": name, "name": "", "email": name + "@example.test", "status": "active", "warning": "", "quota_bytes": 1 << 30, "storage_bytes": 5 << 20, "images": 12, "albums": 1, "api_keys": 2, "sessions": 1}
	}
	note := func(sub, id, name string, vault bool) map[string]any {
		return map[string]any{"sub": sub, "id": id, "username": name, "email": name + "@example.test", "role": "user", "status": "active", "vault_set": vault, "notes": 42, "notes_public": 5, "sessions": 1}
	}
	e.px = &acctApp{
		manifest: `{"app":"pixelhop","version":"3.15.0","content_types":[{"type":"image","label":"Images","actions":["hide","unhide","delete","ban_ip","transfer"]},{"type":"album","label":"Albums","actions":["delete","transfer"]}],"actions":{"user":["suspend","lock","activate","revoke_sessions","revoke_keys","set_quota","warn","purge","export"]}}`,
		accounts: map[string]map[string]any{"26": pixel("26", "rani"), "40": pixel("40", "sari"), "5": pixel("5", "boss")},
		items: map[string]map[string]any{
			"img1": {"id": "img1", "type": "image", "title": "cat.jpg", "status": "live", "owner": map[string]any{"sub": "26", "username": "rani"}, "flags": []string{"sensitive"}, "content_warning": "sensitive", "warning_reason": "Surgery"},
			"img2": {"id": "img2", "type": "image", "title": "dog.jpg", "status": "live", "owner": map[string]any{"sub": "", "name": "Studio Kecil"}, "flags": []string{}},
		},
	}
	e.nh = &acctApp{
		manifest: `{"app":"notehop","content_types":[{"type":"note","label":"Notes","actions":["delete","takedown","freeze","set_expiry","release_slug","disable_inbox","allow_inbox","disable_watch","turn_purple"]}],"actions":{"user":["revoke_sessions","delete_notes","purge","set_role","reset_vault"]}}`,
		accounts: map[string]map[string]any{"26": note("26", "26", "rani", true), "40": note("40", "40", "sari", true), "local:7": note("", "local:7", "promo", false)},
		items: map[string]map[string]any{
			"9": {"id": "9", "type": "note", "title": "Promo", "status": "public", "owner": map[string]any{"sub": "", "id": "local:7", "username": "promo"}, "flags": []string{}, "inbox": true, "watch": false},
			"8": {"id": "8", "type": "note", "title": "Diary", "status": "public", "owner": nil, "flags": []string{}, "inbox": false, "watch": true},
		},
	}
	e.px.start(t, e.annEnv, "pixelhop", "PixelHop")
	e.nh.start(t, e.annEnv, "notehop", "NoteHop")
	return e
}

// offered are the actions a page has a form for at an address.
func offered(page, path string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`(?s)<form method="post" action="`+regexp.QuoteMeta(html.EscapeString(path))+`">.*?name="action" value="([^"]+)"`).FindAllStringSubmatch(page, -1) {
		out = append(out, m[1])
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func wantActions(t *testing.T, where string, got []string, want ...string) {
	t.Helper()
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s offers %v, want %v", where, got, want)
	}
}

const (
	pxRani  = "/apps/pixelhop/people/26/actions"
	nhRani  = "/apps/notehop/people/26/actions"
	nhLocal = "/apps/notehop/people/local:7/actions"
)

// A person's page has a menu for each app account, with what the app offers and what fits the account.
func TestPersonPageOffersWhatEachAppCanDo(t *testing.T) {
	e := newAcctEnv(t, "admin")
	_, page := e.get(t, "/users/26?tab=content")
	wantActions(t, "PixelHop", offered(page, pxRani), "warn", "set_quota", "revoke_sessions", "revoke_keys", "lock", "suspend", "purge")
	wantActions(t, "NoteHop", offered(page, nhRani), "revoke_sessions", "delete_notes", "reset_vault", "purge")
	text := html.UnescapeString(page)
	for _, want := range []string{
		"@rani loses every encrypted note in NoteHop for good (now: 37)", "The other notes stay (now: 5).",
		"Deletes the PixelHop account of @rani with every file in it for good (now: 12)", "The HOP ID stays.",
		"In use now: 5.0 MB.", `name="p_quota_mb" value="1024"`, "5.0 MB of 1.0 GB",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
	// What the account's state leaves nothing to do for is not there.
	e.px.set("26", "status", "locked")
	e.px.set("26", "api_keys", 0)
	e.nh.set("26", "vault_set", false)
	e.nh.set("26", "notes", 0)
	_, page = e.get(t, "/users/26?tab=content")
	wantActions(t, "locked PixelHop", offered(page, pxRani), "warn", "set_quota", "revoke_sessions", "activate", "suspend", "purge")
	wantActions(t, "empty NoteHop", offered(page, nhRani), "revoke_sessions", "purge")
	// An older app that offers less gets less.
	e.a.manifests.Lock()
	clear(e.a.manifests.m)
	e.a.manifests.Unlock()
	e.px.mu.Lock()
	e.px.manifest = `{"app":"pixelhop","content_types":[],"actions":{"user":["suspend"]}}`
	e.px.mu.Unlock()
	_, page = e.get(t, "/users/26?tab=content")
	wantActions(t, "older PixelHop", offered(page, pxRani), "suspend")
}

// Who may act: owner, admin and the app's own admin. People with a role are the owner's, and nobody locks themselves out.
func TestAccountActionsFollowTheRole(t *testing.T) {
	for _, c := range []struct {
		role         string
		page         int
		rani, sari   bool
		sariSessions bool
	}{
		{"owner", 200, true, true, true},
		{"admin", 200, true, false, true},
		{"moderator", 200, false, false, false},
		{"support", 200, false, false, false},
		{"admin:pixelhop", 200, true, false, false},
		{"admin:linkhop", 403, false, false, false},
	} {
		t.Run(c.role, func(t *testing.T) {
			e := newAcctEnv(t, c.role)
			code, page := e.get(t, "/apps/pixelhop/people/26")
			if code != c.page {
				t.Errorf("account page: %d, want %d", code, c.page)
			}
			if got := contains(offered(page, pxRani), "suspend"); got != c.rani {
				t.Errorf("suspend on the page: %v", got)
			}
			if global := !strings.HasPrefix(c.role, "admin:"); strings.Contains(page, "rani@example.test") != global {
				t.Error("the e-mail address is for the global roles only")
			}
			try := func(path, action string, want bool) {
				t.Helper()
				before := len(e.px.sent())
				e.post(t, path, url.Values{"action": {action}, "reason": {"spam"}, "ack": {"yes"}})
				if got := len(e.px.sent()) > before; got != want {
					t.Errorf("%s %s sent=%v, want %v", path, action, got, want)
				}
			}
			try(pxRani, "suspend", c.rani)
			try("/apps/pixelhop/people/40/actions", "suspend", c.sari)
			try("/apps/pixelhop/people/40/actions", "revoke_sessions", c.sariSessions)
			try("/apps/pixelhop/people/5/actions", "suspend", false) // oneself
			try(pxRani, "export", false)                             // listed by the app, not built
			try(pxRani, "delete_notes", false)                       // another app's action
		})
	}
}

// Actions that destroy something want the name typed, checked on the server, and leave a line with what went.
func TestDestroyingWantsTheNameTyped(t *testing.T) {
	e := newAcctEnv(t, "owner")
	form := func(action, confirm string) url.Values {
		return url.Values{"action": {action}, "reason": {"asked by the person"}, "ack": {"yes"}, "confirm": {confirm}}
	}
	for _, action := range []string{"reset_vault", "delete_notes", "purge"} {
		for _, typed := range []string{"", "rani", "@sari"} {
			_, loc, _ := e.post(t, nhRani, form(action, typed))
			if _, page := e.get(t, loc); !strings.Contains(html.UnescapeString(page), tl("en", "err.confirm_typed")) {
				t.Errorf("%s with %q: no refusal", action, typed)
			}
		}
	}
	if sent := e.nh.sent(); len(sent) != 0 {
		t.Fatalf("sent without the name: %v", sent)
	}
	for _, action := range []string{"reset_vault", "delete_notes"} {
		_, loc, _ := e.post(t, nhRani, form(action, "@rani"))
		if _, page := e.get(t, loc); strings.Contains(page, `class="toast"`) {
			t.Errorf("%s offers an Undo that cannot work", action)
		}
	}
	_, loc, _ := e.post(t, nhRani, form("purge", "@rani"))
	if loc != "/apps/notehop/people" {
		t.Errorf("after deleting the account: %s", loc)
	}
	n, last, _ := auditCount(t, e.a, "account.delete_notes")
	if n != 1 || last["name"] != "@rani" || last["reason"] != "asked by the person" || last["deleted_notes"] == nil {
		t.Errorf("log: %d %v", n, last)
	}
	if _, page := e.get(t, "/audit"); !strings.Contains(html.UnescapeString(page), "Reset vault @rani · NoteHop") {
		t.Error("the log does not name the person and the app")
	}
}

// Undo puts back what was there before, to the byte.
func TestAccountUndo(t *testing.T) {
	for _, c := range []struct {
		action string
		form   url.Values
		before map[string]any
		undo   string
		field  string
		params map[string]any
	}{
		{"suspend", nil, nil, "activate", "", map[string]any{}},
		{"suspend", nil, map[string]any{"status": "locked"}, "lock", "", map[string]any{}},
		{"set_quota", url.Values{"p_quota_mb": {"10"}}, map[string]any{"quota_bytes": 1234567}, "set_quota", "1234567", map[string]any{"quota_bytes": 1234567.0}},
		{"warn", url.Values{"p_text": {"Stop it"}}, map[string]any{"warning": "First warning"}, "warn", "First warning", map[string]any{"text": "First warning"}},
	} {
		t.Run(c.action, func(t *testing.T) {
			e := newAcctEnv(t, "admin")
			for k, v := range c.before {
				e.px.set("26", k, v)
			}
			v := url.Values{"action": {c.action}, "reason": {"spam"}, "ack": {"yes"}}
			for k, x := range c.form {
				v[k] = x
			}
			_, loc, _ := e.post(t, pxRani, v)
			_, page := e.get(t, loc)
			m := undoForm.FindStringSubmatch(page)
			if m == nil || m[2] != c.undo {
				t.Fatalf("undo = %v", m)
			}
			if strings.Contains(page, "API keys that were taken") || (c.field != "" && !strings.Contains(page, `value="`+c.field+`"`)) {
				t.Error("the Undo notice is not about this account")
			}
			if c.action == "suspend" { // the account is suspended now
				e.px.set("26", "status", "suspended")
			}
			back := url.Values{"action": {m[2]}, "reason": {m[3]}, "undo": {"1"}, "ack": {"yes"}}
			for _, in := range regexp.MustCompile(`name="(p_[a-z_]+)" value="([^"]*)"`).FindAllStringSubmatch(page[strings.Index(page, `class="toast"`):], -1) {
				if back.Get(in[1]) == "" {
					back.Set(in[1], html.UnescapeString(in[2]))
				}
			}
			e.post(t, pxRani, back)
			sent := e.px.sent()
			last := sent[len(sent)-1]
			got, _ := json.Marshal(last["params"])
			want, _ := json.Marshal(c.params)
			if last["action"] != c.undo || string(got) != string(want) || last["reason"] != "Undo: spam" {
				t.Errorf("undo sent %v", last)
			}
		})
	}
}

// Wrong values, a page that is out of date, a HOP ID that does not answer and an app that fails: each says so.
func TestAccountActionRefusals(t *testing.T) {
	e := newAcctEnv(t, "owner")
	say := func(path string, v url.Values, want string) {
		t.Helper()
		v.Set("ack", "yes")
		if v.Get("reason") == "" {
			v.Set("reason", "spam")
		}
		_, loc, _ := e.post(t, path, v)
		if _, page := e.get(t, loc); !strings.Contains(html.UnescapeString(page), want) {
			t.Errorf("%v does not say %q", v, want)
		}
	}
	for _, q := range []string{"", "-1", "1.5", "abc", "99999999999999999999"} {
		say(pxRani, url.Values{"action": {"set_quota"}, "p_quota_mb": {q}}, tl("en", "acct.err.quota"))
	}
	say(pxRani, url.Values{"action": {"activate"}}, tl("en", "acct.err.stale"))
	say(nhRani, url.Values{"action": {"set_role"}, "p_role": {"admin"}}, tl("en", "acct.err.stale"))
	_, loc, _ := e.post(t, pxRani, url.Values{"action": {"suspend"}, "reason": {" "}, "ack": {"yes"}})
	if _, page := e.get(t, loc); !strings.Contains(html.UnescapeString(page), tl("en", "err.need_reason")) {
		t.Error("a missing reason is not refused")
	}
	if sent := e.px.sent(); len(sent) != 0 {
		t.Fatalf("sent: %v", sent)
	}
	e.px.mu.Lock()
	e.px.refuse = true
	e.px.mu.Unlock()
	_, loc, _ = e.post(t, pxRani, url.Values{"action": {"suspend"}, "reason": {"spam"}, "ack": {"yes"}})
	if _, page := e.get(t, loc); strings.Contains(page, `class="toast"`) || !strings.Contains(page, tl("en", "action.failed")) {
		t.Error("a failed action offers Undo or does not say that it failed")
	}
	rows, _ := e.a.db.Audits(t.Context(), 0, 1)
	if len(rows) != 1 || rows[0].OK || rows[0].Action != "account.suspend" || rows[0].App != "pixelhop" {
		t.Errorf("the failure is not in the log: %+v", rows)
	}
	// Without HOP ID nobody knows whether this person holds a role, so nothing is sent.
	before := len(e.px.sent())
	e.a.wait.read = 300 * time.Millisecond
	e.hop.hangOn(func(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, "/api/hop/users/") })
	defer e.hop.hangOn(nil)
	if _, page := e.get(t, "/apps/pixelhop/people/26"); len(offered(page, pxRani)) > 0 || !strings.Contains(page, "did not confirm") {
		t.Error("actions without HOP ID's word on who this is")
	}
	say(pxRani, url.Values{"action": {"suspend"}}, tl("en", "acct.err.hub"))
	if len(e.px.sent()) != before {
		t.Error("sent without HOP ID's word")
	}
}

// The superadmin's account is permanent here too: only the owner, and only the storage limit.
func TestSuperadminAccountInAnApp(t *testing.T) {
	for role, want := range map[string][]string{"owner": {"set_quota"}, "admin": nil} {
		e := newAcctEnv(t, role)
		e.hop.protectedUser = true
		for _, path := range []string{"/users/26?tab=content", "/apps/pixelhop/people/26"} {
			_, page := e.get(t, path)
			wantActions(t, role+" "+path, offered(page, pxRani), want...)
		}
		e.post(t, pxRani, url.Values{"action": {"purge"}, "reason": {"x"}, "ack": {"yes"}, "confirm": {"@rani"}})
		if sent := e.px.sent(); len(sent) != 0 {
			t.Errorf("%s: %v", role, sent)
		}
	}
}

// Accounts without a HOP ID: found in the app's own list, acted on, and the page says what NoteHop cannot do.
func TestAccountsThatLiveOnlyInOneApp(t *testing.T) {
	e := newAcctEnv(t, "admin:notehop")
	_, home := e.get(t, "/apps/notehop")
	if !strings.Contains(home, `href="/apps/notehop/people"`) {
		t.Error("NoteHop has no People tab")
	}
	_, list := e.get(t, "/apps/notehop/people")
	if !strings.Contains(list, `href="/apps/notehop/people/local:7"`) || !strings.Contains(list, "NoteHop only") || strings.Contains(list, "@example.test") {
		t.Error("the list does not show the account, or shows addresses")
	}
	_, page := e.get(t, "/apps/notehop/people/local:7")
	wantActions(t, "local account", offered(page, nhLocal), "revoke_sessions", "delete_notes", "purge")
	if !strings.Contains(html.UnescapeString(page), "NoteHop can't suspend such an account.") || !strings.Contains(html.UnescapeString(page), "This account has no HOP ID, so @promo can't sign in") {
		t.Error("the page does not say what is different about this account")
	}
	e.post(t, nhLocal, url.Values{"action": {"purge"}, "reason": {"spam"}, "ack": {"yes"}, "confirm": {"@promo"}})
	if sent := e.nh.sent(); len(sent) != 1 || sent[0]["path"] != "/hop/users/local:7/actions" {
		t.Errorf("sent: %v", sent)
	}
	// PixelHop cannot list its accounts, so it has no such page and no tab.
	o := newAcctEnv(t, "owner")
	if code, _ := o.get(t, "/apps/pixelhop/people"); code != 404 {
		t.Errorf("PixelHop people list: %d", code)
	}
	if _, home := o.get(t, "/apps/pixelhop"); strings.Contains(home, "/apps/pixelhop/people\"") {
		t.Error("PixelHop has a People tab it cannot fill")
	}
	_, local := o.get(t, "/apps/notehop/people/local:7")
	if !contains(offered(local, nhLocal), "set_role") {
		t.Error("the owner can set the role of a local account")
	}
	// The owner of an item leads to the account; one without any id keeps the name.
	if _, page := o.get(t, "/apps/notehop/content/note/9"); !strings.Contains(page, `<a href="/apps/notehop/people/local:7">@promo</a>`) {
		t.Error("the note does not lead to its owner")
	}
	if _, page := o.get(t, "/apps/pixelhop/content/image/img2"); !strings.Contains(page, "Studio Kecil") {
		t.Error("an owner without a HOP ID is shown as a guest")
	}
}

// Content actions PixelHop and NoteHop accept and do not list; what does not fit is left out.
func TestContentActionsBeyondTheManifest(t *testing.T) {
	e := newAcctEnv(t, "moderator")
	img, note, diary := "/apps/pixelhop/content/image/img1", "/apps/notehop/content/note/9", "/apps/notehop/content/note/8"
	_, page := e.get(t, img)
	wantActions(t, "sensitive image", offered(page, img+"/actions"), "hide", "delete", "ban_ip", "transfer", "takedown", "mark_nsfw", "unmark_nsfw")
	if text := html.UnescapeString(page); !strings.Contains(text, "nobody can upload the same file again") || !strings.Contains(text, "They also see the reason you write here.") {
		t.Error("the dialogs do not say what happens")
	}
	_, page = e.get(t, note)
	wantActions(t, "note with an inbox", offered(page, note+"/actions"), "delete", "takedown", "freeze", "set_expiry", "disable_inbox", "mark_nsfw", "mark_sensitive")
	if text := html.UnescapeString(page); !strings.Contains(text, "The owner can't turn it on again until you allow it") {
		t.Error("the inbox dialog does not say that the owner is kept out")
	}
	_, page = e.get(t, diary)
	wantActions(t, "note without an inbox", offered(page, diary+"/actions"), "delete", "takedown", "freeze", "set_expiry", "disable_inbox", "allow_inbox", "disable_watch", "mark_nsfw", "mark_sensitive")
	if !strings.Contains(page, "Inbox") || !strings.Contains(page, "Change notices") || strings.Contains(strings.Split(page, "<details><summary>")[0], ">true<") {
		t.Error("the switches of a note are raw values")
	}
	if !strings.Contains(page, "Allow inbox again") {
		t.Error("allow_inbox has no label")
	}
	_, list := e.get(t, "/apps/notehop/content?type=note")
	for _, not := range []string{`<option value="disable_inbox"`, `<option value="allow_inbox"`, `<option value="release_slug"`} {
		if strings.Contains(list, not) {
			t.Errorf("the bulk bar has %s", not)
		}
	}
	if !strings.Contains(list, `<option value="mark_nsfw" data-note="Visitors see`) {
		t.Error("the bulk warning does not say that visitors see the reason")
	}
	if _, list = e.get(t, "/apps/pixelhop/content?type=image"); strings.Contains(list, `<option value="takedown"`) {
		t.Error("blocking files is offered in bulk")
	}
}

// An action Imperium has no words for is not offered anywhere and not sent.
func TestUnknownActionsAreNotOffered(t *testing.T) {
	e := newAcctEnv(t, "owner")
	for _, path := range []string{"/apps/notehop/content/note/9", "/apps/notehop/content?type=note", "/content"} {
		if _, page := e.get(t, path); strings.Contains(page, "turn_purple") || strings.Contains(page, "turn purple") {
			t.Errorf("%s shows an action nobody can explain", path)
		}
	}
	e.post(t, "/apps/notehop/content/note/9/actions", url.Values{"action": {"turn_purple"}, "reason": {"x"}, "ack": {"yes"}})
	if sent := e.nh.sent(); len(sent) != 0 {
		t.Errorf("sent: %v", sent)
	}
}

// Undoing a content warning brings back the earlier one with the text visitors read.
func TestContentWarningUndo(t *testing.T) {
	e := newAcctEnv(t, "moderator")
	path := "/apps/pixelhop/content/image/img1"
	_, loc, _ := e.post(t, path+"/actions", url.Values{"action": {"mark_nsfw"}, "reason": {"Nudity"}, "ack": {"yes"}})
	_, page := e.get(t, loc)
	m := undoForm.FindStringSubmatch(page)
	if m == nil || m[2] != "mark_sensitive" || !strings.Contains(page, `name="shown_reason" value="Surgery"`) {
		t.Fatalf("undo = %v", m)
	}
	e.post(t, path+"/actions", url.Values{"action": {m[2]}, "reason": {m[3]}, "undo": {"1"}, "ack": {"yes"}, "shown_reason": {"Surgery"}})
	sent := e.px.sent()
	if len(sent) != 2 || sent[1]["action"] != "mark_sensitive" || sent[1]["reason"] != "Surgery" {
		t.Errorf("visitors would read the wrong reason: %v", sent)
	}
	if n, last, _ := auditCount(t, e.a, "image.mark_sensitive"); n != 1 || last["reason"] != "Undo: Nudity" {
		t.Errorf("log: %d %v", n, last)
	}
	// After a takedown the item's page is gone.
	if _, loc, _ = e.post(t, path+"/actions", url.Values{"action": {"takedown"}, "reason": {"law"}, "ack": {"yes"}}); loc != "/apps/pixelhop/content?type=image" {
		t.Errorf("after a takedown: %s", loc)
	}
}

// A takedown can remove a copy while the note it came from stays online: the result and the log give its address.
func TestTakedownNamesTheOriginal(t *testing.T) {
	e := newAcctEnv(t, "moderator")
	const original = "https://note.example.test/orig"
	path := "/apps/notehop/content/note/8"
	if _, page := e.get(t, path); !strings.Contains(html.UnescapeString(page), "the original and all its copies go too when the original still has the same text") {
		t.Error("the takedown dialog does not say what else goes")
	}
	takedown := func(extra map[string]any) string {
		e.nh.mu.Lock()
		e.nh.extra = extra
		e.nh.mu.Unlock()
		_, loc, _ := e.post(t, path+"/actions", url.Values{"action": {"takedown"}, "reason": {"law"}, "ack": {"yes"}})
		_, page := e.get(t, loc)
		return html.UnescapeString(page)
	}
	if page := takedown(map[string]any{"copies": 2, "original": original}); !strings.Contains(page, "still online with a different text, so check that one too: "+original) {
		t.Error("the result does not name the original note")
	}
	if _, last, _ := auditCount(t, e.a, "note.takedown"); last["original"] != original || last["copies"] != float64(2) {
		t.Errorf("log: %v", last)
	}
	// An older NoteHop says nothing about it, and only a web address is repeated.
	for _, extra := range []map[string]any{nil, {"original": "javascript:alert(1)"}, {"original": 5, "copies": "x"}} {
		if page := takedown(extra); strings.Contains(page, "This was a copy") {
			t.Errorf("%v: a note to check that nobody named", extra)
		}
	}
}

func TestVersionFrom(t *testing.T) {
	for v, want := range map[string]bool{"": false, "3.7.0": false, "3.9.0": true, "v3.15.2": true, "4": true, "2.99": false, "dev": true} {
		if versionFrom(v, 3, 9) != want {
			t.Errorf("%q", v)
		}
	}
}

// A NoteHop report names its note, and its takedown says what goes with it, alone and in bulk.
func TestNoteReportsNameTheNote(t *testing.T) {
	const reports = `[{"id":1,"note_id":"6","token":"tok-6","title":"Belanja","url":"https://note.example.test/tok-6","note_exists":true,"reason":"spam","status":"open"},
		{"id":2,"note_id":"7","token":"tok-7","title":"","url":"https://note.example.test/tok-7","note_exists":false,"reason":"spam","status":"open"}]`
	for newer, want := range map[bool]string{false: "Deletes Note Belanja for good and keeps its link names blocked", true: "the original and all its copies go too"} {
		m := &Manifest{ContentTypes: []ContentType{{Type: "note", Actions: []string{"delete", "takedown"}}}}
		if newer {
			m.ContentTypes[0].Actions = append(m.ContentTypes[0].Actions, "allow_inbox")
		}
		var rows []map[string]any
		if err := json.Unmarshal([]byte(reports), &rows); err != nil {
			t.Fatal(err)
		}
		if html, name := reportPreview("en", "notehop", nil, true, rows[0]); name != "Note Belanja" || !strings.Contains(string(html), `href="https://note.example.test/tok-6"`) {
			t.Errorf("subject: %q %s", name, html)
		}
		if html, name := reportPreview("en", "notehop", nil, true, rows[1]); name != "Note tok-7" || strings.Contains(string(html), "href") {
			t.Errorf("a note that is gone: %q %s", name, html)
		}
		if got := reportWhat("en", "notehop", m, "takedown", "Note Belanja"); !strings.Contains(got, want) || !strings.Contains(got, "Note Belanja") {
			t.Errorf("newer %v: %s", newer, got)
		}
	}
	if got := reportWhat("en", "linkhop", &Manifest{}, "delete", "x"); got != "" {
		t.Errorf("other actions keep the general sentence: %s", got)
	}
}
