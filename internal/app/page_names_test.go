package app

import (
	"regexp"
	"strings"
	"testing"
)

var (
	emptyHead = regexp.MustCompile(`<th[^>]*></th>`)
	emptyLink = regexp.MustCompile(`<a [^>]*>[\s↗]*</a>`)
	oneTitle  = regexp.MustCompile(`<h1[ >]`)
	pageTitle = regexp.MustCompile(`<title>([^<]*)</title>`)
)

// A page has one main heading, every column and link has a name, and the title of the browser tab is in the reader's
// language and names the item. The dashboard of PixelHop and NoteHop had empty links in its list of reports.
func TestPagesNameTheirPartsAndTheirTab(t *testing.T) {
	e := newAnnEnv(t, "owner")
	waitRegistrySynced(t, e.a, e.hop)
	e.a.cfg.Lang = "de"
	for path, title := range map[string]string{
		"/": "", "/users": "", "/users/26": "", "/content": "", "/reports": "", "/apps": "", "/notifications": "", "/announcements": "",
		"/apps/pixelhop": "", "/apps/pixelhop/content?type=image": "PixelHop · Bilder", "/apps/pixelhop/content/image/img1": "PixelHop · cat.jpg",
		"/apps/pixelhop/reports": "PixelHop · Meldungen", "/apps/pixelhop/settings": "PixelHop · Einstellungen",
	} {
		code, b := e.get(t, path)
		if code != 200 {
			t.Errorf("GET %s: %d", path, code)
			continue
		}
		if n := len(oneTitle.FindAllString(b, -1)); n != 1 {
			t.Errorf("GET %s has %d main headings", path, n)
		}
		if x := emptyHead.FindString(b); x != "" {
			t.Errorf("GET %s: a column without a name: %s", path, x)
		}
		if x := emptyLink.FindString(b); x != "" {
			t.Errorf("GET %s: a link without a name: %s", path, x)
		}
		if !strings.Contains(b, `<body data-no-pic="Keine Vorschau verfügbar">`) { // app.js puts it where a preview cannot be loaded
			t.Errorf("GET %s lacks the text for a preview that cannot be loaded", path)
		}
		if got := pageTitle.FindStringSubmatch(b)[1]; title != "" && !strings.HasPrefix(got, title) {
			t.Errorf("GET %s: the tab says %q, want %q", path, got, title)
		}
	}
}
