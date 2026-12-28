package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/navi-crwn/imperium/internal/db"
)

// appFields is what the apps send with an item, in a list of an extension and as a state, an option or a flag, read from
// their API code (PixelHop hopImageRow and hopAlbumRow, NoteHop hopNoteRow and /x/…, LinkHop HopContentController and
// GuestDigest, BioHop HopBioController). A name an app adds belongs here and in text_fields.go.
var appFields = map[string]string{
	"pixelhop": `kind hidden_reason direct_url ip mime width height views expires album_id content_warning warning_reason
		content_warning_locked count description admin_note size image video pdf album hidden private password listed adult nsfw
		sensitive visible bans covers reason expires_at created_at`,
	"notehop": `encrypted password max_views expires updated last_open links features content_warning warning_reason public
		frozen burn lock_at open_at sign_off ip_allow reset dms watermark watch profile token mode read edit file size created
		blocked_count hold_days holds min_slug reserved takedown_holds until slug username owner budget_bytes bytes count
		file_mb note_limit_bytes per_account_mb per_ip_mb ttl_hours uploads_available rooms note_id peers nearby_rooms inboxes
		webhooks telegram ssh on addr chats pending private_hooks`,
	"linkhop": `slug target_url clicks expires_at tags password redirect_type custom_title safety status threat scanned_at
		findings reports live scheduled expired disabled safe pending flagged suspicious safety:pending safety:flagged
		safety:suspicious malware social_engineering unwanted_software blocks theme adult noindex url type is_active published draft reporter reason subject score action
		summary open closed investigating confirmed dismissed suspended purged held marked bans watchlist user attempts
		last_attempt_at domain match_type category notes exact wildcard worker heartbeat_at failed abuse_scan_at ok stale
		total_links total_clicks clicks_30d countries country country_name top_links referrers referer generated_at guest_links
		cleared creators flags spike spikes spike_threshold domains links`,
	"biohop": `description theme custom_css adult content_warning warning_reason password seo_noindex blocks findings views
		blocks_count updated_at block_type page position embed_type embed_url thumbnail_url custom_icon media_url clicks active
		disabled published draft noindex`,
}

func TestEveryFieldAnAppSendsHasAName(t *testing.T) {
	for app, names := range appFields {
		for _, k := range strings.Fields(names) {
			for _, l := range langOrder {
				if _, ok := known(l, k); ok || sameField[k] != "" && tl(l, sameField[k]) != sameField[k] {
					continue
				}
				if v, ok := strings.CutPrefix(k, "safety:"); ok {
					if _, ok := known(l, v); ok {
						continue
					}
				}
				t.Errorf("%s: %q has no name in %s, a reader sees %q", app, k, l, keyLabel(l, k))
			}
		}
	}
	if got := keyLabel("de", "safety:pending"); got != "Sicherheitsprüfung: Wartet" {
		t.Errorf("LinkHop's safety flag reads %q", got)
	}
}

func TestItemPageShowsNoRawValues(t *testing.T) {
	hop := newFakeHop(t)
	a, srv := newApp(t, hop)
	defer srv.Close()
	wants := map[string][]string{
		"notehop":  {"Eingefroren", "2027-01-31 08:00", "Wasserzeichen", "Adresse: plan-x", "Erlaubt: Ändern"},
		"linkhop":  {"Geplant", "Bedrohung: Phishing", "one, two", "1307", "Sicherheitsprüfung: Wartet", "Looks like a bank", "Punkte: 80", "Zurückgehalten"},
		"pixelhop": {`href="/apps/pixelhop/content/album/al5"`, "Breite (Pixel) | 1.200", "Dateityp | image/png", "| An"},
	}
	for app, item := range map[string]string{
		"notehop": `{"id":"9","type":"note","title":"Plan","status":"frozen","encrypted":true,"max_views":1,"expires":"2027-01-31T08:00:00Z",
			"updated":"2026-12-02T09:30:00Z","last_open":"2026-12-03T10:00:00Z","links":[{"token":"plan","mode":"read"},{"token":"plan-x","mode":"edit"}],
			"features":["lock_at","watermark"],"flags":["lock_at","watermark"]}`,
		"linkhop": `{"id":"4","type":"link","title":"Sale","status":"scheduled","target_url":"https://shop.example/a","redirect_type":"1307","tags":["one","two"],
			"safety":{"status":"pending","threat":"SOCIAL_ENGINEERING","scanned_at":"2026-12-02T09:30:00Z"},"flags":["safety:pending"],
			"findings":[{"kind":"flag","id":"3","subject":{"type":"link","id":"4"},"score":80,"action":"held","summary":"Looks like a bank","status":"open","created_at":"2026-12-02T00:00:00Z"}]}`,
		"pixelhop": `{"id":"k3","type":"image","title":"cat","status":"hidden","album_id":"al5","width":1200,"mime":"image/png","content_warning_locked":true}`,
	} {
		var it row
		if err := json.Unmarshal([]byte(item), &it); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("GET", "/", nil)
		r.AddCookie(&http.Cookie{Name: "hop_lang", Value: "de"})
		p := a.itemDetailPage(r, &db.App{Slug: app, Name: appName(app)}, &Manifest{}, it.Type, it.ID, it, "", false)
		var page strings.Builder
		for _, c := range p.Chips {
			page.WriteString(c.Label + "\n")
		}
		for _, s := range p.Sections {
			for _, kv := range s.KV {
				page.WriteString(kv.K + " | " + string(kv.V) + "\n")
			}
		}
		out := page.String()
		for _, raw := range []string{"{", "[", "&#34;", "T08:00:00Z<", "T09:30", "lock_at", "Lock at", "Frozen", "Scheduled", "Safety", "Mime", "Album id"} {
			if strings.Contains(strings.ReplaceAll(out, `datetime="2026-12-02T09:30:00Z"`, ""), raw) {
				t.Errorf("%s: the page shows %q:\n%s", app, raw, out)
			}
		}
		for _, want := range wants[app] {
			if !strings.Contains(out, want) {
				t.Errorf("%s: %q is missing:\n%s", app, want, out)
			}
		}
	}
}

func TestListsShowSizesAndWords(t *testing.T) {
	got := tables("de", map[string]any{
		"domains":  []any{map[string]any{"domain": "a.example", "match_type": "wildcard", "created_at": "2026-12-23T00:00:00Z"}},
		"referers": []any{map[string]any{"referer": "x.example", "bytes": 5242880.0}},
	})
	if s := strings.Join(got[0].Rows[0], "|"); s != "2026-12-23 00:00 UTC|a.example|Mit Subdomains" {
		t.Errorf("blocked domain: %s", s)
	}
	if s := got[1].Rows[0][0]; !strings.HasPrefix(s, "5") || !strings.Contains(s, "MB") {
		t.Errorf("a size reads %q", s)
	}
}
