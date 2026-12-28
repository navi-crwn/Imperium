// fakehop plays HOP ID, LinkHop, PixelHop, NoteHop, FileHop and PayHop on localhost so Imperium's UI can
// be developed and screenshotted without the real servers. Sign-in always
// succeeds as an owner with 2FA. Not for production.
//
//	go run ./scripts/fakehop -addr 127.0.0.1:9101 -px 127.0.0.1:9102 -nh 127.0.0.1:9103 -fh 127.0.0.1:9105 -ph 127.0.0.1:9106 [-bulk]
//	HOP_URL=http://127.0.0.1:9101 HOP_SSO_SECRET=<secret> ... bin/imperium -addr 127.0.0.1:9100
package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/navi-crwn/imperium/internal/fakehub"
	"github.com/navi-crwn/imperium/internal/hopproto"
)

var (
	addr     = flag.String("addr", "127.0.0.1:9101", "HOP ID address")
	lhAddr   = flag.String("lh", "127.0.0.1:9104", "LinkHop address")
	pxAddr   = flag.String("px", "127.0.0.1:9102", "PixelHop address")
	nhAddr   = flag.String("nh", "127.0.0.1:9103", "NoteHop address")
	fhAddr   = flag.String("fh", "127.0.0.1:9105", "FileHop address")
	phAddr   = flag.String("ph", "127.0.0.1:9106", "PayHop address")
	secret   = flag.String("secret", "imperium-dev-secret-that-is-long-enough-1234", "Imperium's secret in the registry")
	pxSecret = flag.String("px-secret", "pixelhop-dev-secret-that-is-long-enough-12", "PixelHop's secret")
	nhSecret = flag.String("nh-secret", "notehop-dev-secret-that-is-long-enough-123", "NoteHop's secret")
	fhSecret = flag.String("fh-secret", "filehop-dev-secret-that-is-long-enough-123", "FileHop's secret")
	phSecret = flag.String("ph-secret", "payhop-dev-secret-that-is-long-enough-1234", "PayHop's secret")
	nonces   hopproto.Nonces
	impURL   = flag.String("imp", "http://127.0.0.1:8100", "Imperium's address, where /as/<person> sends the browser to sign in")
)

func flagBool(n string, d bool, u string) *bool { return flag.Bool(n, d, u) }

// hanging holds the addresses of the apps that give no answer; /hang/<app>/on and /hang/<app>/off on HOP ID's address
// switch it. staleQueue makes HOP ID report that its background jobs have stopped (/queue/stale, /queue/ok).
var (
	hanging    sync.Map
	staleQueue atomic.Bool
)

func jsonOut(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }

var ()

func ok(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "data": data})
}

// pageQ is page for a list the q parameter narrows (title, id or owner contain it), as the apps' content lists do.
func pageQ(w http.ResponseWriter, r *http.Request, rows []map[string]any, total int) {
	if q := strings.ToLower(r.URL.Query().Get("q")); q != "" {
		rows = matchQ(rows, q)
		total = len(rows)
	}
	page(w, rows, total)
}

func matchQ(rows []map[string]any, q string) []map[string]any {
	out := []map[string]any{}
	for _, row := range rows {
		hay := strings.ToLower(fmt.Sprint(row["title"], " ", row["id"], " ", row["username"], " ", row["name"], " ", row["email"]))
		if o, ok := row["owner"].(map[string]any); ok {
			hay += " " + strings.ToLower(fmt.Sprint(o["username"]))
		}
		if strings.Contains(hay, q) {
			out = append(out, row)
		}
	}
	return out
}

func page(w http.ResponseWriter, data any, total int) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "data": data, "page": map[string]any{"next": nil, "total": total}})
}

// signed verifies the HOP signature with the given secret, then logs and serves.
func signed(sec string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body)) // the handler may read it again
		if err := nonces.Verify(r, body, "imperium", []string{sec}, time.Minute); err != nil {
			w.WriteHeader(401)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
			return
		}
		log.Printf("%s %s actor=%s", r.Method, r.URL.RequestURI(), r.Header.Get("X-HOP-Actor"))
		if on, _ := hanging.Load(r.Host); on == true {
			if r.Method != http.MethodGet { // carried out, but the answer never comes
				h(httptest.NewRecorder(), r)
			}
			<-r.Context().Done()
			return
		}
		h(w, r)
	}
}

func day(i int) string { return time.Now().UTC().AddDate(0, 0, -i).Format("2006-01-02") }

func series(vals ...int) [][2]any {
	out := make([][2]any, 0, len(vals))
	for i, v := range vals {
		out = append(out, [2]any{day(len(vals) - 1 - i), v})
	}
	return out
}

