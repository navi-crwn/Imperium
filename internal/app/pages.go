package app

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/navi-crwn/imperium/internal/db"
)

func txt(s string) template.HTML { return template.HTML(esc(s)) }

// metricCell is the one number a content row shows: clicks, views or size. The column header names the unit.
func metricCell(l string, r row) string {
	switch {
	case r.Clicks > 0:
		return humanIntL(l, r.Clicks)
	case r.Views > 0:
		return humanIntL(l, r.Views)
	case r.Size > 0:
		return humanBytes(r.Size)
	}
	return ""
}

// metricLabel names the number column of a content list after what the rows carry (it had no header).
func metricLabel(l string, rows []row) string {
	for _, r := range rows {
		switch {
		case r.Clicks > 0:
			return tl(l, "col.clicks")
		case r.Views > 0:
			return tl(l, "col.views")
		case r.Size > 0:
			return tl(l, "col.size")
		}
	}
	return ""
}

// typeLabel names a content type in the reader's language ("Gambar" for image), else as the app calls it.
func typeLabel(l, typ string, ct *ContentType) string {
	if v := tl(l, "grp."+typ); v != "grp."+typ {
		return v
	}
	if ct != nil && ct.Label != "" {
		return ct.Label
	}
	return plainWords(typ)
}

// contentStatuses are the choices of the Status filter when the app sends no list: the common ones, those seen
// on this page, and the one asked for, so a select never loses the current value.
func contentStatuses(rows []row, current string) []string {
	out := []string{"live", "hidden", "disabled", "expiring"}
	add := func(s string) {
		if s != "" && !contains(out, s) {
			out = append(out, s)
		}
	}
	for _, r := range rows {
		add(r.Status)
	}
	add(current)
	return out
}

// ---- Users (list) ----

func (a *App) usersPage(r *http.Request, rows []userRow, errMsg, next string, apps []db.App) listPage {
	l, s, q := a.langOf(r), current(r), r.URL.Query()
	admin := isAdmin(s)
	p := listPage{Title: tl(l, "users.title"), Path: "/users", Err: errMsg, Empty: tl(l, "users.none"), HasMenu: admin}
	p.Filters = []uiFilter{
		{Kind: "search", Name: "q", Label: tl(l, "f.q"), Value: q.Get("q"), Class: "grow"},
		{Kind: "select", Name: "status", Label: tl(l, "f.status"), Value: q.Get("status"), Options: []string{"active", "suspended"}},
		{Kind: "select", Name: "role", Label: tl(l, "user.roles"), Value: q.Get("role"), Options: roleOptions(apps, nil)},
	}
	for i := range p.Filters { // options as words: "Suspended", "LinkHop admin", never the raw key
		p.Filters[i].Labels = map[string]string{}
		for _, o := range p.Filters[i].Options {
			p.Filters[i].Labels[o] = keyLabel(l, o)
		}
	}
	p.Cols = []uiCol{{Label: tl(l, "col.account")}, {Label: tl(l, "col.name"), Class: "w22"}, {Label: tl(l, "col.email"), Class: "w22"}, {Label: tl(l, "col.status")}, {Label: tl(l, "col.links")}, {Label: tl(l, "col.joined")}, {Label: tl(l, "col.last_login")}}
	for _, u := range rows {
		locked := u.Sub == s.Sub || contains(u.Roles, "owner")
		status := stChip(l, u.Status)
		for _, role := range u.Roles {
			status += stChip(l, role)
		}
		email := esc(u.Email)
		// An unconfirmed address is said in the Status column: inside the clipped email cell the chip was cut to "…".
		if !u.Verified {
			status += hChip("warn", tl(l, "chip.email_unconfirmed"))
		}
		row := uiRow{PickLabel: tl(l, "bulk.pick_user") + " @" + u.Username, Cells: []uiCell{
			{template.HTML(`<a href="/users/` + esc(url.PathEscape(u.Sub)) + `">@` + esc(u.Username) + `</a>`), "nw"},
			{txt(u.Name), "cut"}, {template.HTML(email), "cut"}, {template.HTML(status), "nw"},
			{txt(humanIntL(l, u.Links)), "num"}, {relText(l, u.CreatedAt), "small muted nw"}, {relText(l, u.LastLoginAt), "small muted nw"}}}
		if admin && !locked {
			row.Pick = u.Sub
			uid := url.PathEscape(u.Sub)
			n, who := len(p.Rows), "@"+u.Username
			act := func(name string) uiAction {
				return uiAction{Label: actionLabel(l, name), Action: name, URL: "/users/" + uid + "/actions", ID: dlgID(n, "u", u.Sub, name), Target: who}
			}
			toggle := act("suspend")
			if u.Status == "suspended" {
				toggle = act("activate")
			}
			row.Actions = []uiAction{act("revoke_sessions"), act("revoke_tokens")}
			if !ownerOnly(s, u.Roles, toggle.Action) {
				row.Actions = append([]uiAction{toggle}, row.Actions...)
			}
		}
		p.Rows = append(p.Rows, row)
	}
	if admin && len(rows) > 0 {
		p.BulkURL = "/users/actions"
		p.BulkActions = a.bulkChoices(l, userBulkActions)
		p.BulkHidden = [][2]string{{"q", q.Get("q")}, {"status", q.Get("status")}, {"role", q.Get("role")}}
	}
	p.PageNo = pageNumber(q)
	if q.Get("cursor") != "" {
		p.First = pageURL("/users", q, "cursor", "prev")
		p.Prev = prevURL("/users", q)
	}
	if next != "" {
		p.Next = cursorURL("/users", q, next)
	}
	return p
}

