package app

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/navi-crwn/imperium/internal/db"
)

// Accounts inside an app. HOP ID's own actions (Suspend, Sign out everywhere, Delete) cover a person everywhere; an
// app can do more to the account it keeps: PixelHop sets a storage limit, sends a warning, locks; NoteHop resets a
// vault. The menu on a person's page (Content tab) and on /apps/{app}/people/{id} offers what the app's manifest
// lists under actions.user, what the account's state allows and what the reader's role may do; the POST handler asks
// the app and HOP ID again and checks the same three things.

// accountActionOrder is every account action Imperium knows, in the order of the menu: the ones that cannot be undone
// come last. "export" is left out on purpose: PixelHop up to 3.15.0 lists it and answers "not implemented".
var accountActionOrder = []string{"warn", "set_quota", "set_role", "revoke_sessions", "revoke_keys", "lock", "suspend", "activate", "delete_notes", "reset_vault", "purge"}

// appAccount is one account as an app reports it.
type appAccount struct {
	App db.App
	M   *Manifest
	ID  string         // what the app's address takes: the HOP id, or "local:<n>" for an account that lives only there
	U   map[string]any // the app's own answer, with the alias of the config applied
	Hub *user360       // the person at HOP ID; nil when the account is not linked or HOP ID did not confirm it
}

func (x appAccount) sub() string { return str(x.U["sub"]) }

// linked says whether the account belongs to a HOP ID. The rest signed up in the app itself.
func (x appAccount) linked() bool { return x.sub() != "" }

func (x appAccount) num(k string) int64 {
	n, _ := x.U[k].(float64)
	return int64(n)
}

// lacks says that the app counted k and found none; an app that does not send the number is not guessed.
func (x appAccount) lacks(k string) bool {
	_, ok := x.U[k].(float64)
	return ok && x.num(k) == 0
}

// label is the name an admin sees and types: "@rani", else the plain name, else the id.
func (x appAccount) label() string {
	if u := str(x.U["username"]); u != "" {
		return "@" + u
	}
	if n := x.name(); n != "" {
		return n
	}
	return x.ID
}

// name is the display name; PixelHop sends it as name, NoteHop as display_name.
func (x appAccount) name() string {
	if n := strings.TrimSpace(str(x.U["display_name"])); n != "" {
		return n
	}
	return strings.TrimSpace(str(x.U["name"]))
}

// status is what the app itself decided about the account. A newer PixelHop tells its own decision apart from HOP
// ID's (status_here, status_hub); an older one has a single status that either side may have set.
func (x appAccount) status() string {
	for _, k := range []string{"status_here", "status"} {
		if s := str(x.U[k]); s != "" {
			return s
		}
	}
	return "active"
}

// hubDecided: the account is off because HOP ID suspended the person, so the app has nothing of its own to lift.
func (x appAccount) hubDecided() bool {
	return str(x.U["status_here"]) == "" && x.Hub != nil && str(x.Hub.Profile["status"]) == "suspended"
}

// encrypted counts the notes only the owner's vault key can open.
func (x appAccount) encrypted() int64 { return max(0, x.num("notes")-x.num("notes_public")) }

// fits says whether an action changes anything on this account as it is now.
func (x appAccount) fits(action string) bool {
	switch action {
	case "suspend":
		return x.status() != "suspended"
	case "lock": // also on a suspended account: its pictures come back, the person still can't get in
		return x.status() != "locked" && !x.hubDecided()
	case "activate":
		return x.status() != "active" && !x.hubDecided()
	case "revoke_keys":
		return !x.lacks("api_keys")
	case "delete_notes":
		return !x.lacks("notes")
	case "reset_vault": // the vault of a password account comes from its password; there is nothing to reset
		return x.linked() && x.U["vault_set"] == true
	case "set_role": // HOP ID sends the role of a linked account
		return !x.linked()
	}
	return true
}

// canManageAccounts: the accounts of an app are for the owner, an admin and that app's own admin. A moderator acts on
// content and support reads.
func canManageAccounts(s *db.Session, app string) bool {
	return s != nil && (isAdmin(s) || contains(s.Roles, "admin:"+app))
}

