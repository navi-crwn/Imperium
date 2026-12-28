package app

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/navi-crwn/imperium/internal/db"
	"github.com/navi-crwn/imperium/internal/hopproto"
)

// Generic modules driven by each app's /hop/manifest: content lists with
// actions, the report queue, settings and extensions. Imperium renders
// whatever an app declares, so a new app needs no code here.

// Manifest is what an app says about itself.
type Manifest struct {
	App          string              `json:"app"`
	Name         string              `json:"name"`
	Icon         string              `json:"icon"`
	BaseURL      string              `json:"base_url"`
	Version      string              `json:"version"` // PixelHop tells it here; completeManifest reads it
	Capabilities []string            `json:"capabilities"`
	ContentTypes []ContentType       `json:"content_types"`
	Extensions   []string            `json:"extensions"`
	Settings     []SettingDef        `json:"settings_schema"`
	Actions      map[string][]string `json:"actions"` // user/report/content action names, as PixelHop and NoteHop list them
	FetchedAt    time.Time           `json:"-"`
}

type ContentType struct {
	Type    string   `json:"type"`
	Label   string   `json:"label"`
	Actions []string `json:"actions"`
	NoBulk  []string `json:"-"` // the actions that stay on the item page (completeManifest)
}

type SettingDef struct {
	Key             string `json:"key"`
	Type            string `json:"type"`
	Description     string `json:"description"`
	RestartRequired bool   `json:"restart_required"`
	Readonly        bool   `json:"readonly"`
	Value           any    `json:"value"`
	Default         any    `json:"default"`
}

func (m *Manifest) Has(c string) bool { return contains(m.Capabilities, c) }

// HasReports: the app declares the reports capability or report actions.
func (m *Manifest) HasReports() bool { return m.Has("reports") || len(m.Actions["report"]) > 0 }

// HasSettings: the app declares the settings capability or a settings schema.
func (m *Manifest) HasSettings() bool { return m.Has("settings") || len(m.Settings) > 0 }

// ReportActions are the buttons a report row gets, by kind: LinkHop's abuse
// flags (confirm/restore) and visitor reports (investigate/close), else what the
// manifest lists, else dismiss/resolve.
func (m *Manifest) ReportActions(kind any) []string {
	k, _ := kind.(string) // an app that sends no "kind" (or a number) must not break the whole page
	switch k {
	case "flag":
		return []string{"confirm", "restore"}
	case "report":
		return []string{"investigate", "close"}
	}
	if acts := m.Actions["report"]; len(acts) > 0 {
		return acts
	}
	return []string{"dismiss", "resolve"}
}

// takesReportAction is for one row: its buttons, and the Undo that opens a closed report again.
func (m *Manifest) takesReportAction(kind, action string) bool {
	return contains(m.ReportActions(kind), action) || (action == "reopen" && reportReopen(m, kind, "close"))
}

// maxBulk bounds one bulk request, so a mis-click cannot walk thousands of rows.
const maxBulk = 200

var extActions = map[string][]string{
	"ip":      {"ban", "unban", "unwatch"},
	"domains": {"add", "remove"},
	"names":   {"release"},
}

// extActionsOf are the actions Imperium offers for an extension of an app: of those it knows, the ones the app's manifest
// names (actions.ip). LinkHop names none and takes them all. PixelHop up to 3.15 names none either; it has no watch list
// and blocks an address for good, whatever end date it is sent, so until is only offered when the manifest has "ban_until".
func extActionsOf(slug string, m *Manifest, ext string) (acts []string, until bool) {
	named, told := m.Actions[ext]
	switch {
	case told:
	case slug == "pixelhop" && ext == "ip":
		named = []string{"ban", "unban"}
	default:
		return extActions[ext], true
	}
	for _, act := range extActions[ext] {
		if contains(named, act) {
			acts = append(acts, act)
		}
	}
	return acts, contains(named, "ban_until")
}

func (m *Manifest) ContentType(t string) *ContentType {
	for i := range m.ContentTypes {
		if m.ContentTypes[i].Type == t {
			return &m.ContentTypes[i]
		}
	}
	return nil
}

// manifestCache holds the manifests fetched so far, per App instance.
type manifestCache struct {
	sync.Mutex
	m map[string]*Manifest
}

// source is an app Imperium can read through the protocol: HOP ID itself
// ("hub", prefix /api/hop) or a registry app with the admin_api capability.
func (a *App) source(ctx context.Context, slug string) (*db.App, bool) {
	if slug == "hub" {
		return &db.App{Slug: "hub", Name: "HOP ID", URL: a.cfg.HopURL, Prefix: "/api/hop", Secret: a.cfg.HopSecret, Capabilities: []string{"admin_api"}, Status: "active"}, true
	}
	ap, err := a.db.App(ctx, slug)
	if err != nil || !ap.Can("admin_api") || ap.Secret == "" {
		return nil, false
	}
	return ap, true
}

// manifest fetches (and caches for ten minutes) an app's manifest.
func (a *App) manifest(ctx context.Context, s *db.Session, ap *db.App, force bool) (*Manifest, error) {
	a.manifests.Lock()
	if m, ok := a.manifests.m[ap.Slug]; ok && !force && time.Since(m.FetchedAt) < 10*time.Minute {
		a.manifests.Unlock()
		return m, nil
	}
	a.manifests.Unlock()
	var m Manifest
	env, err := a.send(ctx, s, a.target(*ap), "GET", "/manifest", nil)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(env.Data, &m); err != nil {
		return nil, err
	}
	completeManifest(ap.Slug, &m)
	dropUnknownActions(ap.Slug, &m)
	m.FetchedAt = time.Now()
	a.manifests.Lock()
	a.manifests.m[ap.Slug] = &m
	a.manifests.Unlock()
	return &m, nil
}