// ---- Content (list) ----

func (a *App) contentPage(r *http.Request, ap *db.App, m *Manifest, typ string, ct *ContentType, rows []row, errMsg, next string, total int, status string, statuses []string, can bool) listPage {
	l, q := a.langOf(r), r.URL.Query()
	base := "/apps/" + ap.Slug + "/content"
	title := typeLabel(l, typ, ct)
	p := listPage{Title: title, Path: base, Err: errMsg, Empty: tl(l, "content.none"), Hidden: [][2]string{{"type", typ}}}
	if total > 0 {
		p.Count = humanIntL(l, int64(total))
	}
	if len(m.ContentTypes) > 1 {
		for _, t := range m.ContentTypes {
			p.Subnav = append(p.Subnav, navItem{Label: typeLabel(l, t.Type, &t), Href: base + "?type=" + url.QueryEscape(t.Type), On: t.Type == typ})
		}
	}
	p.Filters = []uiFilter{{Kind: "search", Name: "q", Label: tl(l, "f.q"), Value: q.Get("q"), Class: "grow"}}
	if ap.Slug != "pixelhop" || typ == "image" {
		f := uiFilter{Kind: "select", Name: "status", Label: tl(l, "f.status"), Value: status, Options: statuses}
		if ap.Slug != "pixelhop" { // no list from the app: the statuses this kind of content is known to have
			f.Options = contentStatuses(rows, status)
		}
		f.Labels = map[string]string{}
		for _, o := range f.Options {
			f.Labels[o] = keyLabel(l, o)
		}
		p.Filters = append(p.Filters, f)
	}
	p.Filters = append(p.Filters, uiFilter{Kind: "text", Name: "owner", Label: tl(l, "table.owner"), Value: q.Get("owner")})
	// Visit and Copy link have a column of their own: inside the clipped title cell they were cut off.
	p.Cols = []uiCol{{Label: tl(l, "table.item")}, {Label: tl(l, "table.owner")}, {Label: tl(l, "table.status")}, {Label: metricLabel(l, rows), Class: "num"}, {Label: tl(l, "chart.date")}, {Label: tl(l, "col.open"), Class: "w-visit"}}
	bulk := bulkContentActions(ct)
	for _, it := range rows {
		name := it.Title
		if name == "" {
			name = it.ID
		}
		item := ""
		if it.Preview != "" {
			item = `<img class="thumb sm" src="` + esc(it.Preview) + `" alt=""> `
		}
		item += `<a href="` + esc(base+"/"+url.PathEscape(it.Type)+"/"+url.PathEscape(it.ID)) + `" title="` + esc(name) + `">` + esc(name) + `</a>`
		status := stChip(l, it.Status)
		for _, f := range it.Flags {
			status += hChip("", keyLabel(l, f))
		}
		row := uiRow{Pick: it.ID, PickLabel: tl(l, "bulk.pick_item") + " " + name, Cells: []uiCell{{template.HTML(item), "cut"}, {a.ownerCell(r, ap.Slug, it), "nw"}, {template.HTML(status), "nw"}, {txt(metricCell(l, it)), "small nw num"}, {txt(dayOf(it.Created)), "small muted nw"}, {visitButtons(l, it.URL), "nw w-visit"}}}
		if can && ct != nil {
			row.Actions = a.itemActions(l, ap.Slug, it.Type, it.ID, name, len(p.Rows), ct.Actions, it.Status, it.Flags, it.Extra, false)
		}
		p.Rows = append(p.Rows, row)
	}
	p.HasMenu = can && ct != nil
	if can && len(bulk) > 0 && len(rows) > 0 {
		p.BulkURL = base + "/actions"
		p.BulkActions = a.bulkChoices(l, bulk)
		p.BulkNotes = map[string]string{}
		for _, act := range bulk {
			if showsReason(ap.Slug, act) {
				p.BulkNotes[act] = tl(l, "bulk.note.shown")
			}
		}
		p.BulkHidden = [][2]string{{"type", typ}, {"q", q.Get("q")}, {"status", status}, {"owner", q.Get("owner")}}
	} else {
		for i := range p.Rows {
			p.Rows[i].Pick = ""
		}
	}
	p.PageNo = pageNumber(q)
	if q.Get("cursor") != "" {
		p.First = pageURL(base, q, "cursor", "prev")
		p.Prev = prevURL(base, q)
	}
	if next != "" {
		p.Next = cursorURL(base, q, next)
	}
	return p
}

