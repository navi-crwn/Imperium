package app

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/navi-crwn/imperium/internal/hopproto"
)

// Errors as people read them. A page that failed answers with a real status (404 for something
// that is not there, 502 when an app failed) and one plain sentence; the raw error ("http_405", "dial tcp …") only
// appears in a "Technical details" fold, and only for the owner.

// missingLine names the apps that gave no answer on a page that joins several of them; "" when all did.
func missingLine(l string, apps []string) string {
	if len(apps) == 0 {
		return ""
	}
	return fmt.Sprintf(tl(l, "err.h.missing"), strings.Join(apps, ", "))
}

// failKind sorts an error from an app or HOP ID into what a person can act on.
func failKind(err error) string {
	var ae *hopproto.APIError
	if errors.As(err, &ae) {
		switch {
		case ae.Status == http.StatusNotFound || ae.Code == "not_found":
			return "not_found"
		case ae.Status == http.StatusMethodNotAllowed:
			return "no_page"
		case ae.Status == http.StatusUnauthorized || ae.Status == http.StatusForbidden || ae.Code == "bad_signature":
			return "refused"
		case ae.Status >= 500 || ae.Status == http.StatusTooManyRequests:
			return "broken"
		}
		return "refused"
	}
	var na *hopproto.NoAnswerError
	switch {
	case !errors.As(err, &na):
		return "broken" // it answered, but not in a way Imperium can read
	case na.TimedOut() || na == errQuiet:
		return "no_answer"
	}
	return "unreachable"
}

// failText is the status, the sentence and the technical text for an error of the named app.
func failText(l, app string, err error) (int, string, string) {
	tech := ""
	if err != nil {
		tech = err.Error()
	}
	switch k := failKind(err); k {
	case "not_found":
		return http.StatusNotFound, tl(l, "err.h.not_found"), tech
	case "no_page":
		return http.StatusNotFound, fmt.Sprintf(tl(l, "err.h.no_page"), app), tech
	default:
		return http.StatusBadGateway, fmt.Sprintf(tl(l, "err.h."+k), app), tech
	}
}

// failLine is failText's sentence alone, for an error shown inside a page that did load (a list, a card). A list that is
// not found is one the app does not have, usually because it is an older version; nothing was deleted.
func failLine(l, app string, err error) string {
	if failKind(err) == "not_found" {
		return fmt.Sprintf(tl(l, "err.h.no_page"), app)
	}
	_, msg, _ := failText(l, app, err)
	return msg
}

// actText is the sentence for an action the named app answered with an error. A code such as "bad_value" says nothing to
// a reader, so it only stays in the activity log. The reason an app gives in words is added as it is.
func actText(l, app string, err error) string {
	var ae *hopproto.APIError
	if !errors.As(err, &ae) || ae.Status >= 500 { // it answered with a fault, or with something Imperium cannot read
		return fmt.Sprintf(tl(l, "act.broken"), app)
	}
	switch ae.Code {
	case "no_ip":
		return tl(l, "act.no_ip")
	case "owner_protected":
		return fmt.Sprintf(tl(l, "act.owner"), app)
	case "protected_account":
		return tl(l, "err.owner_only")
	case "bad_signature", "not_configured", "stale", "stale_request", "replay":
		return fmt.Sprintf(tl(l, "err.h.refused"), app)
	case "unknown_action", "unknown_type", "unknown_setting":
		return fmt.Sprintf(tl(l, "act.unknown"), app)
	case "busy", "rate_limited", "too_many_requests", "too_many":
		return fmt.Sprintf(tl(l, "act.busy"), app)
	}
	key := "act.refused"
	switch ae.Status {
	case http.StatusNotFound:
		return tl(l, "err.h.not_found")
	case http.StatusUnauthorized:
		return fmt.Sprintf(tl(l, "err.h.refused"), app)
	case http.StatusMethodNotAllowed:
		return fmt.Sprintf(tl(l, "act.unknown"), app)
	case http.StatusTooManyRequests:
		return fmt.Sprintf(tl(l, "act.busy"), app)
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		key = "act.value"
	case http.StatusForbidden:
		key = "act.forbidden"
	}
	msg := fmt.Sprintf(tl(l, key), app)
	if ae.Message != "" {
		msg += " (" + ae.Message + ")"
	}
	return msg
}

