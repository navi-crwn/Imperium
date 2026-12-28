package app

import (
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/navi-crwn/imperium/internal/db"
)

// What PixelHop and NoteHop do with content beyond the actions their manifests list. Both answer with the content
// warnings (and PixelHop with takedown) on an item's own page only, so no list offered them. completeManifest adds
// them right after the manifest is read; lists, search, bulk actions and the check on the server all follow from it.

var markActions = []string{"mark_nsfw", "mark_sensitive", "unmark_nsfw"}

// completeManifest adds the content actions an app is known to accept and leaves alone what it lists itself.
func completeManifest(slug string, m *Manifest) {
	add := func(typ string, actions ...string) {
		ct := m.ContentType(typ)
		if ct == nil {
			return
		}
		for _, act := range actions {
			if !contains(ct.Actions, act) {
				ct.Actions = append(ct.Actions, act)
			}
		}
	}
	switch slug {
	case "notehop": // every release accepts them
		add("note", markActions...)
		if ct := m.ContentType("note"); ct != nil {
			// release_slug needs a name, and a note that still exists holds none; the names that can be released are
			// under Names.
			ct.Actions = slices.DeleteFunc(ct.Actions, func(act string) bool { return act == "release_slug" })
			// One note at a time, on its own page: switching the inbox off may cost the owner the messages received so
			// far, and only that page knows whether there is an inbox.
			ct.NoBulk = []string{"disable_inbox", "allow_inbox"}
		}
	case "pixelhop":
		if !versionFrom(m.Version, 3, 9) {
			return
		}
		add("image", append([]string{"takedown"}, markActions...)...)
		add("album", markActions...)
		if ct := m.ContentType("image"); ct != nil {
			ct.NoBulk = []string{"takedown"} // the block on the file cannot be lifted from here
		}
	}
}

// dropUnknownActions leaves out the actions Imperium has no words for, such as one a newer app version brought. A
// button nobody can explain is no use to an admin, and the server refuses what the menu does not list. The names go
// to the server's log, so that it is clear why an app's new action is not there yet.
func dropUnknownActions(slug string, m *Manifest) {
	var unknown []string
	known := func(acts []string) []string {
		var out []string
		for _, act := range acts {
			if _, ok := actionLabels[act]; ok {
				out = append(out, act)
			} else if act != "" && !contains(unknown, act) {
				unknown = append(unknown, act)
			}
		}
		return out
	}
	for i := range m.ContentTypes {
		m.ContentTypes[i].Actions = known(m.ContentTypes[i].Actions)
	}
	if acts, ok := m.Actions["report"]; ok {
		m.Actions["report"] = known(acts)
	}
	if len(unknown) > 0 {
		log.Printf("%s offers actions this version does not know, so they are not shown: %q", slug, unknown)
	}
}

// fittingInbox keeps the inbox and watch actions that change something on this note. Only a note's own page tells
// (extra: inbox, watch); in a list neither inbox action is offered. NoteHop does not say yet whether an admin
// switched the inbox off, so a note without an inbox gets both; with inbox_blocked it gets the one that fits.
func fittingInbox(actions []string, extra map[string]any) []string {
	has, told := extra["inbox"].(bool)
	blocked, sure := extra["inbox_blocked"].(bool)
	return slices.DeleteFunc(slices.Clone(actions), func(act string) bool {
		switch act {
		case "disable_inbox":
			return !told || (sure && blocked)
		case "allow_inbox":
			return !told || has || (sure && !blocked)
		case "disable_watch":
			return extra["watch"] == false
		}
		return false
	})
}

// versionFrom says whether a version is at least major.minor. A development build counts as current; no version at
// all is an app from before it told one.
func versionFrom(v string, major, minor int) bool {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if v == "" {
		return false
	}
	parts := strings.SplitN(v, ".", 3)
	a, err := strconv.Atoi(parts[0])
	if err != nil {
		return true
	}
	b := 0
	if len(parts) > 1 {
		b, _ = strconv.Atoi(parts[1])
	}
	return a > major || (a == major && b >= minor)
}

// flaggedAs reads the content warning of an item from its flags: "adult", "sensitive" or "".
func flaggedAs(flags []string) string {
	was := ""
	for _, f := range flags {
		switch strings.ToLower(f) {
		case "adult", "nsfw":
			return "adult"
		case "sensitive":
			was = "sensitive"
		}
	}
	return was
}

// fittingMarks keeps the warnings that change something: no "Mark adult" on an item that is marked adult, and
// nothing to remove on an item without a warning. unmark_nsfw takes away either warning in every app; an app that
// also has unmark_sensitive keeps the two apart.
func fittingMarks(actions, flags []string) []string {
	is := flaggedAs(flags)
	var out []string
	for _, act := range actions {
		switch act {
		case "mark_nsfw":
			if is == "adult" {
				continue
			}
		case "mark_sensitive":
			if is == "sensitive" {
				continue
			}
		case "unmark_nsfw":
			if is == "" || (is == "sensitive" && contains(actions, "unmark_sensitive")) {
				continue
			}
		case "unmark_sensitive":
			if is != "sensitive" {
				continue
			}
		}
		out = append(out, act)
	}
	return out
}

