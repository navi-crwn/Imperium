package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/navi-crwn/imperium/internal/db"
)

// ---- home ----

type stats struct {
	KPI    map[string]int64    `json:"kpi"`
	Totals map[string]int64    `json:"totals"`
	Series map[string][][2]any `json:"series"` // [["2026-10-20", 3], …]
}

func (a *App) home(w http.ResponseWriter, r *http.Request) {
	s := current(r)
	apps, _ := a.db.Apps(r.Context())
	if len(apps) == 0 {
		_ = a.syncApps(r.Context(), s)
		apps, _ = a.db.Apps(r.Context())
	}
	// The health cards, HOP ID's numbers, the open reports and the feedback count are asked at the same time, so a
	// hung app or hub costs Today the page's one time limit and not the sum of every timeout.
	ctx := r.Context()
	var wg sync.WaitGroup
	run := func(f func()) { wg.Add(1); go func() { defer wg.Done(); f() }() }
	var health []Health
	run(func() {
		if globalRole(s) {
			health = a.probeAll(ctx, s, apps)
		} else { // admin:<app>: the cards of the apps it may open
			health = a.probeApps(ctx, s, visibleApps(s, apps))
		}
	})
	// HOP ID's own numbers (accounts, sign-ups, reports across the hub) are for the hub-wide roles. admin:<app>
	// gets the cards of its apps, whose dashboards carry that app's numbers; HOP ID is not even asked.
	hubWide := globalRole(s)
	var st stats
	var statsErr string
	if hubWide {
		run(func() {
			if _, err := a.callHop(ctx, s, "GET", "/stats", nil, &st); err != nil {
				statsErr = failLine(a.langOf(r), "HOP ID", err)
			}
		})
	}
	var reps []queueRow
	var silent, cut []string
	run(func() { _, reps, silent, cut = a.openReports(r, "") })
	var fb int
	run(func() { fb = a.feedbackBadge(r) })
	wg.Wait()
	kpiOrder := []string{"users", "users_new_7d", "users_suspended"}
	attention := map[string]int64{}
	for _, k := range []string{"open_reports", "open_flags", "users_suspended"} {
		if v := st.KPI[k]; v > 0 {
			attention[k] = v
		}
	}
	l := a.langOf(r)
	probs := a.newErrors(r)
	ok := 0
	for _, h := range health {
		if h.OK && !h.Stuck {
			ok++
		}
	}
	todos := needsAttention(l, len(reps), fb, probs, health)
	if len(cut) > 0 { // open reports come first
		todos[0].Plus = true
	}
	a.render(w, r, "home.html", a.Tr(r, "nav.home"), map[string]any{
		"ReportsErr": missingLine(l, silent),
		"Greeting":   greeting(l, s.Username, time.Now()), "Todo": todos, "AppsOK": ok,
		"Health": health, "Stats": st, "StatsErr": statsErr, "KPIOrder": kpiOrder, "Attention": attention,
		"Series": a.seriesViews(a.langOf(r), st.Series), "NewErrors": probs, "HubWide": hubWide,
	})
}

type point struct {
	Label string
	N     int64
	Pct   int // bar height, 0..100
}

func series(raw [][2]any) []point {
	var out []point
	var max int64
	for _, p := range raw {
		var n int64
		switch v := p[1].(type) {
		case float64:
			n = int64(v)
		case string:
			n, _ = strconv.ParseInt(v, 10, 64)
		}
		if n > max {
			max = n
		}
		out = append(out, point{Label: str(p[0]), N: n})
	}
	for i := range out {
		if max > 0 {
			out[i].Pct = int((out[i].N*100/max + 2) / 5 * 5) // bar heights are CSS classes h0…h100 in steps of five
		}
		if len(out[i].Label) >= 10 {
			out[i].Label = out[i].Label[5:10]
		}
	}
	return out
}

// ---- search ----