// ---- Reports (list) ----

func (a *App) reportsPage(r *http.Request, ap *db.App, m *Manifest, rows []map[string]any, errMsg, status string, can bool, choices []string) listPage {
	l := a.langOf(r)
	base := "/apps/" + ap.Slug + "/reports"
	p := listPage{Title: tl(l, "mod.reports"), Path: base, Err: errMsg, Empty: tl(l, "content.none"), HasMenu: can}
	for _, st := range [][2]string{{"open", "reports.open"}, {"closed", "reports.closed"}} {
		p.Subnav = append(p.Subnav, navItem{Label: tl(l, st[1]), Href: base + "?status=" + st[0], On: status == st[0]})
	}
	p.Cols = []uiCol{{Label: tl(l, "col.when")}, {Label: tl(l, "col.kind")}, {Label: tl(l, "col.subject")}, {Label: tl(l, "col.summary")}, {Label: tl(l, "col.status")}}
	for _, row := range rows {
		id, kind := str(row["id"]), row["kind"]
		if id == "" {
			id = fmt.Sprint(row["id"])
		}
		ks := str(kind)
		when := datesz(l, str(row["created_at"])+str(row["created"]))
		kindCell := ""
		if ks != "" { // NoteHop has one kind and does not name it
			kindCell = hChip("", keyLabel(l, ks))
		}
		if sc := row["score"]; sc != nil {
			kindCell += " " + `<span class="chip locked" title="` + esc(fmt.Sprintf(tl(l, "rep.score"), sc)) + `">` + esc(fmt.Sprint(sc)) + `</span>`
		}
		subject := txt("")
		preview, name := reportPreview(l, ap.Slug, row)
		if row["note_id"] != nil {
			subject = preview
		}
		if sub, ok := row["subject"].(map[string]any); ok {
			subject = txt(reportSubject(l, sub))
		}
		for _, k := range []string{"content", "image"} {
			if c, ok := row[k].(map[string]any); ok && str(c["url"]) != "" {
				subject = txt(str(c["url"]))
			}
		}
		summary := strings.TrimSpace(str(row["reason"]) + " " + str(row["summary"]) + " " + str(row["note"]))
		ur := uiRow{Pick: id + "|" + ks, PickLabel: tl(l, "bulk.pick") + " " + name, Cells: []uiCell{{when, "small nw"}, {template.HTML(kindCell), "nw"}, {subject, "small cut"}, {txt(summary), "small cut"}, {template.HTML(stChip(l, str(row["status"]))), "nw"}}}
		if can {
			for _, act := range m.ReportActions(kind) {
				ur.Actions = append(ur.Actions, uiAction{Label: actionLabel(l, act), Action: act, URL: base + "/" + url.PathEscape(id) + "/actions", Fields: [][2]string{{"kind", ks}},
					ID: dlgID(len(p.Rows), "r", ks, id, act), Target: name, What: reportWhat(l, ap.Slug, m, act, name), Danger: destructiveAction(act)})
			}
		}
		p.Rows = append(p.Rows, ur)
	}
	if can && len(rows) > 0 {
		p.BulkURL = base + "/actions"
		p.BulkActions = a.bulkChoices(l, choices)
		p.BulkHidden = [][2]string{{"status", status}}
		if takesCopies(ap.Slug, noteActions(m)) {
			p.BulkNotes = map[string]string{"takedown": tl(l, "bulk.note.takedown")}
		}
	} else {
		for i := range p.Rows {
			p.Rows[i].Pick = ""
		}
	}
	return p
}