func main() {
	flag.Parse()
	go func() { log.Fatal(http.ListenAndServe(*pxAddr, pixelhop())) }()
	go func() { log.Fatal(http.ListenAndServe(*nhAddr, notehop())) }()
	go func() { log.Fatal(http.ListenAndServe(*fhAddr, filehop())) }()
	go func() { log.Fatal(http.ListenAndServe(*phAddr, payhop())) }()
	go func() { log.Fatal(http.ListenAndServe(*lhAddr, laravelApp(false))) }()
	log.Printf("fakehop: HOP ID %s, LinkHop %s, PixelHop %s, NoteHop %s, FileHop %s, PayHop %s", *addr, *lhAddr, *pxAddr, *nhAddr, *fhAddr, *phAddr)
	log.Fatal(http.ListenAndServe(*addr, laravelApp(true)))
}

func laravelApp(hub bool) http.Handler {
	m := http.NewServeMux()
	// One click to sign in as one of the demo people: sets the choice, then goes to Imperium's own sign-in.
	m.HandleFunc("GET /as/{who}", func(w http.ResponseWriter, r *http.Request) {
		for sub, p := range demoPeople {
			if p.key == r.PathValue("who") {
				http.SetCookie(w, &http.Cookie{Name: "fakehop_as", Value: sub, Path: "/"})
				http.Redirect(w, r, *impURL+"/auth/sso", http.StatusFound)
				return
			}
		}
		http.NotFound(w, r)
	})
	m.HandleFunc("GET /hang/{app}/{state}", func(w http.ResponseWriter, r *http.Request) {
		at := map[string]*string{"hub": addr, "linkhop": lhAddr, "pixelhop": pxAddr, "notehop": nhAddr, "filehop": fhAddr, "payhop": phAddr}[r.PathValue("app")]
		if at == nil {
			http.NotFound(w, r)
			return
		}
		hanging.Store(*at, r.PathValue("state") == "on")
		fmt.Fprintln(w, "ok")
	})
	m.HandleFunc("GET /queue/{state}", func(w http.ResponseWriter, r *http.Request) {
		staleQueue.Store(r.PathValue("state") == "stale")
		fmt.Fprintln(w, "ok")
	})
	m.HandleFunc("GET /sso/{app}", func(w http.ResponseWriter, r *http.Request) {
		now := time.Now().Unix()
		who := demoPeople[demoSub(r)]
		p := map[string]any{"sub": demoSub(r), "username": who.username, "name": who.name, "email": who.username + "@example.test", "roles": who.roles, "mfa": true, "status": "active",
			"state": r.URL.Query().Get("state"), "iat": now, "exp": now + 120, "jti": fmt.Sprint(now, time.Now().Nanosecond()), "aud": r.PathValue("app"), "v": 2}
		js, _ := json.Marshal(p)
		body := hopproto.B64(js)
		mac := hmac.New(sha256.New, []byte(*secret))
		mac.Write([]byte(body))
		http.Redirect(w, r, r.URL.Query().Get("return_to")+"?ticket="+body+"."+hopproto.B64(mac.Sum(nil)), http.StatusFound)
	})
	s := func(p string, h http.HandlerFunc) { m.HandleFunc(p, signed(*secret, h)) }
	s("GET /api/hop/apps", func(w http.ResponseWriter, r *http.Request) {
		ok(w, []map[string]any{
			{"slug": "linkhop", "name": "LinkHop", "url": "http://" + *lhAddr, "status": "active", "icon": "link", "capabilities": []string{"admin_api", "metrics"}, "secret": *secret, "sort_order": 5},
			{"slug": "pixelhop", "name": "PixelHop", "url": "http://" + *pxAddr, "status": "active", "icon": "image", "capabilities": []string{"account_api", "admin_api", "events", "metrics"}, "secret": *pxSecret, "sort_order": 10},
			{"slug": "notehop", "name": "NoteHop", "url": "http://" + *nhAddr, "status": "active", "icon": "note", "capabilities": []string{"admin_api", "events", "metrics", "zero_knowledge"}, "secret": *nhSecret, "sort_order": 20},
			{"slug": "filehop", "name": "FileHop", "url": "http://" + *fhAddr, "status": "active", "icon": "file", "capabilities": []string{"admin_api", "events", "zero_knowledge"}, "secret": *fhSecret, "sort_order": 25},
			{"slug": "payhop", "name": "PayHop", "url": "http://" + *phAddr, "status": "active", "icon": "qr", "capabilities": []string{"admin_api", "events", "zero_knowledge"}, "secret": *phSecret, "sort_order": 26},
			{"slug": "remotehop", "name": "RemoteHop", "url": "http://127.0.0.1:9", "status": "active", "capabilities": []string{"account_api"}, "sort_order": 30},
			{"slug": "imperium", "name": "Imperium", "url": "x", "status": "active", "hidden": true},
		})
	})
	s("GET /api/hop/health", func(w http.ResponseWriter, r *http.Request) {
		if hub {
			ok(w, map[string]any{"app": "hub", "version": "hub-demo", "db": "ok", "queue": map[bool]string{true: "stale", false: "ok"}[staleQueue.Load()]})
			return
		}
		ok(w, map[string]any{"app": "linkhop", "version": "8a22b3d", "db": "ok"})
	})
	s("GET /api/hop/manifest", func(w http.ResponseWriter, r *http.Request) {
		if hub {
			ok(w, map[string]any{"app": "hub", "name": "HOP ID", "capabilities": []string{"admin_api", "account_server", "metrics"}, "content_types": []any{}})
			return
		}
		ok(w, map[string]any{"app": "linkhop", "name": "LinkHop", "icon": "link", "capabilities": []string{"admin_api", "account_server", "reports", "settings", "search", "metrics"},
			"content_types": []map[string]any{{"type": "link", "label": "Links", "actions": []string{"disable", "enable", "delete", "transfer", "rescan"}}, {"type": "bio", "label": "Bio pages", "actions": []string{"unpublish", "publish", "delete", "transfer"}}},
			"extensions":    []string{"ip", "domains", "queue"}, "settings_schema": []map[string]any{{"key": "seo.site_title", "type": "string"}}})
	})
	s("GET /api/hop/stats", func(w http.ResponseWriter, r *http.Request) {
		if hub {
			ok(w, map[string]any{"kpi": map[string]any{"users": 74, "users_new_7d": 6, "users_suspended": 2}, "series": map[string]any{"signups": series(1, 0, 2, 3, 1, 0, 4, 2, 1, 0, 1, 3, 2, 1)}})
			return
		}
		ok(w, map[string]any{"kpi": map[string]any{"links": 1532, "links_live": 1377, "clicks_30d": 48213, "clicks_today": 1206, "open_reports": 3, "open_flags": 5},
			"series": map[string]any{"clicks": series(1400, 1520, 1310, 1780, 2100, 1900, 1650, 1720, 1580, 1660, 1840, 1990, 1750, 1206)}})
	})
	s("GET /api/hop/search", func(w http.ResponseWriter, r *http.Request) {
		if !*bulk {
			ok(w, []map[string]any{{"kind": "user", "id": "26", "label": "@rani", "sub": "Rani Dewi"}})
			return
		}
		hits := []map[string]any{}
		for _, u := range matchQ(bulkUsers(), strings.ToLower(r.URL.Query().Get("q"))) {
			if len(hits) < 8 {
				hits = append(hits, map[string]any{"kind": "user", "id": u["sub"], "label": fmt.Sprintf("@%s %s <%s>", u["username"], u["name"], u["email"])})
			}
		}
		ok(w, hits)
	})
	s("GET /api/hop/users", func(w http.ResponseWriter, r *http.Request) {
		if *bulk {
			rows := bulkUsers()
			if q := strings.ToLower(r.URL.Query().Get("q")); q != "" {
				rows = matchQ(rows, q)
			}
			pageOf(w, rows, r)
			return
		}
		page(w, []map[string]any{
			{"sub": "26", "username": "rani", "name": "Rani Dewi", "email": "rani@example.test", "status": "active", "roles": []string{}, "verified": true, "created_at": "2026-09-02", "last_login_at": "2026-10-27", "links": 38, "bio_pages": 1},
			{"sub": "31", "username": "budi", "name": "Budi Santoso", "email": "budi@example.test", "status": "suspended", "roles": []string{}, "verified": true, "created_at": "2026-09-14", "last_login_at": "2026-10-20", "links": 410, "bio_pages": 0},
			{"sub": "40", "username": "sari", "name": "Sari", "email": "sari@example.test", "status": "active", "roles": []string{"moderator"}, "verified": false, "created_at": "2026-10-21", "last_login_at": "2026-10-28", "links": 3, "bio_pages": 2},
		}, 74)
	})
	s("GET /api/hop/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		roles := []string{}
		if p, ok := demoPeople[r.PathValue("id")]; ok {
			roles = p.roles // the demo sign-in below; Imperium asks the hub about it every few minutes
		}
		ok(w, map[string]any{"profile": map[string]any{"sub": r.PathValue("id"), "username": "rani", "name": "Rani Dewi", "email": "rani@example.test", "status": "active", "verified": true},
			"counts": map[string]any{"links": 38, "bio_pages": 1, "clicks_30d": 912}, "sessions": map[string]any{"count": 2}, "logins": []map[string]any{{"at": day(0) + "T08:01:00Z", "ip": "203.0.113.7", "country": "ID", "city": "Jakarta", "device": "Desktop", "browser": "Firefox", "provider": "password"}, {"at": day(2) + "T19:30:00Z", "ip": "198.51.100.20", "country": "ID", "city": "Bandung", "device": "Phone", "browser": "Chrome", "provider": "google"}},
			"api_limits": map[string]any{"max_keys": 10}, "tokens": []map[string]any{
				{"id": "7", "name": "deploy script", "service": nil, "scopes": []string{"link:read", "link:create"}, "expires_at": nil, "last_used_at": day(1) + "T08:00:00Z", "created_at": day(40) + "T09:00:00Z"},
				{"id": "8", "name": "ShareX", "service": nil, "scopes": []string{"pixel:upload"}, "expires_at": day(-90) + "T09:00:00Z", "last_used_at": nil, "created_at": day(12) + "T09:00:00Z"},
				{"id": "9", "name": "BioHop", "service": "biohop", "scopes": []string{"link:read", "link:create"}, "expires_at": nil, "last_used_at": day(0) + "T01:00:00Z", "created_at": day(30) + "T09:00:00Z"}}, "activity": []any{}, "roles": roles, "notes": []any{}, "recent_links": []any{}})
	})
	s("GET /api/hop/audit", func(w http.ResponseWriter, r *http.Request) {
		if *bulk {
			ok(w, bulkAudit())
			return
		}
		ok(w, []map[string]any{{"created_at": day(0) + "T08:12:00Z", "actor": "1:superadmin", "app_slug": "imperium", "action": "link.disable", "target_type": "link", "target_id": "9", "reason": "phishing"}})
	})
	s("GET /api/hop/content", func(w http.ResponseWriter, r *http.Request) {
		if *bulk && r.URL.Query().Get("type") != "bio" {
			rows := bulkLinks()
			if q := strings.ToLower(r.URL.Query().Get("q")); q != "" {
				rows = matchQ(rows, q)
			}
			pageOf(w, rows, r)
			return
		}
		if r.URL.Query().Get("type") == "bio" {
			pageQ(w, r, []map[string]any{{"id": "7", "type": "bio", "title": "Rani · tautan", "owner": map[string]any{"sub": "26", "username": "rani"}, "status": "published", "views": 1200, "created_at": day(9) + "T10:00:00Z", "url": "https://hel.ink/b/rani"}}, 41)
			return
		}
		pageQ(w, r, []map[string]any{
			{"id": "1532", "type": "link", "title": "/promo-oktober", "owner": map[string]any{"sub": "26", "username": "rani"}, "status": "live", "clicks": 312, "created_at": day(0) + "T07:40:00Z", "url": "https://hel.ink/promo-oktober"},
			{"id": "1531", "type": "link", "title": "/x9k2", "owner": nil, "status": "live", "clicks": 4, "created_at": day(0) + "T06:12:00Z", "url": "https://hel.ink/x9k2", "flags": []string{"guest"}},
			{"id": "1530", "type": "link", "title": "/login-bank-verify", "owner": map[string]any{"sub": "31", "username": "budi"}, "status": "disabled", "clicks": 88, "created_at": day(1) + "T22:05:00Z", "url": "https://hel.ink/login-bank-verify", "flags": []string{"phishing", "password"}},
			{"id": "1529", "type": "link", "title": "/undangan-nikah", "owner": map[string]any{"sub": "40", "username": "sari"}, "status": "live", "clicks": 1911, "created_at": day(2) + "T13:30:00Z", "url": "https://hel.ink/undangan-nikah"},
			{"id": "1528", "type": "link", "title": "/menu-warung", "owner": map[string]any{"sub": "40", "username": "sari"}, "status": "live", "clicks": 230, "created_at": day(3) + "T09:00:00Z", "url": "https://hel.ink/menu-warung"},
		}, 1532)
	})
	s("GET /api/hop/content/{type}/{id}", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"id": r.PathValue("id"), "type": r.PathValue("type"), "title": "/login-bank-verify", "slug": "login-bank-verify", "target_url": "https://bad.example/verify", "owner": map[string]any{"sub": "31", "username": "budi"}, "status": "disabled", "flags": []string{"phishing"}, "clicks": 88})
	})
	s("GET /api/hop/reports", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("status") == "closed" {
			page(w, []any{}, 0)
			return
		}
		page(w, []map[string]any{
			{"kind": "flag", "id": "3", "subject": map[string]any{"type": "link", "id": "1530"}, "score": 80, "summary": "phishing words, password field", "status": "open", "created_at": day(1) + "T22:06:00Z"},
			{"kind": "report", "id": "12", "subject": map[string]any{"type": "link", "id": "1531"}, "reason": "spam", "reporter": "guest", "status": "open", "created_at": day(0) + "T05:00:00Z"},
			{"kind": "flag", "id": "4", "subject": map[string]any{"type": "bio", "id": "7"}, "score": 35, "summary": "adult keywords", "status": "open", "created_at": day(2) + "T01:00:00Z"},
		}, 3)
	})
	s("GET /api/hop/settings", func(w http.ResponseWriter, r *http.Request) {
		if *bulk {
			ok(w, bulkSettings())
			return
		}
		ok(w, []map[string]any{{"key": "seo.site_title", "type": "string", "value": "LinkHop", "description": "Site & SEO: site title"}, {"key": "turnstile", "type": "bool", "value": true, "readonly": true, "description": "Cloudflare Turnstile"}})
	})
	s("GET /api/hop/x/ip", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"bans": []map[string]any{{"id": 1, "ip": "203.0.113.9", "reason": "spam burst", "expires_at": nil, "created_at": day(3) + "T00:00:00Z"}},
			"watchlist": []map[string]any{{"id": 5, "ip": "198.51.100.4", "user": "budi", "reason": "failed logins", "attempts": 14, "last_attempt_at": day(0) + "T02:00:00Z"}}})
	})
	s("GET /api/hop/x/domains", func(w http.ResponseWriter, r *http.Request) {
		if *bulk {
			page(w, bulkDomains(), 55)
			return
		}
		page(w, []map[string]any{{"id": 1, "domain": "bad.example", "match_type": "wildcard", "category": "phishing", "notes": "", "created_at": day(5) + "T00:00:00Z"}}, 1)
	})
	s("GET /api/hop/x/queue", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"worker": "ok", "heartbeat_at": time.Now().UTC().Add(-40 * time.Second).Format(time.RFC3339), "pending": 2, "failed": 0, "abuse_scan_at": time.Now().UTC().Add(-50 * time.Minute).Format(time.RFC3339)})
	})
	if hub {
		// The announcements admin API: not in HOP ID yet, so fakehop answers by the contract (docs/announcements-contract.md).
		announcements().Register(m, "/api/hop", func(h fakehub.Handler) http.HandlerFunc {
			return signed(*secret, func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				h(w, r, b)
			})
		})
		// The feedback inbox: the routes the hub has to offer for HOP ID's feedback form (internal/fakehub/feedback.go).
		feedback().Register(m, "/api/hop", func(h fakehub.Handler) http.HandlerFunc {
			return signed(*secret, func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				h(w, r, b)
			})
		})
	}
	m.HandleFunc("POST /api/hop/", signed(*secret, func(w http.ResponseWriter, r *http.Request) { ok(w, map[string]any{}) }))
	m.HandleFunc("PUT /api/hop/", signed(*secret, func(w http.ResponseWriter, r *http.Request) { ok(w, map[string]any{}) }))
	return m
}