// lastManifest is the newest manifest an app ever gave, however old: when the app gives no answer it still says
// which pages the app has. Nil when there never was one.
func (a *App) lastManifest(slug string) *Manifest {
	a.manifests.Lock()
	defer a.manifests.Unlock()
	return a.manifests.m[slug]
}

// call does a signed call to an app and decodes data into out.
func (a *App) call(ctx context.Context, s *db.Session, ap *db.App, method, path string, body, out any) error {
	env, err := a.send(ctx, s, a.target(*ap), method, path, body)
	if err != nil {
		return err
	}
	if out != nil && len(env.Data) > 0 {
		return json.Unmarshal(env.Data, out)
	}
	return nil
}

// row is one generic content row; unknown fields are kept in Extra.
type row struct {
	ID      string         `json:"id"`
	Type    string         `json:"type"`
	Title   string         `json:"title"`
	Owner   map[string]any `json:"owner"`
	Status  string         `json:"status"`
	Created string         `json:"created_at"`
	URL     string         `json:"url"`
	Preview string         `json:"preview"`
	Flags   []string       `json:"flags"`
	Size    int64          `json:"size"`
	Clicks  int64          `json:"clicks"`
	Views   int64          `json:"views"`
	Extra   map[string]any `json:"-"`
}

func (r *row) UnmarshalJSON(b []byte) error {
	type plain row
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*r = row(p)
	_ = json.Unmarshal(b, &r.Extra)
	for _, k := range []string{"id", "type", "title", "owner", "status", "created_at", "url", "preview", "flags", "size", "clicks", "views"} {
		delete(r.Extra, k)
	}
	if contains(r.Flags, "adult") { // PixelHop and NoteHop send "adult" and "nsfw" for one and the same warning
		r.Flags = slices.DeleteFunc(r.Flags, func(f string) bool { return f == "adult" && contains(p.Flags, "nsfw") })
	}
	if r.Created == "" {
		r.Created = str(r.Extra["created"])
	}
	return nil
}

func (r row) OwnerName() string {
	if r.Owner == nil {
		return ""
	}
	if u := str(r.Owner["username"]); u != "" {
		return "@" + u
	}
	if n := strings.TrimSpace(str(r.Owner["name"])); n != "" {
		return n
	}
	return str(r.Owner["sub"])
}

func (r row) OwnerSub() string {
	if r.Owner == nil {
		return ""
	}
	return str(r.Owner["sub"])
}

// aliasOwner hides an aliased person in the owner object an app sent with a content row: the username and
// the name become the alias, the email goes. It matches by the username or email the app reports.
func (a *App) aliasOwner(o map[string]any) {
	if o == nil {
		return
	}
	alias := a.cfg.Alias(str(o["username"]), str(o["email"]))
	if alias == "" {
		return
	}
	o["username"] = alias
	if _, ok := o["name"]; ok {
		o["name"] = alias
	}
	if _, ok := o["email"]; ok {
		o["email"] = ""
	}
}

func (a *App) aliasRows(rows []row) {
	for i := range rows {
		a.aliasOwner(rows[i].Owner)
	}
}

// canActIn says whether the session may run a content/report action on one
// app. admin:<app> is an admin of that app only (hub contract, HEL.ink
// User.php roleNames); owner, admin and moderator act everywhere.
func canActIn(s *db.Session, app string) bool {
	return isAdmin(s) || contains(s.Roles, "moderator") || contains(s.Roles, "admin:"+app)
}

func (a *App) withSource(w http.ResponseWriter, r *http.Request) (*db.App, *Manifest, bool) {
	if !canSee(current(r), r.PathValue("app")) { // before the lookup, so an unknown slug answers like a forbidden one
		a.forbidden(w, r)
		return nil, nil, false
	}
	ap, ok := a.source(r.Context(), r.PathValue("app"))
	if !ok {
		a.noAdminApp(w, r)
		return nil, nil, false
	}
	m, err := a.manifest(r.Context(), current(r), ap, r.URL.Query().Get("refresh") == "1")
	if err != nil && r.Method == http.MethodPost {
		l := a.langOf(r)
		st, msg, tech := failText(l, ap.Name, err)
		if noAnswer(err) { // before the action itself, so the reader can be told that nothing changed
			msg = fmt.Sprintf(tl(l, "act.not_sent"), ap.Name)
		}
		a.failPage(w, r, st, ap.Name, msg, tech, "/apps/"+ap.Slug)
		return nil, nil, false
	}
	if err != nil && failKind(err) == "not_found" { // an app from before the manifest
		a.failPage(w, r, http.StatusNotFound, ap.Name, failLine(a.langOf(r), ap.Name, err), err.Error(), "/apps")
		return nil, nil, false
	}
	if err != nil {
		a.failApp(w, r, ap.Name, ap.Name, err, "/apps")
		return nil, nil, false
	}
	return ap, m, true
}

// noAdminApp answers for an app Imperium cannot manage: a registry app without the admin API gets its own small
// page (its health and a link to the site), anything else is a plain 404.
func (a *App) noAdminApp(w http.ResponseWriter, r *http.Request) {
	l := a.langOf(r)
	ap, err := a.db.App(r.Context(), r.PathValue("app"))
	if err != nil || ap == nil || r.URL.Path != "/apps/"+ap.Slug {
		a.failPage(w, r, http.StatusNotFound, tl(l, "err.h.title"), tl(l, "err.h.unknown_app"), "", "/apps")
		return
	}
	if r.URL.Query().Get("refresh") == "1" {
		a.probeApps(r.Context(), current(r), []db.App{*ap})
	}
	a.render(w, r, "appinfo.html", ap.Name, map[string]any{"App": ap, "Health": a.healthSnapshot()[ap.Slug]})
}