// ---- User (detail) ----

func (a *App) rolesForm(l, id string, options, held []string, admin bool) template.HTML {
	var b strings.Builder
	if admin {
		b.WriteString(`<form method="post" action="/users/` + esc(url.PathEscape(id)) + `/actions"><input type="hidden" name="action" value="set_roles">`)
	}
	b.WriteString(`<div class="role-list" role="group" aria-label="` + esc(tl(l, "user.roles")) + `">`)
	for _, o := range options {
		desc := tl(l, "role.app")
		if _, ok := map[string]bool{"owner": true, "admin": true, "moderator": true, "support": true}[o]; ok {
			desc = tl(l, "role."+o)
		}
		dis := ""
		if !admin || o == "owner" { // ownership is set on HOP ID, never here
			dis = " disabled"
		}
		chk := ""
		if contains(held, o) {
			chk = " checked"
		}
		b.WriteString(`<label class="check role"><input type="checkbox" name="roles" value="` + esc(o) + `"` + chk + dis + `><span><b>` + esc(keyLabel(l, o)) + `</b><small class="muted">` + esc(desc) + `</small></span></label>`)
	}
	b.WriteString(`</div>`)
	if admin {
		b.WriteString(`<p class="muted small">` + esc(tl(l, "user.roles_hint")) + `</p><label for="roles-reason">` + esc(tl(l, "action.reason")) + `</label><input id="roles-reason" type="text" name="reason" required maxlength="255"><button class="btn" type="submit">` + esc(tl(l, "action.set_roles")) + `</button></form>`)
	}
	return template.HTML(b.String())
}

func kvLines(l string, rows [][2]string) []uiKV {
	var out []uiKV
	for _, r := range rows {
		if r[1] != "" {
			out = append(out, uiKV{r[0], txt(r[1])})
		}
	}
	return out
}

func appSummarySection(l, name string, u map[string]any, errText string, kind string) uiSection {
	sec := uiSection{Title: name}
	switch {
	case len(u) > 0:
		chip := func(v any) template.HTML { return template.HTML(stChip(l, str(v))) }
		kv := []uiKV{{tl(l, "col.status"), chip(u["status"])}}
		switch kind {
		case "pixel", "note":
			kv = append(append(kv, summaryFacts(l, u)...), accountFacts(l, u)...)
		default:
			kv = append(kv, uiKV{tl(l, "col.first_sign_in"), datesz(l, fmt.Sprint(u["created_at"]))}, uiKV{tl(l, "col.last_seen"), datesz(l, fmt.Sprint(u["last_seen_at"]))})
		}
		sec.KV = kv
	case errText != "":
		sec.HTML = template.HTML(`<p class="flash err small">` + esc(errText) + `</p>`)
	default:
		sec.Empty = tl(l, "user.app_not_linked")
	}
	return sec
}

