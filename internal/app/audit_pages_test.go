package app

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/navi-crwn/imperium/internal/db"
)

var nextLink = regexp.MustCompile(`href="([^"]*)" rel="next"`)
var prevLink = regexp.MustCompile(`href="([^"]*)" rel="prev"`)

func linkIn(re *regexp.Regexp, page string) string {
	m := re.FindStringSubmatch(page)
	if m == nil {
		return ""
	}
	return html.UnescapeString(m[1])
}

// Every line of both logs can be reached, forward and back.
func TestActivityLogReachesItsOldestLine(t *testing.T) {
	e := newAnnEnv(t, "owner")
	const lines = 260
	for i := 1; i <= lines; i++ {
		e.a.db.AddAudit(t.Context(), &db.Audit{ActorName: "boss", App: "pixelhop", Action: "image.hide", Target: fmt.Sprintf("line-%03d", i), OK: true})
	}
	e.hop.audit = func(q url.Values) string { // as HOP ID answers: newest first, next is the last id of a full page
		limit, _ := strconv.Atoi(q.Get("limit"))
		from, _ := strconv.Atoi(q.Get("cursor"))
		if from == 0 {
			from = lines + 1
		}
		rows, next := []map[string]any{}, ""
		for id := from - 1; id > 0 && len(rows) < limit; id-- {
			if tgt := fmt.Sprintf("line-%03d", id); q.Get("target") == "" || q.Get("target") == tgt {
				rows = append(rows, map[string]any{"id": id, "created_at": "2026-10-21T10:00:00Z", "actor": "1:boss", "app_slug": "imperium", "action": "image.hide", "target_type": "image", "target_id": tgt})
			}
		}
		if len(rows) == limit {
			next = fmt.Sprint(rows[limit-1]["id"])
		}
		b, _ := json.Marshal(map[string]any{"ok": true, "data": rows, "page": map[string]any{"next": next, "total": lines}})
		return string(b)
	}
	for _, tab := range []string{"imperium", "hop"} {
		_, page := e.get(t, "/audit?tab="+tab)
		seen, n := map[string]bool{}, 1
		line := regexp.MustCompile(`line-\d{3}`)
		for ; ; n++ {
			for _, x := range line.FindAllString(page, -1) {
				seen[x] = true
			}
			next := linkIn(nextLink, page)
			if next == "" || n > 20 {
				break
			}
			_, page = e.get(t, next)
		}
		if len(seen) != lines || n != 11 {
			t.Errorf("%s: %d lines on %d pages, want %d on 11", tab, len(seen), n, lines)
		}
		if !strings.Contains(page, "Page 11") {
			t.Errorf("%s: the last page does not say its number", tab)
		}
		_, page = e.get(t, linkIn(prevLink, page))
		if !strings.Contains(page, "Page 10") {
			t.Errorf("%s: Previous does not go back one page", tab)
		}
		if _, page = e.get(t, "/audit?tab="+tab+"&q=line-003"); !strings.Contains(page, "line-003") || strings.Contains(page, "line-004") {
			t.Errorf("%s: the search does not find an old line", tab)
		}
	}
}

func TestActivityLogSearch(t *testing.T) {
	e := newAnnEnv(t, "owner")
	add := func(who, act, target, reason string) {
		e.a.db.AddAudit(t.Context(), &db.Audit{ActorName: who, App: "linkhop", Action: act, Target: target, Detail: map[string]any{"reason": reason}, OK: true})
	}
	add("maya", "user.suspend", "26:rani", "fake shop")
	add("boss", "link.delete", "100%", "phishing")
	add("boss", "link.delete", "1000", "expired")
	for _, tc := range []struct{ q, has, hasNot string }{
		{"maya", "fake shop", "phishing"}, {"FAKE", "fake shop", "phishing"}, {"rani", "fake shop", "expired"}, {"100%", "phishing", "expired"},
		{"link.delete", "phishing", "fake shop"}, {"nothing like it", "", "phishing"}, {"' OR 1=1 --", "", "phishing"},
	} {
		_, page := e.get(t, "/audit?q="+url.QueryEscape(tc.q))
		if !strings.Contains(page, tc.has) || strings.Contains(page, tc.hasNot) {
			t.Errorf("search %q: want %q and not %q", tc.q, tc.has, tc.hasNot)
		}
	}
	// The words of the page's own language count too, not only the code in the log.
	if got := e.a.actionsNamed(t.Context(), "de", "sperren"); len(got) == 0 {
		t.Error("a German reader's word for an action finds nothing")
	}
}

// A long list of an app shows every row it sent, also past a thousand.
func TestExtensionListPastAThousand(t *testing.T) {
	rows := make([]any, 1200)
	for i := range rows {
		rows[i] = map[string]any{"slug": fmt.Sprintf("name-%04d", i)}
	}
	b, _ := json.Marshal(map[string]any{"holds": rows})
	e := newAnnEnv(t, "owner")
	pixelAnswers(t, e, map[string]string{"/hop/manifest": `{"app":"pixelhop","name":"PixelHop","extensions":["names"]}`, "/hop/x/names": string(b)})
	if _, page := e.get(t, "/apps/pixelhop/x/names?n=1200"); !strings.Contains(page, "name-1199") {
		t.Error("the last rows cannot be reached")
	}
}