// showsReason: these apps print the reason of a content warning on the page visitors see.
func showsReason(slug, action string) bool {
	return (slug == "pixelhop" || slug == "notehop") && (action == "mark_nsfw" || action == "mark_sensitive")
}

// contentActionLabel names a content action, in the app's own way where the same action does more there.
func contentActionLabel(l, slug, action string) string {
	if k := "act." + slug + "." + action; tl(l, k) != k {
		return tl(l, k)
	}
	return actionLabel(l, action)
}

// contentWhat is the sentence of a dialog where the action does something particular in this app; "" leaves it to
// dlgWhat.
func contentWhat(l, slug, typ, action, target string) string {
	keys := []string{"dlg.what." + slug + "." + typ + "." + action, "dlg.what." + slug + "." + action}
	if showsReason(slug, action) {
		keys = []string{"dlg.what.shown." + action}
	}
	for _, k := range keys {
		if f := tl(l, k); f != k {
			return strings.ReplaceAll(f, "%s", target)
		}
	}
	return ""
}

// takesCopies tells a NoteHop after 1.7.0 by an action only that one has: its takedown also deletes the fixed copies,
// and its disable_inbox keeps the owner from switching the inbox on again.
func takesCopies(slug string, noteActions []string) bool {
	return slug == "notehop" && contains(noteActions, "allow_inbox")
}

func noteActions(m *Manifest) []string {
	if ct := m.ContentType("note"); ct != nil {
		return ct.Actions
	}
	return nil
}

// reportWhat says what an action on a report does to the reported item, "" for the general sentence.
func reportWhat(l, slug string, m *Manifest, action, target string) string {
	switch {
	case action != "takedown":
		return ""
	case takesCopies(slug, noteActions(m)):
		return fmt.Sprintf(tl(l, "dlg.what.takedown_copies"), target)
	}
	return contentWhat(l, slug, "note", action, target)
}

// removesContent says that the item is gone after the action, so its page is no place to go back to. PixelHop deletes
// the file of an address it blocks.
func removesContent(slug, action string) bool {
	return action == "delete" || action == "purge" || action == "takedown" || (slug == "pixelhop" && action == "ban_ip")
}

// noteTakedown keeps what NoteHop says about a takedown: how many fixed copies went with the note, and, when the note
// was itself a copy, the address of the one it was made from if that is still online with another text.
func noteTakedown(detail map[string]any, out any) {
	m, _ := out.(map[string]any)
	if n, _ := m["copies"].(float64); n > 0 {
		detail["copies"] = n
	}
	if u := str(m["original"]); webURL(u) {
		detail["original"] = u
	}
}

// doneText adds the notes that somebody still has to look at. The text travels in a cookie, so three of them; the
// activity log has all.
func (a *App) doneText(r *http.Request, msg string, originals ...string) string {
	originals = slices.DeleteFunc(slices.Clone(originals), func(u string) bool { return u == "" })
	if len(originals) == 0 {
		return msg
	}
	more := ""
	if len(originals) > 3 {
		originals, more = originals[:3], " …"
	}
	return msg + " " + fmt.Sprintf(a.Tr(r, "act.original"), strings.Join(originals, " ")+more)
}

// itemWarning asks the app which warning an item carries now, for the Undo of a new one.
func (a *App) itemWarning(r *http.Request, ap *db.App, typ, id string) (warning, reason string, ok bool) {
	var it row
	if err := a.call(r.Context(), current(r), ap, "GET", "/content/"+url.PathEscape(typ)+"/"+url.PathEscape(id), nil, &it); err != nil {
		return "", "", false
	}
	return flaggedAs(it.Flags), str(it.Extra["warning_reason"]), true
}

// markUndo is the action that brings the earlier warning back. Where visitors read the reason, the earlier reason
// comes back too, not "Undo: …"; one that is too long for the cookie of the offer is not cut, there is no Undo then.
func markUndo(slug, warning, reason string) (string, [][2]string) {
	rev := map[string]string{"adult": "mark_nsfw", "sensitive": "mark_sensitive", "": "unmark_nsfw"}[warning]
	if !showsReason(slug, rev) {
		return rev, nil
	}
	if len(reason) > 600 {
		return "", nil
	}
	return rev, [][2]string{{"shown_reason", reason}}
}

// ownerCell links the owner of an item to the page the reader may open: the person at HOP ID, or the account inside
// the app for an app's own admin and for an account that lives only there. Otherwise it is the plain name.
func (a *App) ownerCell(r *http.Request, slug string, it row) template.HTML {
	l, s := a.langOf(r), current(r)
	name := it.OwnerName()
	if name == "" {
		return template.HTML(`<span class="muted">` + esc(tl(l, "table.guest")) + `</span>`)
	}
	sub, id := it.OwnerSub(), str(it.Owner["id"])
	switch {
	case sub != "" && globalRole(s):
		return hLink("/users/"+url.PathEscape(sub), name)
	case sub != "":
		id = sub
	case !strings.HasPrefix(id, "local:"):
		return txt(name)
	}
	if canSee(s, slug) && hasAccounts(a.cachedManifest(slug)) {
		return hLink(accountPath(slug, id), name)
	}
	return txt(name)
}
