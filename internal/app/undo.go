package app

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Undo: after an action that can be taken back (hide, disable, unpublish, suspend, closing a report the app can
// reopen) the next page shows a small notice with an Undo button for about ten seconds. Undo posts the opposite
// action to the same address as the first one, so it goes through the same checks and gets its own line in the
// activity log, with the reason "Undo: <first reason>".

// undoWindow is how long after the action the next page still offers Undo; the page itself hides it after ten seconds.
const undoWindow = 20 * time.Second

type undoOffer struct {
	URL    string      `json:"u"`
	Action string      `json:"a"`
	Msg    string      `json:"m"`
	Note   string      `json:"n,omitempty"`
	Reason string      `json:"r"`
	Fields [][2]string `json:"f,omitempty"`
	At     int64       `json:"t"`
}

// reverseAction is the action that takes another back, "" when there is none.
func reverseAction(action string) string {
	for pos, neg := range positiveActions {
		if pos == "restore" { // LinkHop's "restore" is not a simple switch
			continue
		}
		if action == pos {
			return neg
		}
		if action == neg {
			return pos
		}
	}
	return ""
}

// reportReopen says whether a closed report can be opened again: LinkHop's visitor reports take "reopen", and so
// does any app whose manifest lists it.
func reportReopen(m *Manifest, kind, action string) bool {
	if action != "close" && action != "dismiss" && action != "resolve" {
		return false
	}
	return kind == "report" || (m != nil && contains(m.Actions["report"], "reopen"))
}

// offerUndo puts the Undo notice on the next page, unless this action already was an undo.
func (a *App) offerUndo(w http.ResponseWriter, r *http.Request, url, done, reverse, reason string, fields [][2]string) {
	if r.FormValue("undo") == "1" || reverse == "" {
		return
	}
	l := a.langOf(r)
	what := actionLabel(l, done)
	if t := strings.TrimSpace(r.FormValue("target_label")); t != "" {
		what += " · " + t
	}
	o := undoOffer{URL: url, Action: reverse, Msg: what, Reason: fmt.Sprintf(tl(l, "undo.reason"), reason), Fields: fields, At: time.Now().Unix()}
	if done == "suspend" && strings.HasPrefix(url, "/users/") { // at HOP ID; suspending in one app leaves the keys alone
		o.Note = tl(l, "undo.note_tokens") // Imperium also takes the tokens away on suspend; activating does not give them back
	}
	b, _ := json.Marshal(o)
	http.SetCookie(w, &http.Cookie{Name: "imp_undo", Value: hex.EncodeToString(b), Path: "/", MaxAge: 60, HttpOnly: true, Secure: a.cfg.Secure, SameSite: http.SameSiteLaxMode})
}

// undoDone is the notice after an undo.
func (a *App) undoDone(w http.ResponseWriter, r *http.Request) bool {
	if r.FormValue("undo") != "1" {
		return false
	}
	a.flash(w, a.Tr(r, "undo.undone"))
	return true
}

// takeUndo reads (and clears) the offer for this page; an old one is dropped.
func (a *App) takeUndo(w http.ResponseWriter, r *http.Request) *undoOffer {
	c, err := r.Cookie("imp_undo")
	if err != nil || c.Value == "" {
		return nil
	}
	http.SetCookie(w, &http.Cookie{Name: "imp_undo", Path: "/", MaxAge: -1, HttpOnly: true, Secure: a.cfg.Secure, SameSite: http.SameSiteLaxMode})
	raw, err := hex.DecodeString(c.Value)
	if err != nil {
		return nil
	}
	var o undoOffer
	if json.Unmarshal(raw, &o) != nil || o.URL == "" || !strings.HasPrefix(o.URL, "/") || strings.HasPrefix(o.URL, "//") {
		return nil
	}
	if time.Since(time.Unix(o.At, 0)) > undoWindow {
		return nil
	}
	return &o
}
