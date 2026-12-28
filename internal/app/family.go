package app

import (
	"fmt"
	"html/template"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/navi-crwn/imperium/internal/db"
)

// The HOP family look: the menu names the jobs (Today, People, Content, Reports, ...)
// instead of the apps, Content and Reports work across apps, and Today starts with what needs attention.

// menuPages is the side menu, in the order of the plan. Roles that may not open a page do not see it.
func (a *App) menuPages(r *http.Request) []navItem {
	path := r.URL.Path
	sess := current(r)
	global := globalRole(sess)
	inApp := func(mod string) bool { // /apps/<slug>/<mod>...
		rest, ok := strings.CutPrefix(path, "/apps/")
		if !ok {
			return false
		}
		_, sub, _ := strings.Cut(rest, "/")
		return sub == mod || strings.HasPrefix(sub, mod+"/")
	}
	out := []navItem{{Label: a.Tr(r, "nav.home"), Href: "/", Kind: "home", On: path == "/"}}
	if global {
		out = append(out, navItem{Label: a.Tr(r, "nav.users"), Href: "/users", Kind: "users", On: path == "/users" || strings.HasPrefix(path, "/users/") || path == "/apps/hub/content"})
	}
	out = append(out, a.withoutEmpty(r, []navItem{
		{Label: a.Tr(r, "nav.content"), Href: "/content", Kind: "content", On: path == "/content" || (inApp("content") && path != "/apps/hub/content")},
		{Label: a.Tr(r, "nav.reports"), Href: "/reports", Kind: "reports", On: path == "/reports" || inApp("reports")}})...)
	if global {
		out = append(out, navItem{Label: a.Tr(r, "nav.announcements"), Href: "/announcements", Kind: "announcements", On: strings.HasPrefix(path, "/announcements")})
	}
	// The owner has Settings at the foot of the menu, which lights up on an app's settings page instead of Apps.
	appsOn := path == "/apps" || (strings.HasPrefix(path, "/apps/") && !inApp("content") && !inApp("reports") && !(isOwner(sess) && inApp("settings")))
	out = append(out,
		navItem{Label: a.Tr(r, "nav.apps"), Href: "/apps", Kind: "apps", On: appsOn},
		navItem{Label: a.Tr(r, "nav.notifications"), Href: "/notifications", Kind: "notifications", On: strings.HasPrefix(path, "/notifications"), Badge: a.newErrors(r)})
	if fbAllowed(sess) {
		out = append(out, navItem{Label: a.Tr(r, "nav.feedback"), Href: "/feedback", Kind: "feedback", On: strings.HasPrefix(path, "/feedback"), Badge: a.feedbackBadge(r)})
	}
	if global {
		out = append(out, navItem{Label: a.Tr(r, "nav.audit"), Href: "/audit", Kind: "audit", On: path == "/audit"})
	}
	return out
}

// withoutEmpty drops Content and Reports for an admin of apps that have neither (FileHop and PayHop keep nothing to
// read): the page behind the link would only be a 404. An app that never told what it has keeps the links.
func (a *App) withoutEmpty(r *http.Request, items []navItem) []navItem {
	if globalRole(current(r)) {
		return items
	}
	apps, _ := a.db.Apps(r.Context())
	var out []navItem
	for _, it := range items {
		keep := false
		for _, ap := range visibleApps(current(r), apps) {
			if ap.Status == "off" || ap.Slug == "hub" || !ap.Can("admin_api") {
				continue
			}
			m := a.lastManifest(ap.Slug)
			keep = keep || m == nil || m.offers(it.Kind)
		}
		if keep {
			out = append(out, it)
		}
	}
	return out
}

// modApp is an app the reader may manage, with its manifest.
type modApp struct {
	App *db.App
	M   *Manifest
}

// moduleApps is eachModuleApp for a page that only needs to know which apps there are.
func (a *App) moduleApps(r *http.Request, module string) ([]modApp, []string) {
	return a.eachModuleApp(r, module, nil)
}

// offers says whether the app has a module ("content", "reports" or "settings").
func (m *Manifest) offers(module string) bool {
	switch module {
	case "content":
		return len(m.ContentTypes) > 0
	case "reports":
		return m.HasReports()
	case "settings":
		return m.HasSettings()
	}
	return false
}

