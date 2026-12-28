package app

import (
	"strings"
	"testing"
)

// The first words of a NoteHop note are not the address of a picture, on no page.
func TestNoteTextIsNotLoadedAsAPicture(t *testing.T) {
	e := newAnnEnv(t, "owner")
	notes := `[{"id":"1","type":"note","title":"Shopping","preview":"Buy milk today","url":"https://note.example.test/aaa","status":"public","created":"2026-10-21T10:00:00Z"},
		{"id":"2","type":"note","title":"Only an address","preview":"https://tracker.example.test/x.gif","url":"https://note.example.test/bbb","status":"public","created":"2026-10-21T10:00:00Z"},
		{"id":"3","type":"image","title":"cat","preview":"https://pix.example.test/t/cat.jpg","url":"https://pix.example.test/cat","status":"live","created":"2026-10-21T10:00:00Z"}]`
	pixelAnswers(t, e, map[string]string{"/hop/manifest": `{"app":"pixelhop","name":"PixelHop","content_types":[{"type":"note","label":"Notes","actions":["delete"]}],"extensions":[]}`,
		"/hop/content": notes, "/hop/content/note/2": `{"id":"2","type":"note","title":"Only an address","preview":"https://tracker.example.test/x.gif","url":"https://note.example.test/bbb"}`,
		"/hop/stats": `{"kpi":{}}`})
	for _, p := range []string{"/apps/pixelhop", "/apps/pixelhop/content?type=note", "/apps/pixelhop/content/note/2", "/content", "/search?q=address"} {
		code, page := e.get(t, p)
		if code != 200 || strings.Contains(page, `src="Buy milk`) || strings.Contains(page, `src="https://tracker`) {
			t.Errorf("%s (%d) loads the text of a note as a picture", p, code)
		}
		if !strings.HasSuffix(p, "/2") && !strings.Contains(page, `src="https://pix.example.test/t/cat.jpg"`) {
			t.Errorf("%s lost the real picture", p)
		}
	}
}

// No link to a page that is known to answer "not found".
func TestRowsLinkOnlyToPagesThatOpen(t *testing.T) {
	r := func(extra map[string]any) row {
		return row{Type: "note", URL: "https://note.example.test/a", Views: 3, Extra: extra}
	}
	for name, tc := range map[string]struct {
		r    row
		open bool
	}{
		"plain":           {r(map[string]any{"expires": "", "max_views": 0.0}), true},
		"expired":         {r(map[string]any{"expires": "2020-01-01T00:00:00Z"}), false},
		"expires later":   {r(map[string]any{"expires": "2099-01-01T00:00:00Z"}), true},
		"read out":        {r(map[string]any{"max_views": 3.0}), false},
		"one read left":   {r(map[string]any{"max_views": 4.0}), true},
		"owner suspended": {row{URL: "https://x.example.test", Owner: map[string]any{"status": "suspended"}}, false},
	} {
		if got := tc.r.openURL() != ""; got != tc.open {
			t.Errorf("%s: link=%v, want %v", name, got, tc.open)
		}
	}
}

// LinkHop reports people and single blocks of a bio page too; those have no content page.
func TestReportSubjectsLinkToPagesThatExist(t *testing.T) {
	m := &Manifest{ContentTypes: []ContentType{{Type: "link"}, {Type: "bio"}}}
	row := func(typ string) map[string]any {
		return map[string]any{"id": "9", "subject": map[string]any{"type": typ, "id": 12.0}}
	}
	for _, tc := range []struct {
		typ    string
		people bool
		href   string
	}{{"link", true, "/apps/linkhop/content/link/12"}, {"user", true, "/users/12"}, {"user", false, ""}, {"bio_link", true, ""}} {
		h, name := reportPreview("en", "linkhop", m, tc.people, row(tc.typ))
		if got := string(h); (tc.href == "") == strings.Contains(got, "href") || !strings.Contains(got, tc.href) || name == "" {
			t.Errorf("%s (people=%v): %s", tc.typ, tc.people, got)
		}
	}
}
