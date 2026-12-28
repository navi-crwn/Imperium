package app

import (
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
