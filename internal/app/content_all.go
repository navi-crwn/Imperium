package app

import (
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// The Content page is one list across apps: links, bio pages, images and notes together, newest first. A type
// filter, an app filter and the sort order narrow it; each row has Visit, Copy link and the app's own actions.
// The list of one app (/apps/<app>/content) stays as it was, with its bulk actions.

const contentStep = 25 // rows per step of "Show more" on the merged list

// GET /content?q=&type=&app=&sort=&n=
func (a *App) contentHub(w http.ResponseWriter, r *http.Request) {
	l, s, q := a.langOf(r), current(r), r.URL.Query()
	typ, app, order := q.Get("type"), q.Get("app"), q.Get("sort")
	if order != "old" {
		order = "new"
	}
	n := contentStep
	if v, err := strconv.Atoi(q.Get("n")); err == nil && v >= contentStep && v <= maxBulk {
		n = v / contentStep * contentStep
	}
	fan := a.fanContent(r, typ, app, q.Get("q"), n)
	apps := fan.Apps
	if len(apps) == 0 {
		a.emptyPage(w, r, a.Tr(r, "nav.content"), a.Tr(r, "content.none"), fan.Failed)
		return
	}
	// The choices: every content type any app declares (in typeOrder) and every app with content.
	var types, appSlugs []string
	typeNames := map[string]string{}
	appNames := map[string]string{}
	for _, x := range apps {
		appSlugs = append(appSlugs, x.App.Slug)
		appNames[x.App.Slug] = x.App.Name
		for i := range x.M.ContentTypes {
			ct := &x.M.ContentTypes[i]
			if _, ok := typeNames[ct.Type]; !ok {
				types = append(types, ct.Type)
				typeNames[ct.Type] = typeLabel(l, ct.Type, ct)
			}
		}
	}
	sort.SliceStable(types, func(i, j int) bool { return typeRank(types[i]) < typeRank(types[j]) })
	// A kind or an app nobody offers (an old link) shows everything. When an app gave no answer the kind may be its,
	// so the choice stays.
	askType, askApp := typ, app
	if typ != "" && typeNames[typ] == "" {
		if len(fan.Failed) == 0 {
			typ = ""
		} else {
			types, typeNames[typ] = append(types, typ), typeLabel(l, typ, nil)
		}
	}
	if app != "" && appNames[app] == "" {
		if len(fan.Failed) == 0 {
			app = ""
		} else {
			appSlugs, appNames[app] = append(appSlugs, app), appName(app)
		}
	}
	if typ != askType || app != askApp {
		fan = a.fanContent(r, typ, app, q.Get("q"), n)
	}
	rows := fan.Rows
	// The apps give their newest items first and nothing else, so "oldest first" turns the newest n around.
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].When.After(rows[j].When) })
	more := fan.More || len(rows) > n
	if len(rows) > n {
		rows = rows[:n]
	}
	if order == "old" {
		slices.Reverse(rows)
	}

	p := listPage{Title: tl(l, "nav.content"), Path: "/content", Empty: tl(l, "content.none")}
	p.Err = missingLine(l, fan.Failed)
	p.Filters = []uiFilter{
		{Kind: "search", Name: "q", Label: tl(l, "f.q"), Value: q.Get("q"), Class: "grow"},
		{Kind: "select", Name: "type", Label: tl(l, "cnt.type"), Value: typ, Options: types, Labels: typeNames, Blank: tl(l, "cnt.all_types")},
		{Kind: "select", Name: "app", Label: tl(l, "cnt.app"), Value: app, Options: appSlugs, Labels: appNames, Blank: tl(l, "cnt.all_apps")},
		{Kind: "select", Name: "sort", Label: tl(l, "cnt.sort"), Value: order, Options: []string{"new", "old"}, Labels: map[string]string{"new": tl(l, "cnt.newest"), "old": tl(l, "cnt.oldest")}, NoBlank: true},
	}
	p.Cols = []uiCol{{Label: tl(l, "table.item"), Class: "w-item"}, {Label: tl(l, "cnt.where")}, {Label: tl(l, "table.owner")}, {Label: tl(l, "table.status")}, {Label: tl(l, "chart.date")}, {Label: tl(l, "col.open"), Class: "w-visit"}}
	for i, fr := range rows {
		it, ap := fr.Row, fr.App.App
		name := it.Title
		if name == "" {
			name = it.ID
		}
		item := it.thumb() + `<a href="` + esc("/apps/"+ap.Slug+"/content/"+url.PathEscape(it.Type)+"/"+url.PathEscape(it.ID)) + `" title="` + esc(name) + `">` + esc(name) + `</a>`
		where := `<img class="app-mark sm" src="` + esc(appMark(ap.Slug)) + `" alt="" width="18" height="18"> ` + esc(ap.Name) + ` · ` + esc(typeLabel(l, fr.CT.Type, fr.CT))
		status := stChip(l, it.Status)
		for _, f := range it.Flags {
			status += hChip("", keyLabel(l, f))
		}
		when := relTime(l, fr.When)
		if fr.When.IsZero() {
			when = txt(dayOf(it.Created))
		}
		ur := uiRow{Cells: []uiCell{{template.HTML(item), "cut"}, {template.HTML(where), "small nw"}, {a.ownerCell(r, ap.Slug, it), "who"}, {template.HTML(status), "st"}, {when, "small muted nw"}, {visitButtons(l, it.openURL()), "nw w-visit"}}}
		if canActIn(s, ap.Slug) {
			ur.Actions = a.itemActions(l, ap.Slug, it.Type, it.ID, name, i, fr.CT.Actions, it.Status, it.Flags, it.Extra, false)
			if len(ur.Actions) > 0 {
				p.HasMenu = true
			}
		}
		p.Rows = append(p.Rows, ur)
	}
	if more && n >= maxBulk { // the pages of one app go on past this
		var links []string
		for _, x := range apps {
			if app == "" || app == x.App.Slug {
				links = append(links, string(hLink("/apps/"+x.App.Slug+"/content", x.App.Name)))
			}
		}
		p.Note = template.HTML(esc(fmt.Sprintf(tl(l, "cnt.cut"), maxBulk)) + " " + strings.Join(links, " · "))
	}
	if more && n < maxBulk {
		mv := url.Values{}
		for k, v := range q {
			if k != "refresh" {
				mv[k] = v
			}
		}
		mv.Set("n", strconv.Itoa(n+contentStep))
		if order == "old" {
			p.Note = txt(fmt.Sprintf(tl(l, "cnt.old_part"), len(rows)))
		}
		p.More = "/content?" + mv.Encode()
	}
	a.render(w, r, "list.html", tl(l, "nav.content"), map[string]any{"P": p, "Switch": a.appSwitch(r, "content", "")})
}