// fail renders the error page for err: the right status, a sentence, and the raw error for the owner only.
func (a *App) failApp(w http.ResponseWriter, r *http.Request, title, app string, err error, back string) {
	st, msg, tech := failText(a.langOf(r), app, err)
	a.failPage(w, r, st, title, msg, tech, back)
}

// failPage renders error.html with a status; tech is only passed on for the owner.
func (a *App) failPage(w http.ResponseWriter, r *http.Request, status int, title, msg, tech, back string) {
	if !isOwner(current(r)) {
		tech = ""
	}
	retry := ""
	if status == http.StatusBadGateway && r.Method == http.MethodGet {
		retry = freshURL(r.URL.RequestURI())
	}
	a.renderStatus(w, r, status, "error.html", title, map[string]any{"Err": msg, "Tech": tech, "Back": back, "Retry": retry})
}

// noSuchPage answers an address Imperium does not have, also a mistyped one and one that only takes a form.
func (a *App) noSuchPage(w http.ResponseWriter, r *http.Request) {
	a.failPage(w, r, http.StatusNotFound, a.Tr(r, "err.h.title"), a.Tr(r, "err.h.no_address"), "", "/")
}

// healthLine is the one line a tile or a card says about an app: "Working", "Under maintenance",
// "Offline since 01:30", "Not checked yet". The latency and the raw error go into the tooltip (healthTip).
func healthLine(l string, h Health) string {
	switch {
	case h.Status == "maint":
		return tl(l, "status.maint")
	case !h.Known:
		return tl(l, "health.unknown")
	case h.Stuck:
		return tl(l, "health.stuck")
	case h.OK:
		return tl(l, "health.ok")
	case !h.DownSince.IsZero():
		return fmt.Sprintf(tl(l, "health.down_since"), clockOf(h.DownSince))
	}
	return tl(l, "health.down")
}

// healthDot is the colour class of the dot beside an app.
func healthDot(h Health) string {
	switch {
	case h.Status == "maint" || h.Stuck:
		return "maint"
	case h.OK:
		return "ok"
	case h.Known:
		return "bad"
	}
	return ""
}

// healthTip is the tooltip of a tile: the latency when it works, the raw reason when it does not.
func healthTip(l string, h Health) string {
	if !h.Known {
		return ""
	}
	if h.OK {
		tip := fmt.Sprintf("%d ms", h.Latency.Milliseconds())
		if h.Version != "" {
			tip += " · " + versionLabel(l, h.Version)
		}
		return tip
	}
	return h.Detail
}

// clockOf is "01:30" for a time today (UTC, as the rest of the server-side text) and "26 Dec 01:30" before that.
func clockOf(t time.Time) string {
	t = t.UTC()
	if t.Format("2006-01-02") == time.Now().UTC().Format("2006-01-02") {
		return t.Format("15:04") + " UTC"
	}
	return t.Format("2006-01-02 15:04") + " UTC"
}

// storeHealth keeps the newest health of an app and remembers since when it has been down.
func (a *App) storeHealth(h Health) {
	if prev, ok := a.health[h.Slug]; ok && prev.At.After(h.At) {
		return // a check that began later has already answered
	}
	if h.Known && !h.OK && h.Status != "maint" {
		if prev, ok := a.health[h.Slug]; ok && prev.Known && !prev.OK && !prev.DownSince.IsZero() {
			h.DownSince = prev.DownSince
		} else if h.DownSince.IsZero() {
			h.DownSince = h.At
		}
	}
	a.health[h.Slug] = h
}
