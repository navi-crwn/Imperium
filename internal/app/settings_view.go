package app

import (
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// An app's settings page shows its settings in groups (Site, Accounts, Guests, Limits ...), each with a plain
// label in the reader's language. A yes/no setting is a switch that says On or Off. The app's own key
// (seo.site_title) and the server variable behind a setting are only in the owner's "Technical details" fold.

type setRow struct {
	Key, Label, Help, Type string
	Value                  any
	ValueText              string // a read-only value as people read it ("On", "60", "—")
	Readonly, Restart      bool
	Said                   string // the app's own description
	Env                    string // the server variable the app named in its description (PIXELHOP_GUEST_TTL_DAYS)
	Shown                  any    // what the field holds: Value, or what was typed in a save that did not go through
	Beside                 string // set when Shown was typed and is not saved: what the setting is now, or was when the page was opened
}

type setGroup struct {
	Key, Title string
	ID         string // the group in the address (?group=limits); "other" for the settings without a group
	Active     bool   // the sub-tab shown first
	Typed      bool   // holds something that was typed and is not saved
	Rows       []setRow
}

// setGroupOrder is the order of the groups on the page; a group an app invents comes before "Other".
var setGroupOrder = []string{"site", "access", "guests", "limits", "protection", "alerts", "services"}

// setKeyGroup places the settings the HOP apps are known to have.
var setKeyGroup = map[string]string{
	"seo_title": "site", "seo_description": "site", "announcement": "site", "read_only": "site",
	"registration": "access", "google_login": "access", "google_sign_in": "access", "session_lifetime_min": "access",
	"guest_uploads": "guests", "guest_album_max": "guests", "guest_daily_max": "guests", "guest_ttl_days": "guests", "guest_max_mb": "guests",
	"guest_link_max_days": "guests", "guest_link_idle_days": "guests", "guest_notes_ip": "guests",
	"max_upload_mb": "limits", "max_media_mb": "limits", "max_batch": "limits", "default_quota_mb": "limits", "inactive_days": "limits",
	"uploads_per_minute": "limits", "bio_slug_min_length": "limits", "file_mb": "limits", "files_total_mb": "limits", "file_ttl_hours": "limits",
	"files_account_mb": "limits", "files_ip_mb": "limits", "rate_create_per_min": "limits", "rate_write_per_min": "limits",
	"rate_upload_per_min": "limits", "rate_report_per_hour": "limits", "rate_limit_per_min": "limits",
	"turnstile": "protection", "safe_browsing": "protection", "urlhaus": "protection", "retired_slug_days": "protection",
	"storage": "services", "share_storage": "services", "ssh": "services", "telegram": "services", "private_hooks": "services", "ai": "services", "ai_tools": "services",
}

// setPrefixGroup maps the first part of a dotted key (seo.site_title) to a group.
var setPrefixGroup = map[string]string{"seo": "site", "site": "site", "abuse": "protection", "safety": "protection", "alerts": "alerts", "mail": "alerts", "guest": "guests", "limits": "limits", "bio": "limits"}

func setGroupOf(key string) string {
	if g, ok := setKeyGroup[key]; ok {
		return g
	}
	if pre, _, ok := strings.Cut(key, "."); ok {
		if g, ok := setPrefixGroup[pre]; ok {
			return g
		}
		return pre
	}
	return ""
}

// setText is a catalogue text about a setting: the one for this app when there is one, else the one for the key.
func setText(l, kind, app, key string) string {
	for _, k := range []string{kind + "." + app + "." + key, kind + "." + key} {
		if v := tl(l, k); v != k {
			return v
		}
	}
	return ""
}

// setLabel is a setting's name in the reader's language: from the catalogue for the settings the HOP apps have,
// else the key spelled out without its group ("seo.page_title" reads "Page title").
func setLabel(l, app, key string) string {
	if v := setText(l, "setkey", app, key); v != "" {
		return v
	}
	_, rest, ok := strings.Cut(key, ".")
	if !ok {
		rest = key
	}
	return plainWords(strings.ReplaceAll(rest, ".", " "))
}

func setGroupTitle(l, g string) string {
	if g == "" {
		return tl(l, "settings.group_other")
	}
	if v := tl(l, "setgrp."+g); v != "setgrp."+g {
		return v
	}
	return plainWords(g)
}

var envInDesc = regexp.MustCompile(`\s*\(([A-Z][A-Z0-9_]{3,})\)\.?\s*$`)

// setHelp is the app's own description, without the server variable (that goes to the technical fold) and without
// ".env / config", which tells a reader nothing.
func setHelp(desc string) (help, env string) {
	desc = strings.TrimSpace(desc)
	if m := envInDesc.FindStringSubmatch(desc); m != nil {
		env = m[1]
		desc = strings.TrimSpace(desc[:len(desc)-len(m[0])])
	}
	if desc == ".env / config" || desc == ".env" {
		desc = ""
	}
	return desc, env
}

func setValueText(l string, typ string, v any) string {
	switch x := v.(type) {
	case nil:
		return "—"
	case bool:
		if x {
			return tl(l, "settings.on")
		}
		return tl(l, "settings.off")
	case string:
		if x == "" {
			return "—"
		}
		return x
	case float64:
		if x == float64(int64(x)) {
			return humanIntL(l, int64(x))
		}
		return plainText(x)
	}
	return fmt.Sprint(v)
}

// settingGroups sorts an app's settings into groups for the page.
func settingGroups(l, app string, rows []SettingDef) []setGroup {
	byKey := map[string]*setGroup{}
	var order []string
	for _, s := range rows {
		g := setGroupOf(s.Key)
		grp, ok := byKey[g]
		if !ok {
			grp = &setGroup{Key: g, Title: setGroupTitle(l, g), ID: groupID(g)}
			byKey[g] = grp
			order = append(order, g)
		}
		help, env := setHelp(s.Description)
		said := help // the app's own words, in the one language it has: for the owner's technical details
		if setText(l, "setkey", app, s.Key) != "" {
			help = setText(l, "sethelp", app, s.Key)
		}
		grp.Rows = append(grp.Rows, setRow{Key: s.Key, Label: setLabel(l, app, s.Key), Help: help, Said: said, Env: env, Type: s.Type, Value: s.Value, Shown: s.Value,
			ValueText: setValueText(l, s.Type, s.Value), Readonly: s.Readonly, Restart: s.RestartRequired})
	}
	rank := func(g string) int {
		if g == "" {
			return len(setGroupOrder) + 2
		}
		for i, x := range setGroupOrder {
			if x == g {
				return i
			}
		}
		return len(setGroupOrder) + 1
	}
	sort.SliceStable(order, func(i, j int) bool { return rank(order[i]) < rank(order[j]) })
	out := make([]setGroup, 0, len(order))
	for _, g := range order {
		out = append(out, *byKey[g])
	}
	return out
}

// keepTyped puts what somebody typed back into the fields. A value the setting has by now needs no saving any more.
func keepTyped(groups []setGroup, typed map[string]any, beside string) {
	for i := range groups {
		for j := range groups[i].Rows {
			row := &groups[i].Rows[j]
			v, ok := typed[row.Key]
			if !ok || row.Readonly || formText(row.Type, v) == formText(row.Type, row.Value) {
				continue
			}
			row.Shown, row.Beside, groups[i].Typed = v, fmt.Sprintf(beside, row.ValueText), true
		}
	}
}

// settingsOfForm rebuilds the list from the form (t_ the type, o_ the value it was opened with), in the app's order.
func settingsOfForm(form map[string][]string, schema []SettingDef) []SettingDef {
	var out []SettingDef
	seen := map[string]bool{}
	add := func(d SettingDef) {
		typ := form["t_"+d.Key]
		if len(typ) == 0 || seen[d.Key] {
			return
		}
		seen[d.Key] = true
		d.Type, d.Readonly = typ[0], false
		if was := form["o_"+d.Key]; len(was) > 0 {
			d.Value = was[0]
		}
		out = append(out, d)
	}
	for _, d := range schema {
		add(d)
	}
	for _, k := range slices.Sorted(maps.Keys(form)) {
		if key, ok := strings.CutPrefix(k, "t_"); ok {
			add(SettingDef{Key: key})
		}
	}
	return out
}

var groupIDSafe = regexp.MustCompile(`^[a-z0-9_-]{1,40}$`)

// groupID is a group's name in the address: its key made safe, "other" for the settings without a group.
func groupID(g string) string {
	g = strings.ToLower(idSafe(g))
	if g == "" || !groupIDSafe.MatchString(g) {
		return "other"
	}
	return g
}

// activeGroup marks the group asked for in ?group= as the one shown, else the first, and returns its id.
func activeGroup(groups []setGroup, want string) string {
	at := 0
	for i := range groups {
		if groups[i].ID == want {
			at = i
		}
	}
	if len(groups) == 0 {
		return ""
	}
	groups[at].Active = true
	return groups[at].ID
}

// GET /settings (owner): the settings of every app in one place. It opens the first app that has settings, with a
// chip per app on top, like Content and Reports.
func (a *App) settingsHub(w http.ResponseWriter, r *http.Request) {
	if !isOwner(current(r)) {
		a.forbidden(w, r)
		return
	}
	apps, silent := a.moduleApps(r, "settings")
	if len(apps) == 0 {
		a.emptyPage(w, r, a.Tr(r, "mod.settings"), a.Tr(r, "set.none"), silent)
		return
	}
	to := "/apps/" + apps[0].App.Slug + "/settings"
	if g := r.URL.Query().Get("group"); groupIDSafe.MatchString(g) {
		to += "?group=" + g
	}
	http.Redirect(w, r, to, http.StatusFound)
}