type userDetailIn struct {
	ID, Raw, Tab                       string
	U                                  user360
	Protected, Admin, Owner, Note      bool
	Options                            []string
	Pixel, NoteU, File, Pay            map[string]any
	PixelErr, NoteErr, FileErr, PayErr string
}

func (a *App) userDetailPage(r *http.Request, in userDetailIn) detailPage {
	l := a.langOf(r)
	u, p := in.U, in.U.Profile
	uid := url.PathEscape(in.ID)
	d := detailPage{Title: "@" + str(p["username"]), Back: "/users", BackLabel: tl(l, "back")}
	if n := str(p["name"]); n != "" {
		d.Chips = append(d.Chips, uiChip{n, "plain"})
	}
	d.Chips = append(d.Chips, uiChip{keyLabel(l, str(p["status"])), str(p["status"])})
	for _, role := range u.Roles {
		d.Chips = append(d.Chips, uiChip{keyLabel(l, role), roleClass(role)})
	}
	base := "/users/" + uid
	for _, t := range [][2]string{{"profile", "tab.profile"}, {"content", "tab.content"}, {"sessions", "tab.sessions"}, {"activity", "tab.activity"}} {
		d.Tabs = append(d.Tabs, navItem{Label: tl(l, t[1]), Href: base + "?tab=" + t[0], On: in.Tab == t[0]})
	}
	if in.Admin && !in.Protected {
		who := "@" + str(p["username"])
		act := func(name string) uiAction {
			return uiAction{Label: actionLabel(l, name), Action: name, URL: base + "/actions", ID: dlgID(0, "u", uid, name), Target: who}
		}
		toggle := act("suspend")
		if str(p["status"]) == "suspended" {
			toggle = act("activate")
		}
		d.Actions = []uiAction{act("revoke_sessions"), act("revoke_tokens")}
		if !ownerOnly(current(r), u.Roles, "delete") {
			d.Actions = append(append([]uiAction{toggle}, d.Actions...),
				uiAction{Label: tl(l, "action.delete"), Action: "delete", URL: base + "/actions", ID: dlgID(0, "u", uid, "delete"), Danger: true, Typed: who, Target: who})
		}
	}
	switch in.Tab {
	case "content":
		var kv []uiKV
		if u.Tokens != nil && u.Counts != nil { // counted from the list, so this tab and the others say the same
			own, service, split := u.apiKeys()
			u.Counts["api_tokens"] = activeKeys(own)
			delete(u.Counts, "service_tokens")
			if split {
				u.Counts["service_tokens"] = activeKeys(service)
			}
		}
		for _, k := range sortedKeys(u.Counts) {
			kv = append(kv, uiKV{keyLabel(l, k), txt(humanIntL(l, u.Counts[k]))})
		}
		d.Sections = append(d.Sections, uiSection{KV: kv, Empty: map[bool]string{true: tl(l, "none")}[len(kv) == 0]})
		pixel, note := appSummarySection(l, "PixelHop", in.Pixel, in.PixelErr, "pixel"), appSummarySection(l, "NoteHop", in.NoteU, in.NoteErr, "note")
		file, pay := appSummarySection(l, "FileHop", in.File, in.FileErr, "file"), appSummarySection(l, "PayHop", in.Pay, in.PayErr, "file")
		a.addAccountMenus(r, &u, map[string]*uiSection{"pixelhop": &pixel, "notehop": &note, "filehop": &file, "payhop": &pay},
			map[string]map[string]any{"pixelhop": in.Pixel, "notehop": in.NoteU, "filehop": in.File, "payhop": in.Pay})
		d.Sections = append(d.Sections, pixel, note, file, pay)
		t := &uiTable{}
		for _, row := range u.RecentLinks {
			t.Rows = append(t.Rows, []template.HTML{txt(str(row["slug"])), txt(str(row["target_url"])), template.HTML(stChip(l, str(row["status"]))), txt(fmt.Sprint(row["clicks"]))})
		}
		d.Sections = append(d.Sections, uiSection{Title: tl(l, "user.links"), Table: t, Empty: map[bool]string{true: tl(l, "none")}[len(t.Rows) == 0]})
	case "sessions":
		var kv []uiKV
		for _, k := range sortedAnyKeys(u.Sessions) {
			kv = append(kv, uiKV{keyLabel(l, k), txt(fmt.Sprint(u.Sessions[k]))})
		}
		d.Sections = append(d.Sections, uiSection{Title: tl(l, "col.sessions"), KV: kv})
		t := &uiTable{Cols: []string{tl(l, "col.when"), tl(l, "col.ip"), tl(l, "col.detail")}}
		for _, row := range u.Logins {
			dev := strings.Join(nonEmpty(strings.TrimSpace(str(row["country"])+" "+str(row["city"])), str(row["device"]), str(row["browser"]), str(row["provider"])), " · ")
			if row["is_proxy"] == true {
				dev += " · " + tl(l, "chip.proxy")
			}
			t.Rows = append(t.Rows, []template.HTML{datesz(l, fmt.Sprint(row["at"])), txt(str(row["ip"])), txt(dev)})
		}
		d.Sections = append(d.Sections, uiSection{Title: tl(l, "user.logins"), Table: t, Empty: map[bool]string{true: tl(l, "none")}[len(t.Rows) == 0]})
		// The API keys of the account: name, dates and what they may do; HOP ID never sends the key itself.
		own, service, _ := u.apiKeys()
		title := tl(l, "lbl.api_tokens")
		if len(own) > 0 || u.APILimits.MaxKeys > 0 {
			title += " · " + u.keyCount(l, own)
		}
		d.Sections = append(d.Sections, keySection(l, title, own))
		if len(service) > 0 {
			sec := keySection(l, tl(l, "lbl.service_tokens")+" · "+humanIntL(l, activeKeys(service)), service)
			sec.HTML = template.HTML(`<p class="muted small">` + esc(tl(l, "keys.service_hint")) + `</p>`)
			d.Sections = append(d.Sections, sec)
		}
	case "activity":
		t := &uiTable{Cols: []string{tl(l, "col.when"), tl(l, "col.action"), tl(l, "col.detail")}}
		for _, row := range u.Activity {
			t.Rows = append(t.Rows, []template.HTML{datesz(l, fmt.Sprint(row["at"])), txt(strings.TrimSpace(str(row["action"]) + " " + str(row["model"]))), txt(str(row["description"]))})
		}
		d.Sections = append(d.Sections, uiSection{Title: tl(l, "user.activity"), Table: t, Empty: map[bool]string{true: tl(l, "none")}[len(t.Rows) == 0]})
		var nb strings.Builder
		if len(u.Notes) > 0 {
			nb.WriteString(`<ul class="notes small">`)
			for _, n := range u.Notes {
				nb.WriteString(`<li><span class="muted">` + string(datesz(l, fmt.Sprint(n["created_at"]))) + ` · ` + esc(str(n["author"])) + `:</span> ` + esc(str(n["text"])) + `</li>`)
			}
			nb.WriteString(`</ul>`)
		}
		if in.Note && !in.Protected {
			nb.WriteString(`<form class="act-form" method="post" action="` + esc(base) + `/actions"><label class="sr" for="f-user-text-1">` + esc(tl(l, "user.notes")) + `</label><input id="f-user-text-1" type="text" name="text" placeholder="` + esc(tl(l, "user.notes")) + `" required><input type="hidden" name="action" value="note"><button class="btn" type="submit">` + esc(tl(l, "action.note")) + `</button></form>`)
		}
		d.Sections = append(d.Sections, uiSection{Title: tl(l, "user.notes"), HTML: template.HTML(nb.String())})
		if in.Raw != "" {
			d.Sections = append(d.Sections, uiSection{HTML: template.HTML(`<details><summary>` + esc(tl(l, "raw.json")) + `</summary><pre class="mono">` + esc(in.Raw) + `</pre></details>`)})
		}
	default:
		email := esc(str(p["email"]))
		if p["verified"] == true {
			email += " " + hChip("active", tl(l, "chip.verified"))
		} else {
			email += " " + hChip("", tl(l, "chip.unverified"))
		}
		if p["mfa"] == true {
			email += " " + hChip("admin", tl(l, "login.mfa_chip"))
		}
		kv := []uiKV{{tl(l, "login.hop_id"), txt(str(p["sub"]) + fmt.Sprint(map[bool]string{true: in.ID}[str(p["sub"]) == ""]))}, {tl(l, "col.email"), template.HTML(email)}}
		kv = append(kv, kvLines(l, [][2]string{{tl(l, "col.bio"), str(p["bio"])}, {tl(l, "user.website"), str(p["website"])}, {tl(l, "user.location"), str(p["location"])}})...)
		if p["created_at"] != nil {
			kv = append(kv, uiKV{tl(l, "col.joined"), datesz(l, fmt.Sprint(p["created_at"]))})
		}
		if u.Tokens != nil {
			own, service, _ := u.apiKeys()
			line := u.keyCount(l, own)
			if n := activeKeys(service); n > 0 {
				line += " · " + fmt.Sprintf(tl(l, "keys.plus_service"), humanIntL(l, n))
			}
			kv = append(kv, uiKV{tl(l, "lbl.api_tokens"), hLink(base+"?tab=sessions", line)})
		}
		d.Sections = append(d.Sections, uiSection{KV: kv})
		if in.Protected {
			d.Sections = append(d.Sections, uiSection{HTML: template.HTML(`<p role="status">` + esc(tl(l, "user.superadmin_locked")) + `</p>`)})
		}
		d.Sections = append(d.Sections, uiSection{Title: tl(l, "user.roles"), HTML: a.rolesForm(l, in.ID, in.Options, u.Roles, in.Owner && !in.Protected)})
	}
	return d
}

