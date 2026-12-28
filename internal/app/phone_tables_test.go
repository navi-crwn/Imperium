package app

import (
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Free text wraps, lists are cards on a phone with a name in front of each value, and a chart is one picture with a
// text instead of a row of tab stops.
func TestListsFitTheScreen(t *testing.T) {
	e := newAnnEnv(t, "owner")
	pixelAnswers(t, e, map[string]string{
		"/hop/manifest": `{"app":"pixelhop","name":"PixelHop","content_types":[{"type":"image","label":"Images"}],"extensions":["ip"],"actions":{"report":["dismiss"]}}`,
		"/hop/stats":    `{"series":{"uploads":[["2026-10-20",2],["2026-10-21",3]]}}`, "/hop/content": `[{"id":"a","type":"image","title":"cat","status":"live","views":3}]`,
		"/hop/reports": `[{"id":"1","kind":"image","subject":{"type":"image","id":"a"},"reason":"a long reason"}]`, "/hop/x/ip": `{"bans":[{"ip":"203.0.113.9","reason":"scan"}]}`,
	})
	for p, want := range map[string][]string{
		"/reports":               {`<td class="small txt-wrap" data-label="Reason / summary">a long reason</td>`},
		"/apps/pixelhop/reports": {`<td class="small txt-wrap" data-label="Reason / summary">a long reason</td>`},
		"/apps/pixelhop/x/ip":    {`<table class="fit list cards">`, `data-label="Reason">scan</td>`},
		"/apps/pixelhop":         {`<table class="fit list cards">`, `data-label="Status"`, `class="bars" role="img" aria-label="`},
		"/apps":                  {`apps-table cards"`},
	} {
		_, page := e.get(t, p)
		for _, w := range want {
			if !strings.Contains(page, w) {
				t.Errorf("%s lacks %s", p, w)
			}
		}
		if strings.Contains(page, `tabindex="0" aria-label`) {
			t.Errorf("%s: every bar of the chart is a tab stop", p)
		}
	}
}

// The activity log wraps a normal reason, every list with columns becomes cards when it is too wide (the script looks for
// table.cards), no heading is empty, the two page navigations have two names, and the account page breaks a long address.
func TestLongTextsStayInsideTheirBox(t *testing.T) {
	e := newAnnEnv(t, "owner")
	reason := strings.Repeat("a normal reason ", 10)
	for i := 0; i < 30; i++ {
		e.a.db.AddAudit(t.Context(), &dbAudit{ActorSub: "1", ActorName: "owner", App: "hop", Action: "revoke_sessions", Target: "user:26", Detail: map[string]any{"reason": reason}, OK: true})
	}
	_, page := e.get(t, "/audit")
	if !strings.Contains(page, `<td class="txt-wrap wide" data-label="What">`) || !strings.Contains(page, strings.TrimSpace(reason)) {
		t.Error("/audit: the cell with the reason does not wrap")
	}
	names := regexp.MustCompile(`<nav class="pager[^>]*aria-label="([^"]+)"`).FindAllStringSubmatch(page, -1)
	if len(names) != 2 || names[0][1] == names[1][1] {
		t.Errorf("/audit: the page navigations are called %v", names)
	}
	if _, me := e.get(t, "/me"); !strings.Contains(me, `<table class="kv-table">`) {
		t.Error("/me: the table does not wrap")
	}
	pixelAnswers(t, e, map[string]string{"/hop/manifest": `{"app":"pixelhop","name":"PixelHop","content_types":[],"extensions":["domains"]}`, "/hop/x/domains": `[{"domain":"bad.example"}]`})
	if _, x := e.get(t, "/apps/pixelhop/x/domains"); !strings.Contains(x, "bad.example") || regexp.MustCompile(`<h[1-6][^>]*>\s*</h`).MatchString(x) {
		t.Error("an extension that sends a plain list has an empty heading")
	}
	d := e.a.userDetailPage(httptest.NewRequest("GET", "/users/26?tab=content", nil), userDetailIn{ID: "26", Tab: "content", U: user360{Profile: map[string]any{"username": "rani"},
		RecentLinks: []map[string]any{{"slug": "promo", "target_url": "https://example.test/" + strings.Repeat("a", 90), "status": "live", "clicks": 3}}}})
	last := d.Sections[len(d.Sections)-1]
	if last.Table == nil || len(last.Table.Cols) != len(last.Table.Rows[0]) || slices.Contains(last.Table.Cols, "") {
		t.Errorf("the latest links of a person have no column names, so they are no cards on a phone: %+v", last.Table)
	}
}