type hit struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Label string `json:"label"`
	Sub   string `json:"sub"`
	URL   string `json:"url"`
}

// hitIdentity splits the label HOP ID gives a person, "@username name <email>", into username and email.
func hitIdentity(label string) (username, email string) {
	username, _, _ = strings.Cut(strings.TrimPrefix(label, "@"), " ")
	if i, j := strings.LastIndex(label, "<"), strings.LastIndex(label, ">"); i >= 0 && j > i {
		email = label[i+1 : j]
	}
	return username, email
}

// ---- users ----

type userRow struct {
	Sub         string   `json:"sub"`
	Username    string   `json:"username"`
	Name        string   `json:"name"`
	Email       string   `json:"email"`
	Status      string   `json:"status"`
	Roles       []string `json:"roles"`
	Verified    bool     `json:"verified"`
	CreatedAt   string   `json:"created_at"`
	LastLoginAt string   `json:"last_login_at"`
	Links       int64    `json:"links"`
	BioPages    int64    `json:"bio_pages"`
}

func (a *App) users(w http.ResponseWriter, r *http.Request) {
	if !a.requireGlobal(w, r) {
		return
	}
	q := r.URL.Query()
	path := "/users?" + url.Values{"q": {q.Get("q")}, "status": {q.Get("status")}, "role": {q.Get("role")}, "cursor": {q.Get("cursor")}, "limit": {"25"}}.Encode()
	var rows []userRow
	var errMsg, next string
	env, err := a.callHop(r.Context(), current(r), "GET", path, nil, &rows)
	if err != nil {
		errMsg = failLine(a.langOf(r), "HOP ID", err)
	} else if env.Page != nil {
		next = env.Page.Next
	}
	if err == nil && len(rows) == 0 && q.Get("role") == "owner" && q.Get("cursor") == "" {
		rows, next = a.ownersByScan(r, q), "" // Older HOP ID finds no owner under role=owner
	}
	for i := range rows {
		if alias := a.cfg.Alias(rows[i].Username, rows[i].Email); alias != "" {
			rows[i].Username, rows[i].Name, rows[i].Email = alias, alias, "" // the username is as telling as the name
		}
	}
	apps, _ := a.db.Apps(r.Context())
	a.render(w, r, "list.html", a.Tr(r, "users.title"), map[string]any{"P": a.usersPage(r, rows, errMsg, next, apps)})
}

// ownersByScan finds the owners when HOP ID's role=owner filter answered nothing. HOP ID adds "owner" on the fly to
// the account named by SUPERADMIN_EMAIL and has no roles row for it, so its filter misses that account,
// while the unfiltered list shows the role. The first pages of the unfiltered list (same search and status) are
// read and the owners kept; owners are few, so this stays cheap.
func (a *App) ownersByScan(r *http.Request, q url.Values) []userRow {
	var out []userRow
	cursor := ""
	for page := 0; page < 5; page++ {
		var rows []userRow
		path := "/users?" + url.Values{"q": {q.Get("q")}, "status": {q.Get("status")}, "cursor": {cursor}, "limit": {"100"}}.Encode()
		env, err := a.callHop(r.Context(), current(r), "GET", path, nil, &rows)
		if err != nil {
			break
		}
		for _, u := range rows {
			if contains(u.Roles, "owner") {
				out = append(out, u)
			}
		}
		if env.Page == nil || env.Page.Next == "" || env.Page.Next == cursor {
			break
		}
		cursor = env.Page.Next
	}
	return out
}

// roleOptions are the roles a form offers: the hub-wide ones, admin:<app> for every registered app (HOP ID
// accepts both, see its set_roles action), and any role the person already holds that is neither, so saving
// the form never drops a role it does not know.
func roleOptions(apps []db.App, held []string) []string {
	out := []string{"owner", "admin", "moderator", "support"}
	for _, ap := range apps {
		if ap.Slug != "" && !contains(out, "admin:"+ap.Slug) {
			out = append(out, "admin:"+ap.Slug)
		}
	}
	for _, role := range held {
		if role != "" && !contains(out, role) {
			out = append(out, role)
		}
	}
	return out
}