// keySection lists API keys. What a key may do and its end date show when HOP ID sends them.
func keySection(l, title string, list []map[string]any) uiSection {
	scopes, expires := false, false
	for _, k := range list {
		_, s := k["scopes"]
		_, e := k["expires_at"]
		scopes, expires = scopes || s, expires || e
	}
	t := &uiTable{Cols: []string{tl(l, "col.name")}}
	if scopes {
		t.Cols = append(t.Cols, tl(l, "keys.scopes"))
	}
	t.Cols = append(t.Cols, tl(l, "keys.last_used"), tl(l, "lbl.created_at"))
	if expires {
		t.Cols = append(t.Cols, tl(l, "lbl.expires_at"))
	}
	when := func(v any) template.HTML {
		if str(v) == "" {
			return txt("–")
		}
		return datesz(l, str(v))
	}
	for _, k := range list {
		row := []template.HTML{txt(str(k["name"]))}
		if s := str(k["service"]); s != "" {
			row[0] = txt(fmt.Sprintf(tl(l, "keys.made_by"), appName(s)))
		}
		if scopes {
			var can []string
			if sc, ok := k["scopes"].([]any); ok {
				for _, x := range sc {
					can = append(can, str(x))
				}
			}
			// HOP ID lets a key without permissions, or with "*", do everything except images, which a key must name.
			if len(can) == 0 {
				can = []string{"*"}
			}
			for i := range can {
				if can[i] == "*" {
					can[i] = tl(l, "keys.all")
				}
			}
			row = append(row, txt(strings.Join(can, ", ")))
		}
		row = append(row, when(k["last_used_at"]), when(k["created_at"]))
		if expires {
			row = append(row, when(k["expires_at"]))
		}
		t.Rows = append(t.Rows, row)
	}
	return uiSection{Title: title, Table: t, Empty: map[bool]string{true: tl(l, "none")}[len(t.Rows) == 0]}
}