// refusal is the text key of the reason why this session may not run action on the account, "" when it may.
func (x appAccount) refusal(s *db.Session, action string) string {
	if !canManageAccounts(s, x.App.Slug) {
		return "err.forbidden"
	}
	if action == "set_role" && !isOwner(s) {
		return "err.owner_only"
	}
	if !x.linked() {
		return ""
	}
	if x.Hub == nil {
		return "acct.err.hub"
	}
	if x.Hub.protected() { // permanent and read-only, as on HOP ID; only the owner's storage is a plain setting
		if isOwner(s) && action == "set_quota" {
			return ""
		}
		return "err.owner_account"
	}
	if sameAccount(x.sub(), s.Sub) && contains([]string{"suspend", "lock", "purge", "reset_vault", "delete_notes"}, action) {
		return "err.self"
	}
	// HOP ID keeps the people who hold a role for the owner (ownerOnly); signing them out is the exception for an admin.
	if len(x.Hub.Roles) > 0 && !isOwner(s) && !(isAdmin(s) && (action == "revoke_sessions" || action == "revoke_keys")) {
		return "acct.err.role"
	}
	return ""
}

// actions are the entries of the account's menu for this session.
func (x appAccount) actions(s *db.Session) []string {
	var out []string
	for _, act := range accountActionOrder {
		if x.M != nil && contains(x.M.Actions["user"], act) && x.fits(act) && x.refusal(s, act) == "" {
			out = append(out, act)
		}
	}
	return out
}

// hasAccounts: Imperium can open an account inside this app. LinkHop and BioHop keep none of their own.
func hasAccounts(m *Manifest) bool { return m != nil && len(m.Actions["user"]) > 0 }

// listsAccounts: the app answers GET /hop/users with all its accounts. NoteHop always did; another app says so with
// the capability "user_list".
func listsAccounts(slug string, m *Manifest) bool {
	return hasAccounts(m) && (slug == "notehop" || m.Has("user_list"))
}

func accountPath(slug, id string) string { return "/apps/" + slug + "/people/" + url.PathEscape(id) }

// accountOf turns an app's answer into an account and hides an aliased person. The id that was asked for is kept when
// the app names none.
func (a *App) accountOf(ap db.App, m *Manifest, id string, u map[string]any) appAccount {
	if alias := a.cfg.Alias(str(u["username"]), str(u["email"])); alias != "" {
		u["username"], u["email"] = alias, ""
		for _, k := range []string{"name", "display_name"} {
			if _, ok := u[k]; ok {
				u[k] = alias
			}
		}
	}
	x := appAccount{App: ap, M: m, ID: id, U: u}
	if x.sub() != "" {
		x.ID = x.sub()
	}
	return x
}

// readAccount asks the app for one account and, side by side, HOP ID for the person behind it: who holds a role there
// decides what may be done here. HOP ID is asked only for somebody who may act.
func (a *App) readAccount(r *http.Request, ap *db.App, m *Manifest, id string) (appAccount, error) {
	s := current(r)
	var hub user360
	var hubErr error
	var wg sync.WaitGroup
	if canManageAccounts(s, ap.Slug) && !strings.HasPrefix(id, "local:") {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, hubErr = a.callHop(r.Context(), s, "GET", "/users/"+url.PathEscape(id), nil, &hub)
		}()
	}
	var u map[string]any
	err := a.call(r.Context(), s, ap, "GET", "/users/"+url.PathEscape(id), nil, &u)
	wg.Wait()
	if err != nil {
		return appAccount{}, err
	}
	x := a.accountOf(*ap, m, id, u)
	if x.linked() && hubErr == nil && sameAccount(str(hub.Profile["sub"]), x.sub()) {
		x.Hub = &hub
	}
	return x, nil
}

// ---- the menu and its dialogs ----

const (
	mib        = 1 << 20
	maxQuotaMB = 1 << 30 // a petabyte: keeps the number of bytes inside what an app can store
)