// user360 mirrors HOP ID's /api/hop/users/{id} answer; unknown fields stay as raw JSON for the debug panel.
type user360 struct {
	Profile   map[string]any   `json:"profile"`
	Counts    map[string]int64 `json:"counts"`
	Sessions  map[string]any   `json:"sessions"`
	Logins    []map[string]any `json:"logins"`
	Activity  []map[string]any `json:"activity"`
	Roles     []string         `json:"roles"`
	Notes     []map[string]any `json:"notes"`
	Tokens    []map[string]any `json:"tokens"`
	APILimits struct {
		MaxKeys int64 `json:"max_keys"`
	} `json:"api_limits"` // an older HOP ID has no limit and sends nothing
	RecentLinks []map[string]any `json:"recent_links"`
}

// ownerOnly says whether HOP ID keeps this action for the owner: suspending, activating or deleting somebody who holds
// a role. The button is then left out for an admin; it could only fail.
func ownerOnly(s *db.Session, roles []string, action string) bool {
	return len(roles) > 0 && !isOwner(s) && contains([]string{"suspend", "activate", "delete"}, action)
}

// apiKeys sorts the account's API keys into the person's own and the ones an app made for itself (BioHop's key for
// LinkHop). An older HOP ID does not say which is which: split is then false and own holds them all.
func (u user360) apiKeys() (own, service []map[string]any, split bool) {
	for _, t := range u.Tokens {
		v, told := t["service"]
		split = split || told
		if str(v) != "" {
			service = append(service, t)
		} else {
			own = append(own, t)
		}
	}
	return own, service, split
}

// activeKeys counts the keys that have not expired: only those count towards the limit.
func activeKeys(list []map[string]any) int64 {
	var n int64
	for _, t := range list {
		if end := parseWhen(str(t["expires_at"])); end.IsZero() || end.After(time.Now()) {
			n++
		}
	}
	return n
}

// keyCount is "2", or "2 of 10" when HOP ID says how many an account may have.
func (u user360) keyCount(l string, own []map[string]any) string {
	n := activeKeys(own)
	if u.APILimits.MaxKeys > 0 {
		return fmt.Sprintf(tl(l, "keys.of"), humanIntL(l, n), humanIntL(l, u.APILimits.MaxKeys))
	}
	return humanIntL(l, n)
}

func (u user360) protected() bool {
	if owner, _ := u.Profile["owner"].(bool); owner {
		return true
	}
	for _, role := range u.Roles {
		if role == "owner" {
			return true
		}
	}
	if roles, ok := u.Profile["roles"].([]any); ok {
		for _, role := range roles {
			if role == "owner" {
				return true
			}
		}
	}
	return false
}