func pixelhop() http.Handler {
	m := http.NewServeMux()
	s := func(p string, h http.HandlerFunc) { m.HandleFunc(p, signed(*pxSecret, h)) }
	s("GET /hop/health", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"app": "pixelhop", "version": "3.7.0", "db": "ok"})
	})
	s("GET /hop/manifest", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"app": "pixelhop", "name": "PixelHop", "icon": "image", "capabilities": []string{"admin_api", "events", "account_api", "metrics"},
			"content_types":   []map[string]any{{"type": "image", "label": "Images", "actions": []string{"hide", "unhide", "delete", "ban_ip", "transfer"}}, {"type": "album", "label": "Albums", "actions": []string{"delete", "transfer"}}},
			"extensions":      []string{"ip"},
			"settings_schema": []map[string]any{{"key": "guest_uploads", "type": "bool", "description": "Let visitors upload without an account"}, {"key": "announcement", "type": "string", "description": "Banner shown on every page"}},
			"actions":         map[string]any{"user": []string{"suspend", "lock", "activate"}, "report": []string{"dismiss", "resolve", "delete"}, "content": []string{"hide", "unhide", "delete", "ban_ip", "transfer"}}})
	})
	s("GET /hop/stats", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"kpi": map[string]any{"users": 212, "images": 8431, "videos": 120, "pdfs": 44, "content": 8595, "albums": 310, "bytes": 23_622_320_128, "views": 1_204_550, "uploads_today": 37, "open_reports": 2, "bans": 4, "guest_uploads": 1, "disk_free_bytes": 61_000_000_000, "disk_total_bytes": 160_000_000_000},
			"series": map[string]any{"uploads": series(40, 52, 31, 60, 72, 48, 55, 61, 44, 39, 58, 70, 66, 37), "bytes": series(90e6, 120e6, 70e6, 150e6, 160e6, 110e6, 130e6, 140e6, 100e6, 95e6, 125e6, 170e6, 150e6, 80e6)}, "step": "day"})
	})
	s("GET /hop/content", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("type") == "album" {
			pageQ(w, r, []map[string]any{{"id": "a1", "type": "album", "title": "Liburan Bali", "owner": map[string]any{"sub": "26", "username": "rani"}, "status": "public", "size": 420_000_000, "created_at": day(4) + "T10:00:00Z"}}, 310)
			return
		}
		pageQ(w, r, []map[string]any{
			{"id": "k3f9a", "type": "image", "title": "sunset.jpg", "owner": map[string]any{"sub": "26", "username": "rani"}, "status": "live", "size": 2_480_000, "views": 310, "created_at": day(0) + "T07:10:00Z", "url": "http://" + *pxAddr + "/i/k3f9a"},
			{"id": "p0q2z", "type": "image", "title": "IMG_2231.png", "owner": nil, "status": "hidden", "size": 5_100_000, "views": 12, "created_at": day(0) + "T05:42:00Z", "flags": []string{"reported"}},
			{"id": "m7x1c", "type": "image", "title": "menu.pdf", "owner": map[string]any{"sub": "40", "username": "sari"}, "status": "live", "size": 880_000, "views": 1_920, "created_at": day(1) + "T19:00:00Z"},
			{"id": "d4r8t", "type": "image", "title": "clip.mp4", "owner": map[string]any{"sub": "31", "username": "budi"}, "status": "live", "size": 48_000_000, "views": 77, "created_at": day(2) + "T12:00:00Z"},
		}, 8431)
	})
	s("GET /hop/content/{type}/{id}", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"id": r.PathValue("id"), "type": r.PathValue("type"), "title": "IMG_2231.png", "owner": nil, "status": "hidden", "size": 5_100_000, "views": 12, "sha256": "ab12…", "backend": "local"})
	})
	s("GET /hop/reports", func(w http.ResponseWriter, r *http.Request) {
		page(w, []map[string]any{
			{"id": 41, "kind": "image", "image": map[string]any{"id": "p0q2z", "url": "http://" + *pxAddr + "/i/p0q2z"}, "reason": "nudity", "note": "", "ip": "198.51.100.7", "status": "open", "created": day(0) + "T05:50:00Z"},
			{"id": 40, "kind": "image", "image": map[string]any{"id": "d4r8t", "url": "http://" + *pxAddr + "/i/d4r8t"}, "reason": "copyright", "note": "film clip", "ip": "203.0.113.2", "status": "open", "created": day(1) + "T15:00:00Z"},
		}, 2)
	})
	s("GET /hop/settings", func(w http.ResponseWriter, r *http.Request) {
		ok(w, []map[string]any{
			{"key": "guest_uploads", "type": "bool", "value": true, "description": "Let visitors upload without an account"},
			{"key": "guest_ttl_days", "type": "int", "value": 30, "description": "Days a new guest upload stays online, 0 = until deleted; existing files are not changed (PIXELHOP_GUEST_TTL_DAYS)"},
			{"key": "registration", "type": "bool", "value": true, "description": "Let people create accounts"},
			{"key": "read_only", "type": "bool", "value": false, "description": "Maintenance: pause uploads; everything already online keeps working"},
			{"key": "announcement", "type": "string", "value": "", "description": "Banner shown on every page (empty = none)"},
			{"key": "seo_title", "type": "string", "value": "PixelHop", "description": "Title of the home page"},
			{"key": "max_upload_mb", "type": "int", "value": 20, "readonly": true, "restart_required": true, "description": "Largest picture, in MB (PIXELHOP_MAX_UPLOAD_MB)"},
			{"key": "storage", "type": "string", "value": "local", "readonly": true, "restart_required": true, "description": "Where new uploads go (PIXELHOP_STORAGE)"},
			{"key": "turnstile", "type": "bool", "value": true, "readonly": true, "restart_required": true, "description": "Cloudflare Turnstile configured"},
		})
	})
	s("GET /hop/x/ip", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"bans": []map[string]any{{"ip": "203.0.113.2", "reason": "copyright spam", "created_at": day(1) + "T15:30:00Z"}, {"ip": "198.51.100.7", "reason": "nudity uploads", "created_at": day(0) + "T06:00:00Z"}}})
	})
	m.HandleFunc("POST /hop/", signed(*pxSecret, func(w http.ResponseWriter, r *http.Request) { ok(w, map[string]any{}) }))
	m.HandleFunc("PUT /hop/", signed(*pxSecret, func(w http.ResponseWriter, r *http.Request) { ok(w, map[string]any{}) }))
	return m
}

