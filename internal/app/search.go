package app

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// The top search looks for people at HOP ID and for content in every app (links, bio pages, images, notes ...),
// and groups what it finds. Each result row carries its own actions (Suspend, Hide, Delete, Open), each one in the
// usual dialog with quick reasons, so finding and acting on something takes one page.

// typeOrder is the order of the content groups: the kinds people look for most come first.
var typeOrder = []string{"link", "bio", "image", "note", "album", "file"}

func typeRank(t string) int {
	for i, x := range typeOrder {
		if x == t {
			return i
		}
	}
	return len(typeOrder)
}

// fanRow is one content row fetched from one app.
type fanRow struct {
	App  modApp
	CT   *ContentType
	Row  row
	When time.Time
}

// fanResult is what fanContent brought back: the rows, the apps that failed, and whether any source had more.
type fanResult struct {
	Rows   []fanRow
	Failed []string
	More   bool
}

// fanContent asks every (app, content type) pair for up to limit rows matching q, in parallel. typ and app narrow
// the pairs ("" is all). An app that fails is named, the others still answer.
func (a *App) fanContent(r *http.Request, apps []modApp, typ, app, q string, limit int) fanResult {
	type job struct {
		App modApp
		CT  *ContentType
	}
	var jobs []job
	for _, x := range apps {
		if app != "" && x.App.Slug != app {
			continue
		}
		for i := range x.M.ContentTypes {
			ct := &x.M.ContentTypes[i]
			if typ != "" && ct.Type != typ {
				continue
			}
			jobs = append(jobs, job{x, ct})
		}
	}
	s := current(r)
	out := make([][]fanRow, len(jobs))
	more := make([]bool, len(jobs))
	fail := make([]string, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func(i int, j job) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
			defer cancel()
			params := url.Values{"type": {j.CT.Type}, "q": {q}, "limit": {fmt.Sprint(limit)}}
			env, err := a.hop.Call(ctx, a.target(*j.App.App), actorOf(s), "GET", "/content?"+params.Encode(), nil)
			if err != nil {
				fail[i] = j.App.App.Name
				return
			}
			var rows []row
			_ = json.Unmarshal(env.Data, &rows)
			a.aliasRows(rows)
			if len(rows) > limit {
				rows = rows[:limit]
			}
			more[i] = (env.Page != nil && env.Page.Next != "") || len(rows) >= limit
			for _, rw := range rows {
				if rw.Type == "" {
					rw.Type = j.CT.Type
				}
				out[i] = append(out[i], fanRow{App: j.App, CT: j.CT, Row: rw, When: parseWhen(rw.Created)})
			}
		}(i, j)
	}
	wg.Wait()
	var res fanResult
	seen := map[string]bool{}
	for i := range jobs {
		res.Rows = append(res.Rows, out[i]...)
		res.More = res.More || more[i]
		if fail[i] != "" && !seen[fail[i]] {
			seen[fail[i]] = true
			res.Failed = append(res.Failed, fail[i])
		}
	}
	return res
}

// searchRow is one result: a person or a content item.
type searchRow struct {
	Title, Href, Thumb string
	Sub                template.HTML // app, owner, status and date, in small print
	Visit              template.HTML
	Inline             []uiAction // the main actions, as buttons on the row
	Menu               []uiAction // the rest, under ⋯
}

// Dialogs are every action of the row, for the dialogs template.
func (r searchRow) Dialogs() []uiAction { return append(append([]uiAction{}, r.Inline...), r.Menu...) }

type searchGroup struct {
	Kind, Title, Count string
	More, MoreLabel    string
	Rows               []searchRow
}

// inlineActions are the actions a result row shows as buttons; anything else goes under ⋯.
var inlineActions = map[string]bool{"suspend": true, "activate": true, "hide": true, "unhide": true, "disable": true, "enable": true,
	"publish": true, "unpublish": true, "takedown": true, "delete": true}

func splitInline(all []uiAction) (inline, menu []uiAction) {
	for _, x := range all {
		if inlineActions[x.Action] {
			inline = append(inline, x)
		} else {
			menu = append(menu, x)
		}
	}
	return inline, menu
}