// accountMenu is the account's Actions menu.
func (a *App) accountMenu(l string, s *db.Session, x appAccount) []uiAction {
	var out []uiAction
	who := x.label()
	for _, act := range x.actions(s) {
		ua := uiAction{Label: accountActionLabel(l, act, x.App.Name), Action: act, URL: accountPath(x.App.Slug, x.ID) + "/actions",
			ID: dlgID(0, "acct", x.App.Slug, act), Target: who + " · " + x.App.Name, What: accountWhat(l, x, act), Danger: destructiveAction(act)}
		switch act {
		case "warn":
			ua.Inputs = []uiInput{{Name: "p_text", Label: tl(l, "acct.in.warning"), Type: "textarea", Value: str(x.U["warning"]), Max: "1000"}}
		case "set_quota":
			ua.Inputs = []uiInput{{Name: "p_quota_mb", Label: tl(l, "acct.in.quota"), Type: "number", Required: true, Value: strconv.FormatInt(x.num("quota_bytes")/mib, 10), Max: strconv.Itoa(maxQuotaMB)}}
		case "set_role":
			ua.Inputs = []uiInput{{Name: "p_role", Label: tl(l, "acct.in.role"), Type: "select", Value: str(x.U["role"]),
				Options: [][2]string{{"user", tl(l, "acct.role.user")}, {"admin", tl(l, "acct.role.admin")}}}}
		}
		if ua.Danger {
			ua.Typed = who
		}
		out = append(out, ua)
	}
	return out
}

// accountActionLabel names an account action. Deleting the account names the app, because the menu of the person at
// HOP ID has a Delete of its own.
func accountActionLabel(l, action, app string) string {
	if action == "purge" {
		return fmt.Sprintf(tl(l, "acct.act.purge"), app)
	}
	return actionLabel(l, action)
}

// accountWhat says what the action does to this person, with the numbers the app gave.
func accountWhat(l string, x appAccount, action string) string {
	who, app := x.label(), x.App.Name
	n := func(k string) string { return humanIntL(l, x.num(k)) }
	switch action {
	case "set_quota":
		return fmt.Sprintf(tl(l, "acct.what.set_quota"), who, app, humanBytes(x.num("storage_bytes")))
	case "revoke_keys":
		return fmt.Sprintf(tl(l, "acct.what.revoke_keys"), who, app, n("api_keys"))
	case "delete_notes":
		return fmt.Sprintf(tl(l, "acct.what.delete_notes"), who, app, n("notes"))
	case "reset_vault":
		return fmt.Sprintf(tl(l, "acct.what.reset_vault"), who, app, humanIntL(l, x.encrypted()), n("notes_public"))
	case "purge":
		what := map[string]string{"pixelhop": "images", "notehop": "notes"}[x.App.Slug]
		if what == "" {
			break
		}
		after := "acct.after.local"
		if x.linked() {
			after = "acct.after.linked"
		}
		gap := " "
		if l == "zh-CN" || l == "ja" {
			gap = ""
		}
		return fmt.Sprintf(tl(l, "acct.what.purge."+x.App.Slug), who, app, n(what)) + gap + fmt.Sprintf(tl(l, after), who, app)
	}
	for _, k := range []string{"acct.what." + x.App.Slug + "." + action, "acct.what." + action} {
		if f := tl(l, k); f != k {
			return fmt.Sprintf(f, who, app)
		}
	}
	return tl(l, "dlg.what.generic")
}

// ---- pages ----

// accountFacts are the rows of an account beyond its status; summaryFacts are the ones a person's page always had.
func accountFacts(l string, u map[string]any) []uiKV {
	x := appAccount{U: u}
	var kv []uiKV
	if _, ok := u["quota_bytes"]; ok {
		kv = append(kv, uiKV{tl(l, "col.storage"), txt(fmt.Sprintf(tl(l, "acct.used_of"), humanBytes(x.num("storage_bytes")), humanBytes(x.num("quota_bytes"))))})
	} else if _, ok := u["storage_bytes"]; ok {
		kv = append(kv, uiKV{tl(l, "col.storage"), txt(humanBytes(u["storage_bytes"]))})
	}
	if _, ok := u["api_keys"]; ok {
		kv = append(kv, uiKV{tl(l, "lbl.api_tokens"), txt(humanIntL(l, x.num("api_keys")))})
	}
	if v, ok := u["sessions"].(float64); ok {
		kv = append(kv, uiKV{tl(l, "col.sessions"), txt(humanIntL(l, int64(v)))})
	}
	if w := strings.TrimSpace(str(u["warning"])); w != "" {
		kv = append(kv, uiKV{tl(l, "acct.warning"), txt(w)})
	}
	if x.status() != "active" && str(u["status_note"]) != "" {
		kv = append(kv, uiKV{tl(l, "col.reason"), txt(str(u["status_note"]))})
	}
	return kv
}