// needModule answers 404 when the app's manifest does not declare the page asked for: FileHop and
// PayHop have no content, reports or settings, and their links used to end in a raw "http_405".
func (a *App) needModule(w http.ResponseWriter, r *http.Request, ap *db.App, has bool) bool {
	if has {
		return true
	}
	a.failPage(w, r, http.StatusNotFound, ap.Name, fmt.Sprintf(a.Tr(r, "err.h.no_page"), ap.Name), "", "/apps/"+ap.Slug)
	return false
}

// PixelHop applies status predicates to images only: every album row is
// emitted as visible regardless of the requested status. The predicates
// overlap (a visible image may also be expiring); they are not stored states.
// An unknown status is refused locally, not forwarded where it would be
// silently ignored.
var pixelHopStatuses = []string{"visible", "hidden", "private", "expiring"}

// GET /apps/{app}/content?type=&q=&status=&owner=&cursor=
func (a *App) content(w http.ResponseWriter, r *http.Request) {
	ap, m, ok := a.withSource(w, r)
	if !ok || !a.needModule(w, r, ap, len(m.ContentTypes) > 0) {
		return
	}
	q := r.URL.Query()
	typ := q.Get("type")
	if typ == "" && len(m.ContentTypes) > 0 {
		typ = m.ContentTypes[0].Type
	}
	ct := m.ContentType(typ)
	status := q.Get("status")
	var errMsg string
	if ap.Slug == "pixelhop" {
		if typ != "image" {
			status = "" // albums have no status downstream; never pretend to filter them
		} else if status != "" && !contains(pixelHopStatuses, status) {
			errMsg = a.Tr(r, "content.bad_status")
		}
	}
	params := url.Values{"type": {typ}, "q": {q.Get("q")}, "status": {status}, "owner": {q.Get("owner")}, "cursor": {q.Get("cursor")}, "limit": {"25"}}
	var rows []row
	var next string
	var total int
	var env *hopproto.Envelope
	var err error
	if errMsg == "" {
		env, err = a.send(r.Context(), current(r), a.target(*ap), "GET", "/content?"+params.Encode(), nil)
	}
	if err != nil {
		errMsg = failLine(a.langOf(r), ap.Name, err)
	} else if env != nil {
		_ = json.Unmarshal(env.Data, &rows)
		a.aliasRows(rows)
		if env.Page != nil {
			next, total = env.Page.Next, env.Page.Total
		}
	}
	a.render(w, r, "list.html", ap.Name+" · "+typeLabel(a.langOf(r), typ, ct), map[string]any{"App": ap, "M": m, "Switch": a.appSwitch(r, "content", ap.Slug), "P": a.contentPage(r, ap, m, typ, ct, rows, errMsg, next, total, status, pixelHopStatuses, canActIn(current(r), ap.Slug))})
}

// GET /apps/{app}/content/{type}/{id}
func (a *App) item(w http.ResponseWriter, r *http.Request) {
	ap, m, ok := a.withSource(w, r)
	if !ok {
		return
	}
	typ, id := r.PathValue("type"), r.PathValue("id")
	env, err := a.send(r.Context(), current(r), a.target(*ap), "GET", "/content/"+url.PathEscape(typ)+"/"+url.PathEscape(id), nil)
	if err != nil {
		a.failApp(w, r, ap.Name, ap.Name, err, "/apps/"+ap.Slug+"/content?type="+url.QueryEscape(typ))
		return
	}
	var it row
	_ = json.Unmarshal(env.Data, &it)
	a.aliasOwner(it.Owner)
	var pretty any
	_ = json.Unmarshal(env.Data, &pretty)
	if m, ok := pretty.(map[string]any); ok { // the raw JSON panel shows the same owner object
		if o, ok := m["owner"].(map[string]any); ok {
			a.aliasOwner(o)
		}
	}
	a.render(w, r, "detail.html", ap.Name+" · "+itemName(it, id), map[string]any{"App": ap, "M": m, "P": a.itemDetailPage(r, ap, m, typ, id, it, jsonPretty(pretty), canActIn(current(r), ap.Slug))})
}