func (a *App) user(w http.ResponseWriter, r *http.Request) {
	if !a.requireGlobal(w, r) {
		return
	}
	id := r.PathValue("id")
	var u user360
	var raw json.RawMessage
	tab := r.URL.Query().Get("tab")
	if !contains([]string{"profile", "content", "sessions", "activity"}, tab) {
		tab = "profile"
	}
	// The Content tab also shows each app's own view of the person. The apps are asked while HOP ID is, so a slow
	// HOP ID does not use up their time. An app that has no account for this HOP id answers not_found; any other
	// error is shown as such, so a broken app never reads as "not linked".
	summaries := map[string]*appSummary{"pixelhop": {}, "notehop": {}, "filehop": {}, "payhop": {}}
	var wg sync.WaitGroup
	if tab == "content" {
		for slug, sum := range summaries {
			ap, err := a.db.App(r.Context(), slug)
			if err != nil || ap == nil || ap.Secret == "" {
				continue
			}
			wg.Add(1)
			go func(ap *db.App, sum *appSummary) {
				defer wg.Done()
				var resp map[string]any
				err := a.call(r.Context(), current(r), ap, "GET", "/users/"+url.PathEscape(id), nil, &resp)
				switch {
				case err == nil && len(resp) > 0:
					sum.User = resp
				case err != nil && err.Error() != "not_found":
					sum.Err = failLine(a.langOf(r), ap.Name, err)
				}
			}(ap, sum)
		}
	}
	env, err := a.callHop(r.Context(), current(r), "GET", "/users/"+url.PathEscape(id), nil, &u)
	if err != nil {
		a.failApp(w, r, a.Tr(r, "users.title"), "HOP ID", err, "/users")
		return
	}
	raw = env.Data
	for _, n := range u.Notes {
		n["author"], n["text"] = a.cfg.Who(str(n["author"])), a.cfg.Hide(str(n["text"]))
	}
	if alias := a.cfg.Alias(str(u.Profile["username"]), str(u.Profile["email"])); alias != "" {
		u.Profile["username"], u.Profile["name"], u.Profile["email"] = alias, alias, ""
		for _, row := range u.Activity { // the hub writes the name in some of these lines
			row["description"] = a.cfg.Hide(str(row["description"]))
		}
		raw = nil
	}

	wg.Wait()

	apps, _ := a.db.Apps(r.Context())
	in := userDetailIn{ID: id, Raw: a.cfg.Hide(string(raw)), Tab: tab, U: u, Protected: u.protected(), Admin: isAdmin(current(r)), Owner: isOwner(current(r)), Note: canNote(current(r)), Options: roleOptions(apps, u.Roles),
		Pixel: summaries["pixelhop"].User, PixelErr: summaries["pixelhop"].Err, NoteU: summaries["notehop"].User, NoteErr: summaries["notehop"].Err,
		File: summaries["filehop"].User, FileErr: summaries["filehop"].Err, Pay: summaries["payhop"].User, PayErr: summaries["payhop"].Err}
	a.render(w, r, "detail.html", "@"+str(u.Profile["username"]), map[string]any{"P": a.userDetailPage(r, in)})
}

// canNote says whether the session may add a note to a hub user: every
// hub-wide role except the read-only support role.
func canNote(s *db.Session) bool { return isAdmin(s) || contains(s.Roles, "moderator") }

// sameAccount compares two HOP ids the way HOP ID reads them: as numbers, so "026" and "26" are one account.
// An id that is not all digits is compared as it is.
func sameAccount(a, b string) bool {
	norm := func(s string) string {
		s = strings.TrimSpace(s)
		if s == "" || strings.Trim(s, "0123456789") != "" {
			return s
		}
		if t := strings.TrimLeft(s, "0"); t != "" {
			return t
		}
		return "0"
	}
	return a != "" && b != "" && norm(a) == norm(b)
}

func str(v any) string { s, _ := v.(string); return s }