func summaryFacts(l string, u map[string]any) []uiKV {
	if _, ok := u["images"]; ok {
		return []uiKV{{tl(l, "col.images"), txt(humanAnyL(l, u["images"]) + suffix(l, u["albums"], "unit.albums"))}}
	}
	if _, ok := u["notes"]; ok {
		return []uiKV{{tl(l, "col.notes"), txt(humanAnyL(l, u["notes"]) + suffix(l, u["notes_public"], "chip.public"))},
			{tl(l, "user.vault"), txt(map[bool]string{true: tl(l, "chip.set"), false: tl(l, "chip.unset")}[u["vault_set"] == true])}}
	}
	return nil
}

// addAccountMenus gives the app sections of a person's page the menu of that app's account.
func (a *App) addAccountMenus(r *http.Request, hub *user360, secs map[string]*uiSection, users map[string]map[string]any) {
	s := current(r)
	var wg sync.WaitGroup
	for slug, sec := range secs {
		if len(users[slug]) == 0 || !canManageAccounts(s, slug) {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			ap, ok := a.source(r.Context(), slug)
			if !ok {
				return
			}
			m, err := a.manifest(r.Context(), s, ap, false)
			if err != nil {
				return // without a manifest nobody knows what the app offers
			}
			x := a.accountOf(*ap, m, "", users[slug])
			x.Hub = hub
			if x.linked() {
				sec.Actions = a.accountMenu(a.langOf(r), s, x)
			}
		}()
	}
	wg.Wait()
}

// GET /apps/{app}/people: every account of an app that can list them, also the ones without a HOP ID.
func (a *App) appPeople(w http.ResponseWriter, r *http.Request) {
	ap, m, ok := a.withSource(w, r)
	if !ok || !a.needModule(w, r, ap, listsAccounts(ap.Slug, m)) {
		return
	}
	l, s, q := a.langOf(r), current(r), r.URL.Query()
	base := "/apps/" + ap.Slug + "/people"
	p := listPage{Title: tl(l, "nav.users"), Path: base, Empty: tl(l, "users.none"),
		Filters: []uiFilter{{Kind: "search", Name: "q", Label: tl(l, "f.q"), Value: q.Get("q"), Class: "grow"}},
		Cols:    []uiCol{{Label: tl(l, "col.account")}, {Label: tl(l, "col.name"), Class: "w22"}, {Label: tl(l, "acct.signs_in")}, {Label: tl(l, "col.status")}, {Label: tl(l, "col.notes"), Class: "num"}, {Label: tl(l, "col.joined")}}}
	params := url.Values{"q": {q.Get("q")}, "cursor": {q.Get("cursor")}, "limit": {"25"}}
	env, err := a.send(r.Context(), s, a.target(*ap), "GET", "/users?"+params.Encode(), nil)
	var rows []map[string]any
	if err != nil {
		p.Err = failLine(l, ap.Name, err)
	} else {
		_ = json.Unmarshal(env.Data, &rows)
		p.PageNo = pageNumber(q)
		if q.Get("cursor") != "" {
			p.First, p.Prev = pageURL(base, q, "cursor", "prev"), prevURL(base, q)
		}
		if env.Page != nil && env.Page.Next != "" {
			p.Next = cursorURL(base, q, env.Page.Next)
		}
	}
	for _, u := range rows {
		x := a.accountOf(*ap, m, str(u["id"]), u)
		if x.ID == "" {
			continue
		}
		signsIn := hChip("", "HOP ID")
		if !x.linked() {
			signsIn = hChip("warn", fmt.Sprintf(tl(l, "acct.only_here"), ap.Name))
		}
		status := stChip(l, x.status())
		if str(u["role"]) == "admin" {
			status += stChip(l, "admin:"+ap.Slug)
		}
		p.Rows = append(p.Rows, uiRow{Cells: []uiCell{{hLink(accountPath(ap.Slug, x.ID), x.label()), "who"}, {txt(x.name()), "cut"}, {template.HTML(signsIn), "nw"},
			{template.HTML(status), "st"}, {txt(humanAnyL(l, u["notes"])), "num"}, {txt(dayOf(u["created_at"])), "small muted nw"}}})
	}
	a.render(w, r, "list.html", ap.Name+" · "+tl(l, "nav.users"), map[string]any{"App": ap, "M": m, "P": p})
}