// eachModuleApp lists the apps the reader may open that offer a module, in the order of the registry, and calls
// then for each of them. Every app has its own line: its manifest comes from the cache or is fetched, and then
// starts right away, so an app that hangs never uses up the time of the others. then runs in parallel and may be nil.
// The second result names the apps that gave no manifest and never gave one before, so nobody knows what they have.
func (a *App) eachModuleApp(r *http.Request, module string, then func(modApp)) ([]modApp, []string) {
	s := current(r)
	var cands []*db.App
	apps, _ := a.db.Apps(r.Context())
	for _, ap := range visibleApps(s, apps) {
		if ap.Status == "off" || ap.Slug == "hub" {
			continue
		}
		if src, ok := a.source(r.Context(), ap.Slug); ok {
			cands = append(cands, src)
		}
	}
	out, silent := make([]modApp, len(cands)), make([]string, len(cands))
	var wg sync.WaitGroup
	for i, ap := range cands {
		wg.Add(1)
		go func(i int, ap *db.App) {
			defer wg.Done()
			m := a.cachedManifest(ap.Slug)
			if m == nil {
				if m, _ = a.manifest(r.Context(), s, ap, false); m == nil {
					m = a.lastManifest(ap.Slug)
				}
			}
			switch {
			case m == nil:
				silent[i] = ap.Name
			case m.offers(module):
				out[i] = modApp{ap, m}
				if then != nil {
					then(out[i])
				}
			}
		}(i, ap)
	}
	wg.Wait()
	var keep []modApp
	for _, x := range out {
		if x.App != nil {
			keep = append(keep, x)
		}
	}
	return keep, nonEmpty(silent...)
}

// emptyPage answers a cross-app page that found no app offering the module. When an app could not be asked
// for its manifest, the page says so (502) instead of claiming there is nothing.
func (a *App) emptyPage(w http.ResponseWriter, r *http.Request, title, none string, silent []string) {
	if len(silent) > 0 {
		a.failPage(w, r, http.StatusBadGateway, title, missingLine(a.langOf(r), silent), "", "/apps")
		return
	}
	a.failPage(w, r, http.StatusNotFound, title, none, "", "/")
}

// appSwitch is the row of app chips above a cross-app page: one per app that offers the module.
func (a *App) appSwitch(r *http.Request, module, current string) []navItem {
	var out []navItem
	apps, _ := a.moduleApps(r, module)
	for _, x := range apps {
		out = append(out, navItem{Label: x.App.Name, Href: "/apps/" + x.App.Slug + "/" + module, On: x.App.Slug == current, Kind: x.App.Slug})
	}
	if len(out) < 2 {
		return nil
	}
	if module == "content" { // the merged list of every app comes first
		out = append([]navItem{{Label: a.Tr(r, "cnt.all_apps"), Href: "/content", On: current == "", Kind: "all"}}, out...)
	}
	return out
}

// queueRow is one open report in the cross-app queue.
type queueRow struct {
	App  modApp
	Row  map[string]any
	When time.Time
}

// queueStep is how many reports one page of the queue shows. Every report brings the dialogs of its actions, about 5 KB.
const queueStep = 50

// cutPage keeps the reports of the page in ?page= (the last one when it is past the end) and sets the page links.
func (p *listPage) cutPage(rows []queueRow, q url.Values) []queueRow {
	last := (len(rows)-1)/queueStep + 1
	if len(rows) <= queueStep {
		return rows
	}
	n, _ := strconv.Atoi(q.Get("page"))
	n = min(max(n, 1), last)
	link := func(n int) string {
		v := url.Values{}
		if app := q.Get("app"); app != "" {
			v.Set("app", app)
		}
		if n > 1 {
			v.Set("page", strconv.Itoa(n))
		}
		if len(v) == 0 {
			return p.Path
		}
		return p.Path + "?" + v.Encode()
	}
	p.PageNo = n
	if n > 1 {
		p.First, p.Prev = link(1), link(n-1)
	}
	if n < last {
		p.Next = link(n + 1)
	}
	return rows[(n-1)*queueStep : min(n*queueStep, len(rows))]
}