const (
	searchPeople  = 8 // people shown at most
	searchPerType = 5 // items per content type
)

func (a *App) search(w http.ResponseWriter, r *http.Request) {
	if !a.requireGlobal(w, r) {
		return
	}
	l, s := a.langOf(r), current(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var groups []searchGroup
	var errs []string
	if q != "" {
		var (
			wg     sync.WaitGroup
			hits   []hit
			people []userRow
			hitErr error
			usrErr error
			fan    fanResult
		)
		wg.Add(3)
		go func() {
			defer wg.Done()
			_, hitErr = a.callHop(r.Context(), s, "GET", "/search?q="+url.QueryEscape(q), nil, &hits)
		}()
		go func() {
			defer wg.Done()
			_, usrErr = a.callHop(r.Context(), s, "GET", "/users?"+url.Values{"q": {q}, "limit": {fmt.Sprint(searchPeople)}}.Encode(), nil, &people)
		}()
		go func() {
			defer wg.Done()
			fan = a.fanContent(r, a.moduleApps(r, "content"), "", "", q, searchPerType)
		}()
		wg.Wait()
		if hitErr != nil && usrErr != nil {
			errs = append(errs, failLine(l, "HOP ID", hitErr))
		}
		if g := a.peopleGroup(r, q, hits, people); len(g.Rows) > 0 {
			groups = append(groups, g)
		}
		if g := otherHits(l, hits); len(g.Rows) > 0 {
			groups = append(groups, g)
		}
		groups = append(groups, a.contentGroups(r, q, fan.Rows)...)
		if len(fan.Failed) > 0 {
			errs = append(errs, fmt.Sprintf(tl(l, "rep.app_failed"), strings.Join(fan.Failed, ", ")))
		}
	}
	total := 0
	for _, g := range groups {
		total += len(g.Rows)
	}
	a.render(w, r, "search.html", tl(l, "srch.title"), map[string]any{"Q": q, "Groups": groups, "Err": strings.Join(errs, " "), "Total": total})
}

// peopleGroup joins HOP ID's search hits with its user list for the same words: the hit keeps HOP ID's label, the
// list adds the status and roles that decide between Suspend and Activate. A person only in the list is shown too.
func (a *App) peopleGroup(r *http.Request, q string, hits []hit, people []userRow) searchGroup {
	l, s := a.langOf(r), current(r)
	g := searchGroup{Kind: "people", Title: tl(l, "srch.people"), More: "/users?q=" + url.QueryEscape(q), MoreLabel: tl(l, "srch.all_people")}
	bySub := map[string]userRow{}
	for _, u := range people {
		bySub[u.Sub] = u
	}
	shown := map[string]bool{}
	add := func(sub, label, extra string, u *userRow) {
		if sub == "" || shown[sub] || len(g.Rows) >= searchPeople {
			return
		}
		shown[sub] = true
		sr := searchRow{Title: label, Href: "/users/" + url.PathEscape(sub)}
		var sub2 []string
		if extra != "" {
			sub2 = append(sub2, esc(extra))
		}
		if u != nil {
			chips := stChip(l, u.Status)
			for _, role := range u.Roles {
				chips += stChip(l, role)
			}
			sub2 = append(sub2, chips)
			if isAdmin(s) && u.Sub != s.Sub && !contains(u.Roles, "owner") {
				n := len(g.Rows)
				act := func(name string) uiAction {
					return uiAction{Label: actionLabel(l, name), Action: name, URL: "/users/" + url.PathEscape(sub) + "/actions", ID: dlgID(n, "sp", sub, name), Target: label}
				}
				if u.Status == "suspended" {
					sr.Inline = []uiAction{act("activate")}
				} else {
					sr.Inline = []uiAction{act("suspend")}
				}
				sr.Menu = []uiAction{act("revoke_sessions"), act("revoke_tokens")}
			}
		}
		sr.Sub = template.HTML(strings.Join(sub2, " · "))
		g.Rows = append(g.Rows, sr)
	}
	for _, h := range hits {
		if h.Kind != "user" {
			continue
		}
		label, extra := h.Label, h.Sub
		if alias := a.cfg.Alias(hitIdentity(h.Label)); alias != "" {
			label, extra = alias, ""
		} else if _, email := hitIdentity(h.Label); email != "" { // "@rani Rani Dewi <r@x>": the address goes to the small print
			label = strings.TrimSpace(strings.Replace(label, "<"+email+">", "", 1))
			extra = strings.TrimSpace(email + " " + extra)
		}
		if u, ok := bySub[h.ID]; ok {
			a.aliasUserRow(&u)
			add(h.ID, label, extra, &u)
		} else {
			add(h.ID, label, extra, nil)
		}
	}
	for _, u := range people {
		a.aliasUserRow(&u)
		label := "@" + u.Username
		if u.Name != "" && u.Name != u.Username {
			label += " " + u.Name
		}
		add(u.Sub, label, u.Email, &u)
	}
	if len(g.Rows) > 0 {
		g.Count = humanIntL(l, int64(len(g.Rows)))
	}
	return g
}

func (a *App) aliasUserRow(u *userRow) {
	if alias := a.cfg.Alias(u.Username, u.Email); alias != "" {
		u.Username, u.Name, u.Email = alias, alias, ""
	}
}

// otherHits are HOP ID's hits that are neither people nor content Imperium found itself (an address, for example).
func otherHits(l string, hits []hit) searchGroup {
	g := searchGroup{Kind: "other", Title: tl(l, "srch.other")}
	for _, h := range hits {
		if h.Kind == "user" {
			continue
		}
		sr := searchRow{Title: h.Label, Sub: template.HTML(esc(keyLabel(l, h.Kind)) + func() string {
			if h.Sub != "" {
				return " · " + esc(h.Sub)
			}
			return ""
		}())}
		if strings.HasPrefix(h.URL, "/") && !strings.HasPrefix(h.URL, "//") {
			sr.Href = h.URL
		}
		g.Rows = append(g.Rows, sr)
	}
	return g
}

// contentGroups puts the content hits in one group per content type (all Links together, whichever app holds
// them), in typeOrder.
func (a *App) contentGroups(r *http.Request, q string, rows []fanRow) []searchGroup {
	l, s := a.langOf(r), current(r)
	byType := map[string]*searchGroup{}
	var order []string
	n := 0
	for _, fr := range rows {
		t := fr.CT.Type
		g, ok := byType[t]
		if !ok {
			g = &searchGroup{Kind: t, Title: typeLabel(l, t, fr.CT), More: "/content?" + url.Values{"type": {t}, "q": {q}}.Encode(), MoreLabel: tl(l, "srch.all_content")}
			byType[t] = g
			order = append(order, t)
		}
		it, ap := fr.Row, fr.App.App
		name := it.Title
		if name == "" {
			name = it.ID
		}
		sr := searchRow{Title: name, Href: "/apps/" + ap.Slug + "/content/" + url.PathEscape(it.Type) + "/" + url.PathEscape(it.ID), Thumb: it.Preview, Visit: visitButtons(l, it.URL)}
		parts := []string{`<img class="app-mark sm" src="` + esc(appMark(ap.Slug)) + `" alt="" width="16" height="16"> ` + esc(ap.Name)}
		if o := it.OwnerName(); o != "" {
			parts = append(parts, esc(o))
		}
		chips := stChip(l, it.Status)
		for _, f := range it.Flags {
			chips += hChip("", keyLabel(l, f))
		}
		parts = append(parts, chips)
		if !fr.When.IsZero() {
			parts = append(parts, string(relTime(l, fr.When)))
		}
		sr.Sub = template.HTML(strings.Join(parts, " · "))
		if canActIn(s, ap.Slug) {
			sr.Inline, sr.Menu = splitInline(a.itemActions(l, ap.Slug, it.Type, it.ID, name, 1000+n, fr.CT.Actions, it.Status, it.Flags, false))
		}
		n++
		g.Rows = append(g.Rows, sr)
	}
	sort.SliceStable(order, func(i, j int) bool { return typeRank(order[i]) < typeRank(order[j]) })
	var out []searchGroup
	for _, t := range order {
		g := byType[t]
		g.Count = humanIntL(l, int64(len(g.Rows)))
		out = append(out, *g)
	}
	return out
}