// GET /apps/{app}/people/{id}: one account inside an app. It is the only page of an account without a HOP ID, and
// the page of any account for an app's own admin, who may not open HOP ID's people.
func (a *App) appPerson(w http.ResponseWriter, r *http.Request) {
	ap, m, ok := a.withSource(w, r)
	if !ok || !a.needModule(w, r, ap, hasAccounts(m)) {
		return
	}
	l, s := a.langOf(r), current(r)
	back := accountsHome(ap.Slug, m)
	x, err := a.readAccount(r, ap, m, r.PathValue("id"))
	if err != nil {
		a.failApp(w, r, ap.Name, ap.Name, err, back)
		return
	}
	u := x.U
	d := detailPage{Title: x.label(), Back: back, BackLabel: tl(l, "back"), Actions: a.accountMenu(l, s, x)}
	if n := x.name(); n != "" && n != d.Title {
		d.Chips = append(d.Chips, uiChip{n, "plain"})
	}
	d.Chips = append(d.Chips, uiChip{keyLabel(l, x.status()), x.status()})
	if str(u["role"]) == "admin" {
		d.Chips = append(d.Chips, uiChip{keyLabel(l, "admin:"+ap.Slug), "admin"})
	}
	note := func(text string) {
		d.Sections = append(d.Sections, uiSection{HTML: template.HTML(`<div class="note" role="note"><p>` + esc(text) + `</p></div>`)})
	}
	manages := canManageAccounts(s, ap.Slug)
	switch {
	case !x.linked():
		text := fmt.Sprintf(tl(l, "acct.local_note"), ap.Name)
		if manages && !contains(m.Actions["user"], "suspend") {
			text += " " + fmt.Sprintf(tl(l, "acct.no_suspend"), ap.Name)
		}
		note(strings.TrimSpace(text))
	case !manages:
	case x.Hub == nil:
		note(tl(l, "acct.err.hub"))
	case x.Hub.protected():
		note(tl(l, "err.owner_account"))
	case len(x.Hub.Roles) > 0 && !isOwner(s):
		note(tl(l, "acct.err.role"))
	}
	if x.linked() && globalRole(s) {
		d.Edit, d.EditLabel = "/users/"+url.PathEscape(x.sub()), tl(l, "acct.open_hub")
	}
	kv := []uiKV{}
	if e := str(u["email"]); e != "" && globalRole(s) { // an app's own admin does not get people's addresses
		kv = append(kv, uiKV{tl(l, "col.email"), txt(e)})
	}
	kv = append(append(kv, summaryFacts(l, u)...), accountFacts(l, u)...)
	if v := str(u["created_at"]); v != "" {
		kv = append(kv, uiKV{tl(l, "col.joined"), datesz(l, v)})
	}
	if len(m.ContentTypes) > 0 {
		kv = append(kv, uiKV{tl(l, "mod.content"), hLink("/apps/"+ap.Slug+"/content?owner="+url.QueryEscape(x.ID), tl(l, "acct.see_content"))})
	}
	d.Sections = append(d.Sections, uiSection{KV: kv})
	a.render(w, r, "detail.html", ap.Name+" · "+d.Title, map[string]any{"App": ap, "M": m, "P": d})
}

// accountsHome is where an app's accounts start: its list, or the app itself when it has none.
func accountsHome(slug string, m *Manifest) string {
	if listsAccounts(slug, m) {
		return "/apps/" + slug + "/people"
	}
	return "/apps/" + slug
}

// ---- the action ----

// accountParams reads the value an action needs. The second result is the text key of what is wrong with it.
func accountParams(r *http.Request, action string) (map[string]any, string) {
	p := map[string]any{}
	switch action {
	case "warn":
		p["text"] = strings.TrimSpace(r.FormValue("p_text"))
	case "set_quota":
		// The dialog asks for MB; Undo sends the exact number of bytes back.
		if v := r.FormValue("p_quota_bytes"); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 0 {
				return nil, "acct.err.quota"
			}
			p["quota_bytes"] = n
			break
		}
		n, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("p_quota_mb")), 10, 64)
		if err != nil || n < 0 || n > maxQuotaMB {
			return nil, "acct.err.quota"
		}
		p["quota_bytes"] = n * mib
	case "set_role":
		role := r.FormValue("p_role")
		if role != "admin" && role != "user" {
			return nil, "err.forbidden"
		}
		p["role"] = role
	}
	return p, ""
}