// userAction forwards an action to HOP ID and records it locally too.
func (a *App) userAction(w http.ResponseWriter, r *http.Request) {
	s := current(r)
	if !globalRole(s) {
		a.flashError(w, a.Tr(r, "err.forbidden"))
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	id := r.PathValue("id")
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", 400)
		return
	}
	action := r.FormValue("action")
	reason := strings.TrimSpace(r.FormValue("reason"))
	params := map[string]any{}
	if needAck(action, r.FormValue("ack")) {
		a.flashError(w, a.Tr(r, "err.need_ack"))
		http.Redirect(w, r, "/users/"+url.PathEscape(id), http.StatusFound)
		return
	}
	switch action {
	case "suspend", "activate", "revoke_sessions", "revoke_tokens", "delete":
		if !isAdmin(s) {
			a.flashError(w, a.Tr(r, "err.forbidden"))
			http.Redirect(w, r, "/users/"+url.PathEscape(id), http.StatusFound)
			return
		}
	case "set_roles":
		// HOP ID's own page lets only an owner change roles; the admin API would let any admin, so the check is here.
		if !isOwner(s) {
			a.flashError(w, a.Tr(r, "err.owner_only"))
			http.Redirect(w, r, "/users/"+url.PathEscape(id), http.StatusFound)
			return
		}
	case "note":
		// support is read-only (docs/01-FITUR.md); a note is a write.
		if !canNote(s) {
			a.flashError(w, a.Tr(r, "err.forbidden"))
			http.Redirect(w, r, "/users/"+url.PathEscape(id), http.StatusFound)
			return
		}
	default:
		http.Error(w, "unknown action", 400)
		return
	}
	switch action {
	case "suspend", "activate", "revoke_sessions", "revoke_tokens", "delete", "set_roles":
		if a.refuseNoReason(w, r, "/users/"+url.PathEscape(id), reason) {
			return
		}
	}
	switch action {
	case "note":
		params["text"] = strings.TrimSpace(r.FormValue("text"))
	case "set_roles":
		// HOP ID's page never gives ownership (SUPERADMIN_EMAIL does); its API would, so refuse it here.
		if contains(r.Form["roles"], "owner") {
			a.flashError(w, a.Tr(r, "err.owner_grant"))
			http.Redirect(w, r, "/users/"+url.PathEscape(id), http.StatusFound)
			return
		}
		// Nothing ticked takes the last role away. That must go out as an empty list: HOP ID refuses null.
		params["roles"] = append([]string{}, r.Form["roles"]...)
	case "delete":
		params["confirm"] = strings.TrimSpace(r.FormValue("confirm"))
	}
	body := map[string]any{"action": action, "reason": reason, "params": params}
	var target user360
	if _, err := a.callHop(r.Context(), s, "GET", "/users/"+url.PathEscape(id), nil, &target); err != nil {
		a.flashNotSent(w, r, "HOP ID", err)
		http.Redirect(w, r, "/users/"+url.PathEscape(id), http.StatusFound)
		return
	}
	if target.protected() {
		a.flashError(w, a.Tr(r, "err.owner_account"))
		http.Redirect(w, r, "/users/"+url.PathEscape(id), http.StatusFound)
		return
	}
	if ownerOnly(s, target.Roles, action) {
		a.flashError(w, a.Tr(r, "err.role_owner"))
		http.Redirect(w, r, "/users/"+url.PathEscape(id), http.StatusFound)
		return
	}
	// The delete dialog asks to type "@username": the browser's pattern= is only a hint, so it is checked here too.
	name := str(target.Profile["username"])
	alias := a.cfg.Alias(name, str(target.Profile["email"]))
	if action == "delete" && params["confirm"] != "@"+name && (alias == "" || params["confirm"] != "@"+alias) {
		a.flashError(w, a.Tr(r, "err.confirm_typed"))
		http.Redirect(w, r, "/users/"+url.PathEscape(id), http.StatusFound)
		return
	}
	// HOP ID's own page refuses to suspend or delete the account you are signed in with.
	if (action == "suspend" || action == "delete") && sameAccount(id, s.Sub) {
		a.flashError(w, a.Tr(r, "err.self"))
		http.Redirect(w, r, "/users/"+url.PathEscape(id), http.StatusFound)
		return
	}
	if action == "delete" { // the page shows the alias; HOP ID wants the real name, which the log here does not get
		body["params"] = map[string]any{"confirm": "@" + name}
		if alias != "" {
			params["confirm"] = "@" + alias
		}
	}
	_, err := a.callHop(r.Context(), s, "POST", "/users/"+url.PathEscape(id)+"/actions", body, nil)
	a.db.AddAudit(r.Context(), &db.Audit{ActorSub: s.Sub, ActorName: s.Username, IP: clientIP(r), App: "hub", Action: "user." + action, Target: id,
		Detail: map[string]any{"reason": reason, "params": params, "error": errString(err)}, OK: err == nil})
	if err == nil && action == "suspend" {
		a.revokeTokensAfterSuspend(r, s, id, reason, false) // HOP ID already did it; a refusal here is not a failure of the suspension
	}
	if err != nil {
		a.flashFail(w, r, "HOP ID", err, "/users/"+url.PathEscape(id)+map[string]string{"revoke_sessions": "?tab=sessions", "revoke_tokens": "?tab=sessions", "note": "?tab=activity"}[action])
	} else {
		a.flash(w, a.Tr(r, "action.done"))
		if !a.undoDone(w, r) && (action == "suspend" || action == "activate") {
			a.offerUndo(w, r, r.URL.Path, action, reverseAction(action), reason, nil)
		}
	}
	if action == "delete" && err == nil {
		http.Redirect(w, r, "/users", http.StatusFound)
		return
	}
	http.Redirect(w, r, returnTo(r, "/users/"+url.PathEscape(id)), http.StatusFound)
}