func notehop() http.Handler {
	m := http.NewServeMux()
	s := func(p string, h http.HandlerFunc) { m.HandleFunc(p, signed(*nhSecret, h)) }
	s("GET /hop/health", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"app": "notehop", "version": "29f463b", "db": "ok"})
	})
	s("GET /hop/manifest", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"app": "notehop", "name": "NoteHop", "icon": "note", "capabilities": []string{"admin_api", "events", "metrics", "zero_knowledge"},
			"content_types":   []map[string]any{{"type": "note", "label": "Notes", "actions": []string{"delete", "takedown", "freeze", "set_expiry", "release_slug"}}, {"type": "file", "label": "Attachments", "actions": []string{"delete"}}},
			"extensions":      []string{"names", "files", "realtime", "integrations"},
			"settings_schema": []map[string]any{{"key": "rate_limit_per_min", "type": "int"}},
			"actions":         map[string]any{"user": []string{"revoke_sessions", "purge"}, "report": []string{"dismiss", "resolve", "takedown"}}})
	})
	s("GET /hop/stats", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"kpi": map[string]any{"users": 58, "users_sso": 51, "notes": 3120, "notes_encrypted": 2890, "notes_public": 230, "notes_owned": 1402, "notes_burn": 96, "files": 410, "files_bytes": 1_395_864_371, "files_budget_bytes": 10_737_418_240, "live_rooms": 3, "slug_holds": 2, "reports_open": 1, "takedowns": 4},
			"series": map[string]any{"notes_created": series(20, 31, 18, 42, 55, 39, 27, 33, 48, 29, 36, 61, 44, 25)}})
	})
	s("GET /hop/content", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("type") == "file" {
			pageQ(w, r, []map[string]any{{"id": "f1", "type": "file", "title": "backup.zip", "owner": map[string]any{"sub": "40", "username": "sari"}, "status": "live", "size": 240_000_000, "created_at": day(3) + "T10:00:00Z"}}, 410)
			return
		}
		pageQ(w, r, []map[string]any{
			{"id": "3120", "type": "note", "title": "(terenkripsi)", "owner": map[string]any{"sub": "26", "username": "rani"}, "status": "encrypted", "size": 2_048, "views": 3, "created_at": day(0) + "T08:00:00Z", "flags": []string{"burn"}},
			{"id": "3119", "type": "note", "title": "Daftar belanja", "owner": nil, "status": "public", "size": 512, "views": 41, "created_at": day(0) + "T06:30:00Z", "url": "http://" + *nhAddr + "/n/3119"},
			{"id": "3118", "type": "note", "title": "(terenkripsi)", "owner": map[string]any{"sub": "40", "username": "sari"}, "status": "encrypted", "size": 90_000, "views": 0, "created_at": day(1) + "T21:00:00Z"},
		}, 3120)
	})
	s("GET /hop/content/{type}/{id}", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"id": r.PathValue("id"), "type": "note", "title": "Daftar belanja", "status": "public", "views": 41})
	})
	s("GET /hop/reports", func(w http.ResponseWriter, r *http.Request) {
		page(w, []map[string]any{{"id": "9", "kind": "note", "subject": map[string]any{"type": "note", "id": "3119"}, "reason": "spam", "status": "open", "created_at": day(0) + "T07:00:00Z"}}, 1)
	})
	s("GET /hop/settings", func(w http.ResponseWriter, r *http.Request) {
		ok(w, []map[string]any{{"key": "rate_limit_per_min", "type": "int", "value": 60, "description": "Requests per minute per IP"}})
	})
	s("GET /hop/x/names", func(w http.ResponseWriter, r *http.Request) {
		if *bulk {
			ok(w, bulkNames())
			return
		}
		ok(w, map[string]any{"holds": []map[string]any{{"slug": "konten-buruk", "reason": "takedown", "until": day(-20)}, {"slug": "admin", "reason": "reserved", "until": nil}}, "reserved": []string{"admin", "api", "login"}})
	})
	s("GET /hop/x/files", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"count": 410, "bytes": 1_395_864_371, "budget_bytes": 10_737_418_240, "largest": []map[string]any{{"id": "f1", "name": "backup.zip", "bytes": 240_000_000, "note": "3002"}}})
	})
	s("GET /hop/x/realtime", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"rooms": 3, "clients": 7, "messages_1h": 412, "uptime_s": 86_400 * 3})
	})
	s("GET /hop/x/integrations", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"webhooks": []map[string]any{{"id": "w1", "url": "https://hooks.example/notehop", "events": "note.created", "failures": 0}}})
	})
	m.HandleFunc("POST /hop/", signed(*nhSecret, func(w http.ResponseWriter, r *http.Request) { ok(w, map[string]any{}) }))
	m.HandleFunc("PUT /hop/", signed(*nhSecret, func(w http.ResponseWriter, r *http.Request) { ok(w, map[string]any{}) }))
	return m
}