// GET /reports: every open report of every app the reader may see, newest first, with the subject as a link or a
// picture, and the app's own actions (Keep it, Hide, Delete ...) each in one dialog.
func (a *App) reportsQueue(w http.ResponseWriter, r *http.Request) {
	l, s := a.langOf(r), current(r)
	appFilter := r.URL.Query().Get("app")
	apps, rows, failed, cut := a.openReports(r, appFilter)

	p := listPage{Title: tl(l, "nav.reports"), Path: "/reports", Empty: tl(l, "rep.none")}
	p.Err = missingLine(l, failed)
	if len(apps) > 1 {
		p.Subnav = append(p.Subnav, navItem{Label: tl(l, "rep.all_apps"), Href: "/reports", On: appFilter == ""})
		for _, x := range apps {
			p.Subnav = append(p.Subnav, navItem{Label: x.App.Name, Href: "/reports?app=" + url.QueryEscape(x.App.Slug), On: appFilter == x.App.Slug})
		}
	}
	p.Cols = []uiCol{{Label: tl(l, "col.subject")}, {Label: tl(l, "col.summary")}, {Label: tl(l, "col.kind")}, {Label: tl(l, "col.when")}}
	if len(rows) > 0 {
		p.Count = humanIntL(l, int64(len(rows)))
	}
	rows = p.cutPage(rows, r.URL.Query())
	for i, q := range rows {
		row, ap, m := q.Row, q.App.App, q.App.M
		id, ks := str(row["id"]), str(row["kind"])
		if id == "" {
			id = plainText(row["id"])
		}
		subject, name := reportPreview(l, ap.Slug, m, globalRole(s), row)
		summary := strings.TrimSpace(str(row["reason"]) + " " + str(row["summary"]) + " " + str(row["note"]))
		kind := `<img class="app-mark sm" src="` + esc(appMark(ap.Slug)) + `" alt="" width="18" height="18"> ` + esc(ap.Name)
		if ks != "" {
			kind += " · " + esc(keyLabel(l, ks))
		}
		if sc := row["score"]; sc != nil {
			kind += ` <span class="chip warn" title="` + esc(fmt.Sprintf(tl(l, "rep.score"), sc)) + `">` + esc(plainText(sc)) + `/100</span>`
		}
		ur := uiRow{Cells: []uiCell{{subject, "txt-wrap"}, {txt(summary), "small txt-wrap"}, {template.HTML(kind), "small nw"}, {relTime(l, q.When), "small nw"}}}
		if canActIn(s, ap.Slug) {
			p.HasMenu = true
			for _, act := range m.ReportActions(row["kind"]) {
				ur.Actions = append(ur.Actions, uiAction{Label: actionLabel(l, act), Action: act, URL: "/apps/" + ap.Slug + "/reports/" + url.PathEscape(id) + "/actions",
					Fields: [][2]string{{"kind", ks}, {"next", "/reports"}}, ID: dlgID(i, "q", ap.Slug+ks, id, act), Target: name, What: reportWhat(l, ap.Slug, m, act, name), Danger: destructiveAction(act)})
			}
		}
		p.Rows = append(p.Rows, ur)
	}
	if len(cut) > 0 {
		p.Count += "+"
		p.Note = txt(fmt.Sprintf(tl(l, "rep.cut"), reportsLimit, strings.Join(cut, ", ")))
	}
	a.render(w, r, "list.html", tl(l, "nav.reports"), map[string]any{"P": p, "Queue": true})
}

// reportsLimit is how many reports one app is asked for.
const reportsLimit = 100

// openReports reads the open reports of every app the reader may see (or of one app), newest first, and names the
// apps that did not answer and the ones that may have more reports than they were asked for.
func (a *App) openReports(r *http.Request, appFilter string) (apps []modApp, rows []queueRow, failed, cut []string) {
	s := current(r)
	var mu sync.Mutex
	apps, silent := a.eachModuleApp(r, "reports", func(x modApp) {
		if appFilter != "" && x.App.Slug != appFilter {
			return
		}
		var got []map[string]any
		err := a.call(r.Context(), s, x.App, "GET", fmt.Sprintf("/reports?status=open&limit=%d", reportsLimit), nil, &got)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			failed = append(failed, x.App.Name)
			return
		}
		if len(got) >= reportsLimit {
			cut = append(cut, x.App.Name)
		}
		for _, row := range got {
			rows = append(rows, queueRow{App: x, Row: row, When: parseWhen(str(row["created_at"]) + str(row["created"]))})
		}
	})
	failed = append(failed, silent...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].When.After(rows[j].When) })
	sort.Strings(failed)
	sort.Strings(cut)
	return apps, rows, failed, cut
}

