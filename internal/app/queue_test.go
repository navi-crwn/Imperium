package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/navi-crwn/imperium/internal/db"
)

// 400 open reports with two dialogs each were 2 MB of HTML in one page.
func TestReportsQueueHasPages(t *testing.T) {
	_, a, c, base := ownerApp(t)
	for i := range 4 {
		slug := fmt.Sprintf("app%d", i)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/hop/manifest":
				fmt.Fprintf(w, `{"ok":true,"data":{"app":%q,"capabilities":["admin_api","reports"],"content_types":[{"type":"note","label":"Notes"}],"actions":{"report":["dismiss","delete"]}}}`, slug)
			case "/hop/reports":
				rows := make([]string, 0, 90)
				for n := range 90 {
					rows = append(rows, fmt.Sprintf(`{"id":"%d","kind":"note","subject":{"type":"note","id":"%d"},"reason":"why-%s-%d.","status":"open","created_at":"2026-01-%02dT10:%02d:00Z"}`, n, n, slug, n, i+1, n%60))
				}
				_, _ = w.Write([]byte(`{"ok":true,"data":[` + strings.Join(rows, ",") + `]}`))
			default:
				_, _ = w.Write([]byte(`{"ok":true,"data":{}}`))
			}
		}))
		t.Cleanup(srv.Close)
		if err := a.db.UpsertApp(t.Context(), &db.App{Slug: slug, Name: slug, URL: srv.URL, Prefix: "/hop", Status: "active", Capabilities: []string{"admin_api"}, Secret: "rp-secret-that-is-long-enough-1234567890"}); err != nil {
			t.Fatal(err)
		}
	}
	seen, next, pages := map[string]bool{}, "/reports", 0
	for next != "" && pages < 20 {
		pages++
		page := mustGet(t, c, base+next)
		if len(page) > 400_000 {
			t.Errorf("%s is %d bytes", next, len(page))
		}
		if !strings.Contains(page, `<span class="count">361</span>`) { // and the one PixelHop has
			_, n, _ := strings.Cut(page, `<span class="count">`)
			t.Errorf("%s says that there are %.12s reports", next, n)
		}
		for i := range 4 {
			for n := range 90 {
				if k := fmt.Sprintf("why-app%d-%d.", i, n); strings.Contains(page, k) {
					if seen[k] {
						t.Errorf("%s is on two pages", k)
					}
					seen[k] = true
				}
			}
		}
		next = ""
		if _, rest, ok := strings.Cut(page, `rel="next"`); ok {
			before := page[:len(page)-len(rest)-len(`rel="next"`)]
			next = strings.TrimSuffix(before[strings.LastIndex(before, `href="`)+len(`href="`):], `" `)
		}
	}
	if len(seen) != 360 || pages != 8 {
		t.Errorf("%d reports on %d pages, want 360 on 8", len(seen), pages)
	}
	if page := mustGet(t, c, base+"/reports?app=app1&page=99"); !strings.Contains(page, "why-app1-0.") || strings.Contains(page, `rel="next"`) || !strings.Contains(page, `href="/reports?app=app1"`) {
		t.Error("a page past the end is not the last page of that app")
	}
}

// A report action the app does not name was sent on, and the app had to refuse it.
func TestUnknownReportActionIsRefused(t *testing.T) {
	hop, a, c, base := ownerApp(t)
	var posted []string
	reportsApp(t, a, hop, "onehop", "OneHop", "2026-01-01T10:00:00Z", &posted)
	for _, act := range []string{"banana", "reopen", "confirm"} {
		res, err := c.PostForm(base+"/apps/onehop/reports/7/actions", url.Values{"action": {act}, "kind": {"note"}, "reason": {"fine"}, "ack": {"yes"}, "next": {"/reports"}})
		if err != nil {
			t.Fatal(err)
		}
		if b := body(res); !strings.Contains(b, "OneHop does not know this action") {
			t.Errorf("%s: the reader is not told that the action is unknown", act)
		}
	}
	if len(posted) != 0 {
		t.Errorf("sent to the app: %v", posted)
	}
}

// An address that does not exist was Go's bare "404 page not found", without the menu and in English only.
func TestUnknownAddressHasAPage(t *testing.T) {
	_, _, c, base := ownerApp(t)
	for _, l := range []string{"en", "de"} {
		for _, path := range []string{"/nothing", "/users/1/2/3", "/feedback/1/actions"} {
			at, _ := url.Parse(base)
			c.Jar.SetCookies(at, []*http.Cookie{{Name: langCookie, Value: l, Path: "/"}})
			res, err := c.Get(base + path)
			if err != nil {
				t.Fatal(err)
			}
			if b := body(res); res.StatusCode != 404 || !strings.Contains(b, tl(l, "err.h.no_address")) || !strings.Contains(b, `<nav`) || !strings.Contains(res.Header.Get("Content-Type"), "text/html") {
				t.Errorf("%s in %s: %d %s", path, l, res.StatusCode, res.Header.Get("Content-Type"))
			}
		}
	}
	res, err := http.Get(base + "/nothing") // signed out
	if err != nil {
		t.Fatal(err)
	}
	if b := body(res); res.StatusCode != 404 || strings.Contains(b, `href="/users"`) || !strings.Contains(b, "</html>") || !strings.Contains(b, tl("en", "err.h.no_address")) {
		t.Errorf("signed out: %d", res.StatusCode)
	}
}