// revokeTokensAfterSuspend takes the API keys of an account that was just suspended. HOP ID does this itself since
// its admin API suspends in one step; the extra call is for an older HOP ID, where the keys would keep working. It is
// its own audited action, so the trail shows both steps.
func (a *App) revokeTokensAfterSuspend(r *http.Request, s *db.Session, id, reason string, bulk bool) {
	_, err := a.callHop(r.Context(), s, "POST", "/users/"+url.PathEscape(id)+"/actions", map[string]any{"action": "revoke_tokens", "reason": reason, "params": map[string]any{}}, nil)
	detail := map[string]any{"reason": reason, "with": "suspend", "error": errString(err)}
	if bulk {
		detail["bulk"] = true
	}
	a.db.AddAudit(r.Context(), &db.Audit{ActorSub: s.Sub, ActorName: s.Username, IP: clientIP(r), App: "hub", Action: "user.revoke_tokens", Target: id, Detail: detail, OK: err == nil})
}

// userBulkActions are the account actions offered for many users at once. Delete
// (typed confirmation per account), roles and notes stay on the user page.
var userBulkActions = []string{"suspend", "activate", "revoke_sessions", "revoke_tokens"}

// POST /users/actions: one account action over many HOP ID users (admins only).
// Superadmin accounts and the operator's own account are skipped, never sent.
func (a *App) usersBulkAction(w http.ResponseWriter, r *http.Request) {
	s := current(r)
	_ = r.ParseForm()
	back := "/users?" + url.Values{"q": {r.FormValue("q")}, "status": {r.FormValue("status")}, "role": {r.FormValue("role")}}.Encode()
	action := strings.TrimSpace(r.FormValue("action"))
	// A form whose action is still on the empty "choose" option must say so, not report
	// a missing role: the default used to be Suspend, so an empty submit suspended people.
	if action == "" {
		a.flashError(w, a.Tr(r, "bulk.no_action"))
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	if !isAdmin(s) || !contains(userBulkActions, action) {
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
	// Rows are counted before the confirmation is judged: with nothing selected the
	// message must be "No rows selected.", not "this changes many rows".
	if r.FormValue("confirm") != "yes" && (confirmAction(action) || action == "revoke_sessions" || action == "revoke_tokens") {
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
		audit := func(err error, detail map[string]any) {
			detail["reason"], detail["bulk"], detail["error"] = reason, true, errString(err)
			a.db.AddAudit(r.Context(), &db.Audit{ActorSub: s.Sub, ActorName: s.Username, IP: clientIP(r), App: "hub", Action: "user." + action, Target: id,
				Detail: detail, OK: err == nil && detail["skipped"] == nil})
		}
		if sameAccount(id, s.Sub) {
			run.skipped++
			audit(nil, map[string]any{"skipped": "self"})
			continue
		}
		var target user360
		if _, err := a.callHop(r.Context(), s, "GET", "/users/"+url.PathEscape(id), nil, &target); err != nil {
			run.notSent(err)
			audit(err, map[string]any{"not_sent": true})
			continue
		}
		if target.protected() {
			run.skipped++
			audit(nil, map[string]any{"skipped": "protected"})
			continue
		}
		if ownerOnly(s, target.Roles, action) {
			run.skipped++
			audit(nil, map[string]any{"skipped": "role"})
			continue
		}
		_, err := a.callHop(r.Context(), s, "POST", "/users/"+url.PathEscape(id)+"/actions", map[string]any{"action": action, "reason": reason, "params": map[string]any{}}, nil)
		audit(err, map[string]any{})
		if err == nil && action == "suspend" {
			a.revokeTokensAfterSuspend(r, s, id, reason, true)
		}
		run.sent(err)
	}
	a.bulkSummary(w, r, run, "hub", "user."+action, back)
	http.Redirect(w, r, back, http.StatusFound)
}

// errString is an error as the activity log keeps it. An action that got no answer is marked, because the log must not
// call it a failure when it may have been carried out.
func errString(err error) string {
	switch {
	case err == nil:
		return ""
	case mayHaveRun(err):
		return unsurePrefix + err.Error()
	}
	return err.Error()
}

const unsurePrefix = "no_answer: "

// auditUnsure says whether a line of the activity log is about an action without an answer.
func auditUnsure(e db.Audit) bool {
	return !e.OK && e.Detail["not_sent"] == nil && strings.HasPrefix(str(e.Detail["error"]), unsurePrefix)
}

// ---- apps ----

// appRow is one app on the Apps page: its links come from its own manifest, so an app without content, reports
// or settings (FileHop, PayHop) is not offered pages it does not have.
type appRow struct {
	App     db.App
	Health  Health
	Links   []navItem
	Admin   bool // reachable through the admin API
	Account bool // HOP ID itself, the account server
}

func (a *App) apps(w http.ResponseWriter, r *http.Request) {
	s := current(r)
	apps, _ := a.db.Apps(r.Context())
	apps = visibleApps(s, apps)
	health := a.healthSnapshot()
	var rows []appRow
	if canSee(s, "hub") {
		hub, _ := a.source(r.Context(), "hub")
		rows = append(rows, appRow{App: *hub, Health: health["hub"], Admin: true, Account: true})
	}
	for _, ap := range apps {
		if ap.Slug == "hub" || ap.Slug == "imperium" {
			continue
		}
		rows = append(rows, appRow{App: ap, Health: health[ap.Slug], Admin: ap.Can("admin_api") && ap.Secret != ""})
	}
	// The manifests are fetched side by side (cached for ten minutes); an app that gives none keeps the links it had.
	silent := make([]string, len(rows))
	var wg sync.WaitGroup
	for i := range rows {
		if !rows[i].Admin {
			continue
		}
		wg.Add(1)
		go func(row *appRow) {
			defer wg.Done()
			m, err := a.manifest(r.Context(), s, &row.App, false)
			if err != nil {
				m = a.lastManifest(row.App.Slug)
				silent[i] = row.App.Name
			}
			row.Links = a.appItems(r, row.App.Slug, m, "", "")
		}(&rows[i])
	}
	wg.Wait()
	a.render(w, r, "apps.html", a.Tr(r, "apps.title"), map[string]any{"Rows": rows, "Err": missingLine(a.langOf(r), nonEmpty(silent...)), "CanSync": isAdmin(s)})
}

func (a *App) appsSync(w http.ResponseWriter, r *http.Request) {
	s := current(r)
	if !isAdmin(s) {
		a.flashError(w, a.Tr(r, "err.forbidden"))
		http.Redirect(w, r, "/apps", http.StatusFound)
		return
	}
	err := a.syncApps(r.Context(), s)
	if err != nil {
		a.flashError(w, failLine(a.langOf(r), "HOP ID", err))
	} else {
		a.flash(w, a.Tr(r, "apps.synced"))
	}
	a.db.AddAudit(r.Context(), &db.Audit{ActorSub: s.Sub, ActorName: s.Username, IP: clientIP(r), Action: "apps.sync", Detail: map[string]any{"error": errString(err)}, OK: err == nil})
	http.Redirect(w, r, "/apps", http.StatusFound)
}

// ---- audit ----

// auditStep is how many lines one page of an activity log has; the page shows one log at a time
// (?tab=imperium|hop) instead of two hundred-row tables under each other.
const auditStep = 25

func (a *App) audit(w http.ResponseWriter, r *http.Request) {
	if !a.requireGlobal(w, r) {
		return
	}
	s, l, in := current(r), a.langOf(r), r.URL.Query()
	tab := in.Get("tab")
	if tab != "hop" {
		tab = "imperium"
	}
	find := strings.TrimSpace(in.Get("q"))
	q := url.Values{"tab": {tab}, "cursor": {in.Get("cursor")}, "prev": in["prev"]}
	if find != "" {
		q.Set("q", find)
	}
	p := listPage{Path: "/audit"}
	var local []db.Audit
	var remote []map[string]any
	var next string
	switch {
	case tab == "imperium":
		before, _ := strconv.ParseInt(in.Get("cursor"), 10, 64)
		dq := db.AuditQuery{Before: before, Limit: auditStep + 1, Text: find, HideIP: !seesAddresses(s)}
		if find != "" {
			dq.Actions = a.actionsNamed(r.Context(), l, find)
		}
		var err error
		if local, err = a.db.AuditSearch(r.Context(), dq); err != nil {
			log.Printf("audit: %v", err)
			p.Err = tl(l, "audit.err")
		}
		if len(local) > auditStep {
			local = local[:auditStep]
			next = strconv.FormatInt(local[auditStep-1].ID, 10)
		}
		for i := range local {
			local[i] = a.cfg.HideIn(auditFor(s, local[i]))
		}
	case isAddress(find) && !seesAddresses(s): // an answer would say that this address is in the log
	default:
		// HOP ID finds lines by the exact id of what the action was done to.
		hub := url.Values{"limit": {strconv.Itoa(auditStep)}, "cursor": {in.Get("cursor")}, "target": {find}}
		env, err := a.callHop(r.Context(), s, "GET", "/audit?"+hub.Encode(), nil, &remote)
		if err != nil {
			p.Err = failLine(l, "HOP ID", err)
		} else if env.Page != nil {
			next = env.Page.Next
		}
		for _, row := range remote {
			row["actor"], row["reason"] = a.cfg.Who(str(row["actor"])), a.cfg.Hide(str(row["reason"]))
			if !seesAddresses(s) {
				row["reason"] = maskAddresses(str(row["reason"]))
			}
		}
	}
	p.PageNo = pageNumber(q)
	if q.Get("cursor") != "" {
		p.First = pageURL("/audit", q, "cursor", "prev")
		p.Prev = prevURL("/audit", q)
	}
	if next != "" {
		p.Next = cursorURL("/audit", q, next)
	}
	a.render(w, r, "audit.html", a.Tr(r, "audit.title"), map[string]any{"Local": local, "Remote": remote, "P": p, "Tab": tab, "Q": find})
}

// actionsNamed are the logged actions whose sentence in the reader's language holds what they typed: the log keeps
// "user.suspend", the page says it in words.
func (a *App) actionsNamed(ctx context.Context, l, find string) []string {
	all, _ := a.db.AuditActions(ctx)
	find = strings.ToLower(find)
	return slices.DeleteFunc(all, func(act string) bool {
		return !strings.Contains(strings.ToLower(auditText(l, db.Audit{Action: act})), find)
	})
}

// appSummary is one app's answer for the User 360 page.
type appSummary struct {
	User map[string]any
	Err  string
}