// reportPreview is the subject of a report as a link to the item (and a small picture for an image), plus a short
// name for the dialog title.
func reportPreview(l, app string, m *Manifest, people bool, row map[string]any) (template.HTML, string) {
	for _, k := range []string{"content", "image"} {
		if c, ok := row[k].(map[string]any); ok && str(c["url"]) != "" {
			u := str(c["url"])
			name := str(c["id"])
			if name == "" {
				name = u
			}
			h := `<a class="rep-prev" href="` + esc(u) + `" target="_blank" rel="noopener noreferrer">`
			if isPicture(u) { // a picture file; a viewer page would show as a broken image
				h += `<img class="rep-thumb" src="` + esc(u) + `" alt="" loading="lazy" width="48" height="48">`
			}
			return template.HTML(h + `<span>` + esc(keyLabel(l, "image")) + " " + esc(name) + ` ↗</span></a>`), keyLabel(l, "image") + " " + name
		}
	}
	if sub, ok := row["subject"].(map[string]any); ok {
		text := reportSubject(l, sub)
		typ, id := str(sub["type"]), str(sub["id"])
		if id == "" && sub["id"] != nil {
			id = plainText(sub["id"])
		}
		if typ != "" && sub["id"] != nil && typ != "bio_page" {
			name := keyLabel(l, typ) + " " + id
			return subjectLink(app, m, people, typ, id, name), name
		}
		return txt(text), text
	}
	if row["note_id"] != nil { // NoteHop: the row names the note itself, an encrypted one by its link
		name := str(row["title"])
		if name == "" {
			name = str(row["token"])
		}
		name = strings.TrimSpace(keyLabel(l, "note") + " " + name)
		if u := str(row["url"]); webURL(u) && row["note_exists"] != false {
			return template.HTML(`<a href="` + esc(u) + `" target="_blank" rel="noopener noreferrer">` + esc(name) + ` ↗</a>`), name
		}
		return txt(name), name
	}
	id := str(row["id"])
	if id == "" {
		id = plainText(row["id"])
	}
	return txt("–"), strings.TrimSpace(str(row["kind"]) + " " + id)
}

func isPicture(u string) bool {
	p := strings.ToLower(u)
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	for _, ext := range []string{".jpg", ".jpeg", ".png", ".gif", ".webp", ".avif"} {
		if strings.HasSuffix(p, ext) {
			return true
		}
	}
	return false
}

func parseWhen(v string) time.Time {
	v = strings.TrimSpace(v)
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t
		}
	}
	return time.Time{}
}

// relTime says how long ago t was ("3 days ago"), with the exact time in the tooltip.
func relTime(l string, t time.Time) template.HTML {
	if t.IsZero() || t.Unix() <= 0 {
		return template.HTML(`<span class="muted">` + esc(tl(l, "rel.never")) + `</span>`)
	}
	d := time.Since(t)
	var s string
	switch {
	case d < time.Minute:
		s = tl(l, "rel.now")
	case d < time.Hour:
		s = fmt.Sprintf(tl(l, "rel.min"), int(d.Minutes()))
	case d < 36*time.Hour:
		s = fmt.Sprintf(tl(l, "rel.hour"), int(d.Hours()))
	case d < 48*time.Hour:
		s = tl(l, "rel.day1") // "1 days ago" read wrong
	default:
		s = fmt.Sprintf(tl(l, "rel.day"), int(d.Hours()/24))
	}
	utc := t.UTC()
	return template.HTML(`<time datetime="` + utc.Format(time.RFC3339) + `" data-rel title="` + utc.Format("2006-01-02 15:04") + ` UTC">` + esc(s) + `</time>`)
}

// relText is relTime for a timestamp that arrives as text.
func relText(l, v string) template.HTML {
	if strings.TrimSpace(v) == "" {
		return template.HTML(`<span class="muted">–</span>`)
	}
	t := parseWhen(v)
	if t.IsZero() {
		return txt(v)
	}
	return relTime(l, t)
}