func nonEmpty(v ...string) []string {
	var out []string
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

func sortedKeys(m map[string]int64) []string {
	var k []string
	for key := range m {
		k = append(k, key)
	}
	sortStrings(k)
	return k
}

func sortedAnyKeys(m map[string]any) []string {
	var k []string
	for key := range m {
		k = append(k, key)
	}
	sortStrings(k)
	return k
}

// ---- Content item (detail) ----

func (a *App) itemDetailPage(r *http.Request, ap *db.App, m *Manifest, typ, id string, it row, raw string, can bool) detailPage {
	l := a.langOf(r)
	name := it.Title
	if name == "" {
		name = typ + " " + id
	}
	d := detailPage{Title: name, Back: "/apps/" + ap.Slug + "/content?type=" + url.QueryEscape(typ), BackLabel: tl(l, "back"), Link: it.URL}
	d.Chips = append(d.Chips, uiChip{keyLabel(l, it.Status), it.Status})
	for _, f := range it.Flags {
		d.Chips = append(d.Chips, uiChip{keyLabel(l, f), ""})
	}
	if ct := m.ContentType(typ); can && ct != nil {
		d.Actions = a.itemActions(l, ap.Slug, typ, id, name, 0, ct.Actions, it.Status, it.Flags, it.Extra, true)
	}
	kv := []uiKV{{tl(l, "col.item_id"), template.HTML(`<span class="mono">` + esc(it.ID) + `</span>`)}}
	if it.URL != "" {
		e := uiKV{tl(l, "col.url"), txt(it.URL)}
		// Only an http(s) address becomes a link; any other scheme (javascript:, data:) stays plain escaped text.
		if webURL(it.URL) {
			e.V = template.HTML(`<a href="`+esc(it.URL)+`" target="_blank" rel="noopener">`+esc(it.URL)+`</a> `) + visitButtons(l, it.URL)
		}
		kv = append(kv, e)
	}
	kv = append(kv, uiKV{tl(l, "col.owner"), a.ownerCell(r, ap.Slug, it)}, uiKV{tl(l, "col.created"), datesz(l, it.Created)})
	sess := current(r)
	admin := sess != nil && isAdmin(sess)
	for _, k := range sortedAnyKeys(it.Extra) {
		// The menu's actions and the creation time are already on the page, an empty value says nothing, and an
		// address of the uploader is for owners and admins only (as on Feedback).
		if k == "actions" || k == "created" || emptyValue(it.Extra[k]) || (!admin && isIPKey(k)) {
			continue
		}
		// The content warning is a word of the apps ("adult", "none"), a switch is On or Off.
		if v, ok := it.Extra[k].(bool); ok {
			kv = append(kv, uiKV{keyLabel(l, k), txt(tl(l, map[bool]string{true: "settings.on", false: "settings.off"}[v]))})
			continue
		}
		if k == "content_warning" {
			if v := str(it.Extra[k]); v != "none" {
				kv = append(kv, uiKV{keyLabel(l, k), txt(keyLabel(l, v))})
			}
			continue
		}
		// An address in the extra fields (direct_url, …) is a link with Visit and Copy too, not plain text.
		if v, ok := it.Extra[k].(string); ok && webURL(v) {
			kv = append(kv, uiKV{keyLabel(l, k), template.HTML(`<a href="`+esc(v)+`" target="_blank" rel="noopener">`+esc(v)+`</a> `) + visitButtons(l, v)})
			continue
		}
		kv = append(kv, uiKV{keyLabel(l, k), txt(jsonCompact(it.Extra[k]))})
	}
	sec := uiSection{KV: kv}
	if it.Preview != "" {
		sec.HTML = template.HTML(`<p><img class="preview" src="` + esc(it.Preview) + `" alt=""></p>`)
	}
	d.Sections = append(d.Sections, sec)
	if raw != "" {
		d.Sections = append(d.Sections, uiSection{HTML: template.HTML(`<details><summary>` + esc(tl(l, "raw.json")) + `</summary><pre class="mono">` + esc(raw) + `</pre></details>`)})
	}
	return d
}

// emptyValue is a value with nothing to show: null, "", [] or {}.
func emptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

// isIPKey is a field that carries a network address (ip, uploader_ip, last_ip).
func isIPKey(k string) bool {
	return k == "ip" || strings.HasSuffix(k, "_ip") || strings.HasPrefix(k, "ip_")
}

func reQuote(s string) string { return "^" + regexp.QuoteMeta(s) + "$" }

func jsonCompact(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return strings.Trim(string(b), `"`)
}

// suffix is " (12 albums)": the count and its unit in parentheses, or nothing when the count is empty.
func suffix(l string, v any, unitKey string) string {
	if s := humanAnyL(l, v); s != "" && s != "0" {
		return " (" + s + " " + tl(l, unitKey) + ")"
	}
	return ""
}