// accountUndo is the action that puts the account back as it was before, "" when there is none.
func accountUndo(x appAccount, action string) (string, [][2]string) {
	switch action {
	case "suspend", "lock", "activate":
		return map[string]string{"active": "activate", "suspended": "suspend", "locked": "lock"}[x.status()], nil
	case "set_quota":
		if _, ok := x.U["quota_bytes"].(float64); ok {
			return "set_quota", [][2]string{{"p_quota_bytes", strconv.FormatInt(x.num("quota_bytes"), 10)}}
		}
	case "set_role":
		if role := str(x.U["role"]); role != "" {
			return "set_role", [][2]string{{"p_role", role}}
		}
	case "warn":
		if was := str(x.U["warning"]); len(was) <= 600 { // the offer travels in a cookie
			return "warn", [][2]string{{"p_text", was}}
		}
	}
	return "", nil
}

// POST /apps/{app}/people/{id}/actions
func (a *App) appPersonAction(w http.ResponseWriter, r *http.Request) {
	s := current(r)
	ap, m, ok := a.withSource(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	id, action, reason := r.PathValue("id"), r.FormValue("action"), strings.TrimSpace(r.FormValue("reason"))
	here := accountPath(ap.Slug, id)
	back := returnTo(r, here)
	refuse := func(key string) {
		a.flashError(w, a.Tr(r, key))
		http.Redirect(w, r, back, http.StatusFound)
	}
	if !canManageAccounts(s, ap.Slug) || !contains(accountActionOrder, action) || !contains(m.Actions["user"], action) {
		refuse("err.forbidden")
		return
	}
	if needAck(action, r.FormValue("ack")) {
		refuse("err.need_ack")
		return
	}
	if a.refuseNoReason(w, r, back, reason) {
		return
	}
	params, bad := accountParams(r, action)
	if bad != "" {
		refuse(bad)
		return
	}
	// The account and the person as they are now, not as the page showed them.
	x, err := a.readAccount(r, ap, m, id)
	if err != nil {
		a.flashNotSent(w, r, ap.Name, err)
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	if key := x.refusal(s, action); key != "" {
		refuse(key)
		return
	}
	if !x.fits(action) {
		refuse("acct.err.stale")
		return
	}
	// The browser's pattern= is only a hint, so what was typed is checked here too.
	if destructiveAction(action) && strings.TrimSpace(r.FormValue("confirm")) != x.label() {
		refuse("err.confirm_typed")
		return
	}
	var out map[string]any
	err = a.call(r.Context(), s, ap, "POST", "/users/"+url.PathEscape(x.ID)+"/actions", map[string]any{"action": action, "reason": reason, "params": params}, &out)
	detail := map[string]any{"reason": reason, "params": params, "name": x.label(), "error": errString(err)}
	for _, k := range []string{"counts", "deleted_notes", "revoked"} { // what the app says it took away
		if v, ok := out[k]; ok && err == nil {
			detail[k] = v
		}
	}
	a.db.AddAudit(r.Context(), &db.Audit{ActorSub: s.Sub, ActorName: s.Username, IP: clientIP(r), App: ap.Slug, Action: "account." + action, Target: x.ID, Detail: detail, OK: err == nil})
	if err != nil {
		a.flashFail(w, r, ap.Name, err, here)
		http.Redirect(w, r, back, http.StatusFound)
		return
	}
	a.flash(w, a.Tr(r, "action.done"))
	if rev, fields := accountUndo(x, action); !a.undoDone(w, r) {
		a.offerUndo(w, r, r.URL.Path, action, rev, reason, fields)
	}
	if action == "purge" && strings.HasPrefix(back, here) { // the page of an account that is gone
		back = accountsHome(ap.Slug, m)
	}
	http.Redirect(w, r, back, http.StatusFound)
}