// dlgWhat is the sentence a dialog opens with: what the action will do to the thing it names.
func dlgWhat(l, action, target string) string {
	if target == "" {
		target = "…"
	}
	if f := tl(l, "dlg.what."+action); f != "dlg.what."+action {
		return fmt.Sprintf(f, target)
	}
	return tl(l, "dlg.what.generic")
}

// reasonPresets are the quick reasons a dialog offers; any other text is fine too.
var reasonPresets = []string{"rsn.spam", "rsn.illegal", "rsn.copyright", "rsn.abuse", "rsn.request"}

// todo is one entry of the "Needs attention" row on Today.
type todo struct {
	Label, Href string
	N           int64
	Plus        bool // there may be more than N
}

// needsAttention gathers what needs a person: open reports and flags, new feedback, new app problems, apps that are down.
func needsAttention(l string, openReports, newFeedback, newProblems int, health []Health) []todo {
	var out []todo
	if openReports > 0 {
		out = append(out, todo{Label: tl(l, "todo.reports"), Href: "/reports", N: int64(openReports)})
	}
	if newFeedback > 0 {
		out = append(out, todo{Label: tl(l, "todo.feedback"), Href: "/feedback", N: int64(newFeedback)})
	}
	if newProblems > 0 {
		out = append(out, todo{Label: tl(l, "todo.problems"), Href: "/notifications?status=new", N: int64(newProblems)})
	}
	var down, stuck int64
	for _, h := range health {
		if h.Stuck && h.Status != "maint" {
			stuck++
		}
		if h.Known && !h.OK && h.Status != "maint" {
			down++
		}
	}
	if down > 0 {
		out = append(out, todo{Label: tl(l, "todo.offline"), Href: "/apps", N: down})
	}
	if stuck > 0 {
		out = append(out, todo{Label: tl(l, "todo.stuck"), Href: "/apps", N: stuck})
	}
	return out
}

// greeting fits the hour of the server's clock.
func greeting(l, name string, now time.Time) string {
	key := "home.evening"
	switch h := now.Hour(); {
	case h >= 4 && h < 12:
		key = "home.morning"
	case h >= 12 && h < 18:
		key = "home.afternoon"
	}
	return fmt.Sprintf(tl(l, key), name)
}

// changeText is an old or new value of a setting in one line of the activity log.
func changeText(l string, v any) string {
	if b, ok := v.(bool); ok {
		return setValueText(l, "bool", b)
	}
	if s := trim(strings.Join(strings.Fields(plainText(v)), " "), 60); s != "" {
		return s
	}
	return "–"
}

// auditText is one line of the activity log as a sentence: "Suspended adi", "Changed LinkHop settings", never the
// raw key user.suspend. The reason, when there is one, follows.
func auditText(l string, e db.Audit) string {
	target := e.Target
	if _, name, ok := strings.Cut(target, ":"); ok && name != "" && !strings.Contains(name, ":") {
		target = name // "5:adi" is the id and the name; the name is enough here
	}
	if name := str(e.Detail["name"]); name != "" { // an account inside an app: its name says more than "local:5"
		target = name
	}
	var s string
	if f := tl(l, "aud."+e.Action); f != "aud."+e.Action {
		if strings.Contains(f, "%s") {
			arg := target
			if e.Action == "settings.update" {
				arg = appName(e.App)
			}
			s = fmt.Sprintf(f, arg)
		} else {
			s = f
		}
	} else {
		_, act, _ := strings.Cut(e.Action, ".")
		if act == "" {
			act = e.Action
		}
		s = strings.TrimSpace(actionLabel(l, act) + " " + target)
		if e.App != "" && e.App != "hub" {
			s += " · " + appName(e.App)
		}
	}
	if ch, _ := e.Detail["changes"].(map[string]any); len(ch) > 0 {
		var parts []string
		for _, k := range slices.Sorted(maps.Keys(ch)) {
			if v, _ := ch[k].([]any); len(v) == 2 {
				parts = append(parts, setLabel(l, e.App, k)+": "+changeText(l, v[0])+" → "+changeText(l, v[1]))
			}
		}
		s += " · " + strings.Join(parts, "; ")
	}
	if reason := strings.TrimSpace(str(e.Detail["reason"])); reason != "" {
		s += " — " + reason
	}
	return s
}