// filehop answers like FileHop: no content to moderate (files never reach the
// server), so only health, manifest, stats and users.
func filehop() http.Handler {
	m := http.NewServeMux()
	s := func(p string, h http.HandlerFunc) { m.HandleFunc(p, signed(*fhSecret, h)) }
	s("GET /hop/health", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"app": "filehop", "version": "0.2.0", "db": "ok", "storage": "none", "sso": "ok"})
	})
	s("GET /hop/manifest", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"app": "filehop", "name": "FileHop", "icon": "file", "capabilities": []string{"admin_api", "events", "zero_knowledge"},
			"content_types": []any{}, "actions": map[string]any{"user": []string{"revoke_sessions"}}})
	})
	s("GET /hop/stats", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"app": "filehop", "totals": map[string]any{"users": 12, "users_suspended": 0, "sessions_live": 9, "users_active_30d": 11}, "files_stored": 0})
	})
	s("GET /hop/users/{sub}", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"sub": r.PathValue("sub"), "id": 1, "name": "Superadmin", "status": "active", "created_at": day(3) + "T09:00:00Z", "last_seen_at": day(0) + "T08:00:00Z", "content": map[string]int{}})
	})
	m.HandleFunc("POST /hop/", signed(*fhSecret, func(w http.ResponseWriter, r *http.Request) { ok(w, map[string]any{}) }))
	return m
}

