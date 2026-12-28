package app

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// An app or HOP ID that answers in another shape than agreed never leaves the reader with a bare "internal error".
func TestOddAnswersNeverBreakAPage(t *testing.T) {
	e := newAnnEnv(t, "owner")
	good := map[string]string{
		"/hop/manifest": `{"app":"pixelhop","name":"PixelHop","content_types":[{"type":"image","label":"Images","actions":["hide"]}],"settings_schema":[{"key":"guest_uploads","type":"bool"}],"extensions":["ip","storage"],"actions":{"report":["dismiss"]},"capabilities":["admin_api","reports"]}`,
		"/hop/stats":    `{"kpi":{"users":5},"series":{"uploads":[["2026-10-20",2]]}}`, "/hop/content": `[{"id":"a","type":"image","title":"cat","status":"live"}]`,
		"/hop/content/image/a": `{"id":"a","type":"image","title":"cat","status":"live"}`, "/hop/reports": `[{"id":"1","kind":"image","reason":"spam"}]`,
		"/hop/settings": `{"guest_uploads":true}`, "/hop/x/ip": `{"bans":[{"ip":"203.0.113.9"}]}`, "/hop/x/storage": `{"used":1}`, "/hop/users/26": `{"stats":{"images":1}}`,
	}
	answers := maps.Clone(good)
	pixelAnswers(t, e, answers)
	pages := []string{"/", "/apps", "/apps/pixelhop", "/apps/pixelhop/content?type=image", "/apps/pixelhop/content/image/a", "/apps/pixelhop/reports", "/apps/pixelhop/settings",
		"/apps/pixelhop/x/ip", "/apps/pixelhop/x/storage", "/reports", "/content", "/users/26", "/search?q=cat"}
	odd := []string{`null`, `"text"`, `7`, `[]`, `{}`, `[1,"x",null]`, `{"kpi":"x","series":[1]}`, `{"kpi":{"users":"many","x":{"y":[1]}},"series":{"uploads":[["2026-10-20"],[1,"x"],5]}}`,
		`[{"id":1,"kind":2,"subject":"text","content":"text","created_at":5,"score":"x","reason":["a"],"title":"cat"}]`,
		`[{"id":"a","kind":"image","subject":[1],"content":7,"created_at":null,"title":null,"flags":["x"]}]`,
		`{"id":"a","title":"cat","reports":"x","owner":{"sub":5,"username":7},"stats":"x","bans":"x","guest_uploads":{"a":1}}`}
	for path := range good {
		for _, body := range odd {
			answers[path] = body
			e.a.manifests.Lock()
			clear(e.a.manifests.m)
			e.a.manifests.Unlock()
			for _, p := range pages {
				if code, page := e.get(t, p); code == 500 || strings.Contains(page, "This page could not be shown") {
					t.Errorf("%s = %s: %s answers %d", path, body, p, code)
				}
			}
		}
		answers[path] = good[path]
	}
}

// A page that cannot be made keeps the menu and says what to do.
func TestPageThatCannotBeMadeKeepsTheMenu(t *testing.T) {
	e := newAnnEnv(t, "owner")
	broken := map[string]http.HandlerFunc{
		"template": func(w http.ResponseWriter, r *http.Request) { e.a.render(w, r, "dashboard.html", "x", nil) },
		"panic":    func(http.ResponseWriter, *http.Request) { panic("x") },
	}
	u, _ := url.Parse(e.srv.URL)
	for name, h := range broken {
		req, w := httptest.NewRequest("GET", "/apps/pixelhop", nil), httptest.NewRecorder()
		for _, c := range e.c.Jar.Cookies(u) {
			req.AddCookie(c)
		}
		e.a.withSession(e.a.recoverer(e.a.member(h))).ServeHTTP(w, req)
		if page := w.Body.String(); w.Code != 500 || !strings.Contains(page, "This page could not be shown") || !strings.Contains(page, `href="/users"`) || !strings.Contains(page, `href="/apps/pixelhop"`) {
			t.Errorf("%s: %d, %.300s", name, w.Code, page)
		}
	}
}