// POST /apps/{app}/content/{type}/{id}/actions
func (a *App) itemAction(w http.ResponseWriter, r *http.Request) {
	s := current(r)
	ap, m, ok := a.withSource(w, r)
	if !ok {
		return
	}
	typ, id := r.PathValue("type"), r.PathValue("id")
	back := "/apps/" + ap.Slug + "/content/" + url.PathEscape(typ) + "/" + url.PathEscape(id)
	_ = r.ParseForm()
	action := r.FormValue("action")
	if needAck(action, r.FormValue("ack")) {
		a.flashError(w, a.Tr(r, "err.need_ack"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	ct := m.ContentType(typ)
	if !canActIn(s, ap.Slug) || ct == nil || !contains(ct.Actions, action) {
		a.flashError(w, a.Tr(r, "err.forbidden"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	if a.refuseNoReason(w, r, back, r.FormValue("reason")) {
		return
	}
	params := map[string]any{}
	for k, v := range r.Form {
		if strings.HasPrefix(k, "p_") && len(v) > 0 && v[0] != "" {
			params[strings.TrimPrefix(k, "p_")] = v[0]
		}
	}
	reason := strings.TrimSpace(r.FormValue("reason"))
	detail := map[string]any{"reason": reason, "params": params}
	// A content warning goes back to the one before it, so that one is read first. In an app that shows the reason to
	// visitors, Undo brings the old reason along; the log keeps "Undo: …".
	rev, fields, sent := reverseAction(action), [][2]string(nil), reason
	if contains(markActions, action) {
		rev = ""
		if old, ok := r.Form["shown_reason"]; ok && r.FormValue("undo") == "1" && showsReason(ap.Slug, action) {
			sent = strings.TrimSpace(old[0])
			detail["shown_reason"] = sent
		} else if warning, was, ok := a.itemWarning(r, ap, typ, id); ok {
			rev, fields = markUndo(ap.Slug, warning, was)
		}
	}
	var out any // an app may answer with anything; only a takedown says something worth keeping
	err := a.call(r.Context(), s, ap, "POST", "/content/"+url.PathEscape(typ)+"/"+url.PathEscape(id)+"/actions", map[string]any{"action": action, "reason": sent, "params": params}, &out)
	detail["error"] = errString(err)
	noteTakedown(detail, out)
	a.db.AddAudit(r.Context(), &db.Audit{ActorSub: s.Sub, ActorName: s.Username, IP: clientIP(r), App: ap.Slug, Action: typ + "." + action, Target: id, Detail: detail, OK: err == nil})
	if err != nil {
		a.flashFail(w, r, ap.Name, err, "/apps/"+ap.Slug+"/content/"+url.PathEscape(typ)+"/"+url.PathEscape(id))
	} else {
		a.flash(w, a.doneText(r, a.Tr(r, "action.done"), str(detail["original"])))
		if !a.undoDone(w, r) && rev != "" && contains(ct.Actions, rev) {
			a.offerUndo(w, r, r.URL.Path, action, rev, reason, fields)
		}
		if removesContent(ap.Slug, action) {
			http.Redirect(w, r, "/apps/"+ap.Slug+"/content?type="+typ, http.StatusFound)
			return
		}
	}
	http.Redirect(w, r, returnTo(r, back), http.StatusFound)
}

// GET /apps/{app}/reports?status=
func (a *App) reports(w http.ResponseWriter, r *http.Request) {
	ap, m, ok := a.withSource(w, r)
	if !ok || !a.needModule(w, r, ap, m.HasReports()) {
		return
	}
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "open"
	}
	var rows []map[string]any
	var errMsg string
	if err := a.call(r.Context(), current(r), ap, "GET", fmt.Sprintf("/reports?status=%s&limit=%d", url.QueryEscape(status), reportsLimit), nil, &rows); err != nil {
		errMsg = failLine(a.langOf(r), ap.Name, err)
	}
	p := a.reportsPage(r, ap, m, rows, errMsg, status, canActIn(current(r), ap.Slug), reportActionChoices(m, rows))
	if len(rows) >= reportsLimit {
		p.Note = txt(fmt.Sprintf(a.Tr(r, map[bool]string{true: "rep.cut", false: "rep.cut_closed"}[status == "open"]), reportsLimit, ap.Name))
	}
	a.render(w, r, "list.html", ap.Name+" · "+a.Tr(r, "mod.reports"), map[string]any{"App": ap, "M": m, "Switch": a.appSwitch(r, "reports", ap.Slug), "P": p})
}

// POST /apps/{app}/reports/{id}/actions  (form field kind = report|flag|"" picks the upstream path)
func (a *App) reportAction(w http.ResponseWriter, r *http.Request) {
	s := current(r)
	ap, m, ok := a.withSource(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	id, kind, action := r.PathValue("id"), r.FormValue("kind"), r.FormValue("action")
	if needAck(action, r.FormValue("ack")) {
		a.flashError(w, a.Tr(r, "err.need_ack"))
		http.Redirect(w, r, map[bool]string{true: "/reports", false: "/apps/" + ap.Slug + "/reports"}[r.FormValue("next") == "/reports"], http.StatusFound)
		return
	}
	back := "/apps/" + ap.Slug + "/reports"
	if r.FormValue("next") == "/reports" { // the cross-app queue
		back = "/reports"
	}
	if !canActIn(s, ap.Slug) || action == "" {
		a.flashError(w, a.Tr(r, "err.forbidden"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	if !m.takesReportAction(kind, action) {
		a.flashError(w, fmt.Sprintf(a.Tr(r, "act.unknown"), ap.Name))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	if a.refuseNoReason(w, r, back, r.FormValue("reason")) {
		return
	}
	// LinkHop keeps two queues, abuse flags and visitor reports, and routes them by kind; other apps have one.
	path := "/reports/" + url.PathEscape(id) + "/actions"
	if kind == "flag" || kind == "report" {
		path = "/reports/" + url.PathEscape(kind) + "/" + url.PathEscape(id) + "/actions"
	}
	reason := strings.TrimSpace(r.FormValue("reason"))
	var out any
	err := a.call(r.Context(), s, ap, "POST", path, map[string]any{"action": action, "reason": reason}, &out)
	detail := map[string]any{"reason": reason, "error": errString(err)}
	noteTakedown(detail, out)
	a.db.AddAudit(r.Context(), &db.Audit{ActorSub: s.Sub, ActorName: s.Username, IP: clientIP(r), App: ap.Slug, Action: "report." + action, Target: kind + ":" + id, Detail: detail, OK: err == nil})
	if err != nil {
		a.flashFail(w, r, ap.Name, err, back)
	} else {
		a.flash(w, a.doneText(r, a.Tr(r, "action.done"), str(detail["original"])))
		if !a.undoDone(w, r) && reportReopen(m, kind, action) {
			a.offerUndo(w, r, r.URL.Path, action, "reopen", reason, [][2]string{{"kind", kind}, {"next", r.FormValue("next")}})
		}
	}
	http.Redirect(w, r, back, http.StatusFound)
}

// reportActionChoices lists the actions the seen rows allow, so the bulk select
// never offers an action the manifest would refuse on every row.
func reportActionChoices(m *Manifest, rows []map[string]any) []string {
	var out []string
	seen := map[string]bool{}
	kinds := []any{nil}
	for _, row := range rows {
		if k, ok := row["kind"]; ok {
			kinds = append(kinds, k)
		}
	}
	for _, k := range kinds {
		for _, action := range m.ReportActions(k) {
			if !seen[action] {
				seen[action] = true
				out = append(out, action)
			}
		}
	}
	return out
}

// POST /apps/{app}/reports/actions: one action over many rows (bulk). Each row
// keeps its own upstream call and its own audit line; the response is a summary.
func (a *App) reportsBulkAction(w http.ResponseWriter, r *http.Request) {
	s := current(r)
	ap, m, ok := a.withSource(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	back := "/apps/" + ap.Slug + "/reports"
	// Keep the tab the operator was on (open/closed), but only as a relative path.
	if st := strings.TrimSpace(r.FormValue("status")); st == "open" || st == "closed" {
		back += "?status=" + st
	}
	action := strings.TrimSpace(r.FormValue("action"))
	if !canActIn(s, ap.Slug) {
		a.flashError(w, a.Tr(r, "err.forbidden"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	if action == "" {
		a.flashError(w, a.Tr(r, "bulk.no_action"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	// Each ticked row sends "id|kind", so a row's queue can never drift away
	// from its id. Plain id=/kind= pairs stay accepted for scripts and tests.
	picks := r.Form["pick"]
	legacyIDs, legacyKinds := r.Form["id"], r.Form["kind"]
	if len(picks) == 0 && len(legacyIDs) > 0 {
		for i, id := range legacyIDs {
			kind := ""
			if i < len(legacyKinds) {
				kind = legacyKinds[i]
			}
			picks = append(picks, id+"|"+kind)
		}
	}
	if len(picks) == 0 {
		a.flashError(w, a.Tr(r, "bulk.none"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	// The rows are counted first: with nothing ticked the operator is told that,
	// never "this changes many rows".
	if r.FormValue("confirm") != "yes" && confirmAction(action) {
		a.flashError(w, a.Tr(r, "bulk.need_confirm"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	if a.refuseNoReason(w, r, back, r.FormValue("reason")) {
		return
	}
	if len(picks) > maxBulk {
		a.flashError(w, a.Tr(r, "bulk.too_many"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	reason := strings.TrimSpace(r.FormValue("reason"))
	run := a.newBulk()
	for _, pick := range picks {
		id, kind, _ := strings.Cut(pick, "|")
		id = strings.TrimSpace(id)
		kind = strings.TrimSpace(kind)
		// An id the selected action does not cover is skipped, not sent upstream:
		// LinkHop keeps separate flag/report queues with different actions.
		if id == "" || !contains(m.ReportActions(kind), action) {
			run.skipped++
			a.db.AddAudit(r.Context(), &db.Audit{ActorSub: s.Sub, ActorName: s.Username, IP: clientIP(r), App: ap.Slug, Action: "report." + action, Target: kind + ":" + id,
				Detail: map[string]any{"reason": reason, "bulk": true, "skipped": true}, OK: false})
			continue
		}
		if !run.next(pick) {
			continue
		}
		path := "/reports/" + url.PathEscape(id) + "/actions"
		if kind == "flag" || kind == "report" {
			path = "/reports/" + url.PathEscape(kind) + "/" + url.PathEscape(id) + "/actions"
		}
		var out any
		err := a.call(r.Context(), s, ap, "POST", path, map[string]any{"action": action, "reason": reason}, &out)
		detail := map[string]any{"reason": reason, "bulk": true, "error": errString(err)}
		noteTakedown(detail, out)
		a.db.AddAudit(r.Context(), &db.Audit{ActorSub: s.Sub, ActorName: s.Username, IP: clientIP(r), App: ap.Slug, Action: "report." + action, Target: kind + ":" + id, Detail: detail, OK: err == nil})
		run.sent(err)
		run.original(str(detail["original"]))
	}
	a.bulkSummary(w, r, run, ap.Slug, "report."+action, back)
	http.Redirect(w, r, back, http.StatusFound)
}

// paramActions need a value per object (a new owner, a date), which a bulk form
// cannot give; they stay on the item page.
var paramActions = map[string]bool{"transfer": true, "set_expiry": true}

// bulkContentActions are the content type's actions that make sense for many
// rows at once, in the manifest's order.
func bulkContentActions(ct *ContentType) []string {
	if ct == nil {
		return nil
	}
	var out []string
	for _, action := range ct.Actions {
		if !paramActions[action] && !contains(ct.NoBulk, action) {
			out = append(out, action)
		}
	}
	return out
}

// uniquePicks trims the ticked ids and drops blanks and repeats, so a row ticked
// twice (or a crafted form) never sends the same call twice.
func uniquePicks(values []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// POST /apps/{app}/content/actions: one action over many items of one content
// type. Each item keeps its own upstream call and its own audit line.
func (a *App) contentBulkAction(w http.ResponseWriter, r *http.Request) {
	s := current(r)
	ap, m, ok := a.withSource(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	typ := strings.TrimSpace(r.FormValue("type"))
	// Back to the same list: type and filters, as a relative path only.
	back := "/apps/" + ap.Slug + "/content?" + url.Values{"type": {typ}, "q": {r.FormValue("q")}, "status": {r.FormValue("status")}, "owner": {r.FormValue("owner")}}.Encode()
	action := strings.TrimSpace(r.FormValue("action"))
	if !canActIn(s, ap.Slug) {
		a.flashError(w, a.Tr(r, "err.forbidden"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	if action == "" {
		a.flashError(w, a.Tr(r, "bulk.no_action"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	if !contains(bulkContentActions(m.ContentType(typ)), action) {
		a.flashError(w, a.Tr(r, "err.forbidden"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	ids := uniquePicks(r.Form["pick"])
	if len(ids) == 0 {
		a.flashError(w, a.Tr(r, "bulk.none"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	// Counted before the confirmation, so an empty submit is told "no rows", never
	// "this changes many rows".
	if r.FormValue("confirm") != "yes" && confirmAction(action) {
		a.flashError(w, a.Tr(r, "bulk.need_confirm"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	if a.refuseNoReason(w, r, back, r.FormValue("reason")) {
		return
	}
	if len(ids) > maxBulk {
		a.flashError(w, a.Tr(r, "bulk.too_many"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	reason := strings.TrimSpace(r.FormValue("reason"))
	run := a.newBulk()
	for _, id := range ids {
		if !run.next(id) {
			continue
		}
		var out any
		err := a.call(r.Context(), s, ap, "POST", "/content/"+url.PathEscape(typ)+"/"+url.PathEscape(id)+"/actions", map[string]any{"action": action, "reason": reason, "params": map[string]any{}}, &out)
		detail := map[string]any{"reason": reason, "bulk": true, "error": errString(err)}
		noteTakedown(detail, out)
		a.db.AddAudit(r.Context(), &db.Audit{ActorSub: s.Sub, ActorName: s.Username, IP: clientIP(r), App: ap.Slug, Action: typ + "." + action, Target: id, Detail: detail, OK: err == nil})
		run.sent(err)
		run.original(str(detail["original"]))
	}
	a.bulkSummary(w, r, run, ap.Slug, typ+"."+action, back)
	http.Redirect(w, r, back, http.StatusFound)
}

// GET /apps/{app}/settings
func (a *App) settings(w http.ResponseWriter, r *http.Request) {
	ap, m, ok := a.withSource(w, r)
	if !ok || !a.needModule(w, r, ap, m.HasSettings()) {
		return
	}
	var rows []SettingDef
	var errMsg string
	if err := a.call(r.Context(), current(r), ap, "GET", "/settings", nil, &rows); err != nil {
		errMsg = failLine(a.langOf(r), ap.Name, err)
	}
	a.settingsPage(w, r, http.StatusOK, ap, m, rows, errMsg, r.URL.Query().Get("group"), nil, "")
}

// settingsPage shows an app's settings; typed holds what a save that did not go through wanted to set, and beside is the
// text next to such a field about the value it has.
func (a *App) settingsPage(w http.ResponseWriter, r *http.Request, status int, ap *db.App, m *Manifest, rows []SettingDef, errMsg, group string, typed map[string]any, beside string) {
	var sw []navItem
	if isOwner(current(r)) {
		sw = a.appSwitch(r, "settings", ap.Slug)
	}
	groups := settingGroups(a.langOf(r), ap.Slug, rows)
	keepTyped(groups, typed, beside)
	active := activeGroup(groups, group)
	a.renderStatus(w, r, status, "settings.html", ap.Name+" · "+a.Tr(r, "mod.settings"), map[string]any{"App": ap, "M": m, "Rows": rows, "Groups": groups, "Active": active, "Switch": sw, "Err": errMsg, "IsAdmin": isAdmin(current(r)), "Typed": len(typed) > 0})
}

// settingsAgain answers a save that did not go through with the form as it was sent: what the reader typed stays, next
// to what the settings say now. An app that cannot be read just now gives no list; the form itself holds enough for one.
func (a *App) settingsAgain(w http.ResponseWriter, r *http.Request, status int, ap *db.App, m *Manifest, group, msg string, typed map[string]any) {
	var rows []SettingDef
	beside := a.Tr(r, "settings.now")
	if err := a.call(r.Context(), current(r), ap, "GET", "/settings", nil, &rows); err != nil || len(rows) == 0 {
		rows, beside = settingsOfForm(r.Form, m.Settings), a.Tr(r, "settings.was")
	}
	a.settingsPage(w, r, status, ap, m, rows, msg, group, typed, beside)
}

// POST /apps/{app}/settings
// unchanged says whether a setting still has the value the page was opened with (o_<key>). Only what the reader changed
// is sent and logged: the rest may have been changed by somebody else in the meantime.
func unchanged(r *http.Request, key string) bool {
	was, ok := r.Form["o_"+key]
	if !ok {
		return false
	}
	now := r.FormValue("s_" + key)
	if r.FormValue("t_"+key) == "bool" {
		return (now == "1" || now == "true" || now == "on") == (was[0] == "1")
	}
	return strings.ReplaceAll(now, "\r\n", "\n") == strings.ReplaceAll(was[0], "\r\n", "\n")
}

func (a *App) saveSettings(w http.ResponseWriter, r *http.Request) {
	s, l := current(r), a.langOf(r)
	ap, m, ok := a.withSource(w, r)
	if !ok || !a.needModule(w, r, ap, m.HasSettings()) {
		return
	}
	back := "/apps/" + ap.Slug + "/settings"
	if g := r.FormValue("group"); groupIDSafe.MatchString(g) { // back on the sub-tab the save came from
		back += "?group=" + g
	}
	if !isAdmin(s) {
		a.flashError(w, a.Tr(r, "err.forbidden"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	_ = r.ParseForm()
	body := map[string]any{}
	same := func(key string) bool { return unchanged(r, key) }
	for k, v := range r.Form {
		if !strings.HasPrefix(k, "s_") || len(v) == 0 || same(strings.TrimPrefix(k, "s_")) {
			continue
		}
		key := strings.TrimPrefix(k, "s_")
		switch r.FormValue("t_" + key) {
		case "bool":
			body[key] = v[0] == "1" || v[0] == "true" || v[0] == "on"
		default:
			body[key] = v[0]
		}
	}
	for k, v := range r.Form { // unchecked checkboxes are absent: send false for declared bools
		if strings.HasPrefix(k, "t_") && len(v) > 0 && v[0] == "bool" {
			if _, ok := body[strings.TrimPrefix(k, "t_")]; !ok && !same(strings.TrimPrefix(k, "t_")) {
				body[strings.TrimPrefix(k, "t_")] = false
			}
		}
	}
	if len(body) == 0 {
		a.flash(w, a.Tr(r, "settings.same"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	// What the settings say right now. A value that is no longer the one the page was opened with was changed by
	// somebody else: overwriting it unseen would undo their work. An app that cannot be read gets the save as it is.
	var rows []SettingDef
	changes := map[string]any{}
	if err := a.call(r.Context(), s, ap, "GET", "/settings", nil, &rows); err == nil {
		var other []string
		where := r.FormValue("group")
		for _, d := range rows {
			v, sent := body[d.Key]
			if !sent {
				continue
			}
			now, want := formText(d.Type, d.Value), formText(d.Type, v)
			if d.Type == "bool" {
				changes[d.Key] = []any{now != "", want != ""}
			} else {
				changes[d.Key] = []any{trim(now, 200), trim(want, 200)}
			}
			if was, ok := r.Form["o_"+d.Key]; ok && now != formText(d.Type, was[0]) && now != want {
				if len(other) == 0 {
					where = groupID(setGroupOf(d.Key)) // the sub-tab with the first of them
				}
				other = append(other, setLabel(l, ap.Slug, d.Key)+": "+trim(setValueText(l, d.Type, d.Value), 200))
			}
		}
		if len(other) > 0 {
			a.settingsAgain(w, r, http.StatusConflict, ap, m, where, fmt.Sprintf(tl(l, "settings.changed"), strings.Join(other, "; ")), body)
			return
		}
	}
	err := a.call(r.Context(), s, ap, "PUT", "/settings", body, nil)
	a.db.AddAudit(r.Context(), &db.Audit{ActorSub: s.Sub, ActorName: s.Username, IP: clientIP(r), App: ap.Slug, Action: "settings.update", Detail: map[string]any{"keys": keysOf(body), "changes": changes, "error": errString(err)}, OK: err == nil})
	if err != nil {
		msg, _ := a.failMessage(r, ap.Name, err)
		a.settingsAgain(w, r, http.StatusBadGateway, ap, m, r.FormValue("group"), msg, body)
		return
	}
	a.flash(w, a.Tr(r, "action.done"))
	http.Redirect(w, r, back, http.StatusFound)
}

// formText is a setting's value as the settings form holds it.
func formText(typ string, v any) string {
	if typ == "bool" {
		if on, _ := template.IsTrue(v); on {
			return "1"
		}
		return ""
	}
	return strings.ReplaceAll(plainText(v), "\r\n", "\n")
}

func keysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// GET /apps/{app}/x/{ext}: an extension's data, rendered generically.
func (a *App) extension(w http.ResponseWriter, r *http.Request) {
	ap, m, ok := a.withSource(w, r)
	if !ok || !a.needModule(w, r, ap, contains(m.Extensions, r.PathValue("ext"))) {
		return
	}
	if !canSeeExt(current(r), r.PathValue("ext")) {
		a.forbidden(w, r)
		return
	}
	ext := r.PathValue("ext")
	q := r.URL.Query().Get("q")
	var data any
	var errMsg string
	if err := a.call(r.Context(), current(r), ap, "GET", "/x/"+extPath(ext)+"?q="+url.QueryEscape(q), nil, &data); err != nil {
		errMsg = failLine(a.langOf(r), ap.Name, err)
	}
	n := extStep
	if v, err := strconv.Atoi(r.URL.Query().Get("n")); err == nil && v >= extStep { // the app already sent every row
		n = min(v, 1_000_000) / extStep * extStep
	}
	tbls := pageTables(tables(a.langOf(r), data), q, n)
	active := ""
	if len(tbls) > 1 { // two or more lists: one sub-tab each (?t=), the first by default
		active = tbls[0].ID()
		for _, t := range tbls {
			if t.ID() == r.URL.Query().Get("t") {
				active = t.ID()
			}
		}
	}
	a.render(w, r, "extension.html", ap.Name+" · "+extLabel(a.langOf(r), ext), map[string]any{"App": ap, "M": m, "Ext": ext, "Data": data, "Tables": tbls, "Active": active, "N": n, "NextN": n + extStep, "Raw": jsonPretty(data), "Err": errMsg, "Q": q,
		"IsAdmin": isAdmin(current(r)), "Dialogs": a.extDialogs(a.langOf(r), ap.Slug, m, ext), "KV": kvRows(a.langOf(r), data)})
}

// POST /apps/{app}/x/{ext}/actions: free-form action with p_* params.
func (a *App) extensionAction(w http.ResponseWriter, r *http.Request) {
	s := current(r)
	ap, m, ok := a.withSource(w, r)
	if !ok || !a.needModule(w, r, ap, contains(m.Extensions, r.PathValue("ext"))) {
		return
	}
	ext := r.PathValue("ext")
	back := "/apps/" + ap.Slug + "/x/" + url.PathEscape(ext)
	if !isAdmin(s) {
		a.flashError(w, a.Tr(r, "err.forbidden"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	_ = r.ParseForm()
	action := r.FormValue("action")
	if acts, until := extActionsOf(ap.Slug, m, ext); !contains(acts, action) || (r.FormValue("p_expires_at") != "" && !until) {
		a.flashError(w, fmt.Sprintf(a.Tr(r, "act.unknown"), ap.Name))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	if needExtAck(action, r.FormValue("ack")) {
		a.flashError(w, a.Tr(r, "err.need_ack"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	if a.refuseNoReason(w, r, back, r.FormValue("reason")) {
		return
	}
	params := map[string]any{}
	for k, v := range r.Form {
		if strings.HasPrefix(k, "p_") && len(v) > 0 && v[0] != "" {
			params[strings.TrimPrefix(k, "p_")] = v[0]
		}
	}
	reason := strings.TrimSpace(r.FormValue("reason"))
	// An optional sub-path picks a nested resource: NoteHop releases a slug hold at /x/names/holds/{slug}/actions.
	// The Release dialog asks for the name only and builds the path here.
	sub := strings.Trim(r.FormValue("path"), "/")
	if sub == "" && ext == "names" && action == "release" && str(params["slug"]) != "" {
		sub = "holds/" + str(params["slug"])
		delete(params, "slug")
	}
	if !safeSubPath(sub) {
		a.flashError(w, a.Tr(r, "action.failed"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	path := "/x/" + extPath(ext) + "/actions"
	if sub != "" {
		path = "/x/" + extPath(ext) + "/" + sub + "/actions"
	}
	err := a.call(r.Context(), s, ap, "POST", path, map[string]any{"action": action, "reason": reason, "params": params}, nil)
	a.db.AddAudit(r.Context(), &db.Audit{ActorSub: s.Sub, ActorName: s.Username, IP: clientIP(r), App: ap.Slug, Action: ext + "." + action, Target: sub + str(params["ip"]) + str(params["domain"]) + str(params["slug"]) + str(params["id"]),
		Detail: map[string]any{"reason": reason, "params": params, "error": errString(err)}, OK: err == nil})
	if err != nil {
		a.flashFail(w, r, ap.Name, err, back)
	} else {
		a.flash(w, a.Tr(r, "action.done"))
	}
	http.Redirect(w, r, back, http.StatusFound)
}

// safeSubPath allows "holds/some-slug" style segments only.
func safeSubPath(p string) bool {
	if p == "" {
		return true
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
		for _, c := range seg {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
				return false
			}
		}
	}
	return true
}

// table is a generic rendering of a list of objects.
type table struct {
	Name  string
	Cols  []string
	Rows  [][]string
	Total int // rows before the page was cut; 0 when nothing was cut
}

// ID is the list's name in the address and in element ids (?t=bans).
func (t table) ID() string { return groupID(t.Name) }

// tables turns {name: [ {..}, .. ], ...} or [ {..} ] into renderable tables.
func tables(l string, data any) []table {
	var out []table
	add := func(name string, list []any) {
		if len(list) == 0 {
			return
		}
		var cols []string
		seen := map[string]bool{}
		for _, it := range list {
			if m, ok := it.(map[string]any); ok {
				for k := range m {
					if k == "id" { // an internal number; the address, domain or name says which row it is
						continue
					}
					if !seen[k] {
						seen[k] = true
						cols = append(cols, k)
					}
				}
			}
		}
		sortStrings(cols)
		t := table{Name: name, Cols: cols}
		if len(cols) == 0 { // a list of scalars (the digest's spiking domains): one column
			t.Cols = []string{name}
		}
		for _, it := range list {
			var r []string
			if m, ok := it.(map[string]any); ok {
				for _, c := range cols {
					r = append(r, fieldValue(l, c, m[c]))
				}
			} else {
				r = append(r, fieldValue(l, name, it))
			}
			t.Rows = append(t.Rows, r)
		}
		out = append(out, t)
	}

	switch v := data.(type) {
	case []any:
		add("", v)
	case map[string]any:
		keys := keysOfAny(v)
		sortStrings(keys)
		for _, k := range keys {
			if list, ok := v[k].([]any); ok {
				add(k, list)
			}
		}
	}
	return out
}

func cell(l string, v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		if isoTime(x) { // a date people read
			return parseWhen(x).UTC().Format("2006-01-02 15:04") + " UTC"
		}
		return x
	case float64:
		if x == float64(int64(x)) {
			return humanIntL(l, int64(x))
		}
		return plainText(x)
	case bool:
		if x {
			return "✓"
		}
		return ""
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}

func keysOfAny(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// extStep is how many rows of a list an extension page shows at first and adds per "Show more".
const extStep = 25

// pageTables keeps the rows that contain q (when given) and cuts every list to n rows,
// remembering the full count so the page can say "Showing 25 of 189".
func pageTables(in []table, q string, n int) []table {
	q = strings.ToLower(strings.TrimSpace(q))
	for i := range in {
		rows := in[i].Rows
		if q != "" {
			var keep [][]string
			for _, r := range rows {
				if strings.Contains(strings.ToLower(strings.Join(r, " ")), q) {
					keep = append(keep, r)
				}
			}
			rows = keep
		}
		if len(rows) > n {
			in[i].Total = len(rows)
			rows = rows[:n]
		}
		in[i].Rows = rows
	}
	return in
}