// payhop answers like PayHop: accounts and sessions only. It also counts saved payment methods and
// bills, which Imperium must not show; the numbers are here so that stays checked by eye.
func payhop() http.Handler {
	m := http.NewServeMux()
	s := func(p string, h http.HandlerFunc) { m.HandleFunc(p, signed(*phSecret, h)) }
	s("GET /hop/health", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"app": "payhop", "version": "0.3.0", "db": "ok", "storage": "encrypted", "sso": "ok"})
	})
	s("GET /hop/manifest", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"app": "payhop", "name": "PayHop", "icon": "qr", "capabilities": []string{"admin_api", "events", "zero_knowledge"},
			"content_types": []any{}, "actions": map[string]any{"user": []string{"revoke_sessions"}}})
	})
	s("GET /hop/stats", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"app": "payhop", "totals": map[string]any{"users": 8, "users_suspended": 0, "sessions_live": 3, "users_active_30d": 5, "methods_saved": 4, "bills_saved": 40}})
	})
	s("GET /hop/users/{sub}", func(w http.ResponseWriter, r *http.Request) {
		ok(w, map[string]any{"sub": r.PathValue("sub"), "id": 1, "name": "Superadmin", "status": "active", "created_at": day(2) + "T09:00:00Z", "last_seen_at": day(0) + "T08:00:00Z", "content": map[string]int{}})
	})
	m.HandleFunc("POST /hop/", signed(*phSecret, func(w http.ResponseWriter, r *http.Request) { ok(w, map[string]any{}) }))
	return m
}

// demoPeople are the accounts the hub signs in: /as/<key> picks one (the owner when nothing was picked).
var demoPeople = map[string]struct {
	key, username, name string
	roles               []string
}{
	"1": {"owner", "helena", "Helena", []string{"owner"}},
	"2": {"moderator", "dewi", "Dewi", []string{"moderator"}},
	"3": {"support", "sari", "Sari", []string{"support"}},
	"4": {"pixelhop-admin", "rama", "Rama", []string{"admin:pixelhop"}},
	"5": {"admin", "adi", "Adi", []string{"admin"}},
	"6": {"payhop-admin", "bayu", "Bayu", []string{"admin:payhop"}},
}

func demoSub(r *http.Request) string {
	if c, err := r.Cookie("fakehop_as"); err == nil {
		if _, ok := demoPeople[c.Value]; ok {
			return c.Value
		}
	}
	return "1"
}
