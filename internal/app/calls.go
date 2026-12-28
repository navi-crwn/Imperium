package app

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/navi-crwn/imperium/internal/db"
	"github.com/navi-crwn/imperium/internal/hopproto"
)

// Every signed call to HOP ID or an app goes through send, which decides how long to wait. All reads of one page
// share one deadline, so a page is there after about waits.read at the latest, with whatever has arrived. An action
// (a POST or PUT) waits longer. An app that let a read run out is left alone for a short while: pages opened in
// that time say so at once.

// waits are the time limits; they live on App so a test can shorten them.
type waits struct {
	read  time.Duration // all reads of one page together
	act   time.Duration // one action
	image time.Duration // the picture of a feedback report
	bulk  time.Duration // one bulk action over many rows; the rest is reported as not sent
	back  time.Duration // a read outside any page (the watcher, the registry refresh)
	quiet time.Duration // how long an app that did not answer is not asked again
}

var defaultWaits = waits{read: 5 * time.Second, act: 20 * time.Second, image: 15 * time.Second, bulk: 60 * time.Second, back: 15 * time.Second, quiet: 30 * time.Second}

// pageWait travels in the request's context. deadline is zero while an action is handled: each read before the
// action then gets waits.read of its own.
type pageWait struct {
	deadline time.Time
	fresh    bool // ask even an app that has just been silent
}

// withWait starts the clock for a request. What an action does must not stop halfway because the browser went away,
// so its context no longer follows the connection.
func (a *App) withWait(r *http.Request) *http.Request {
	ctx, pw := r.Context(), &pageWait{fresh: true}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		pw.deadline, pw.fresh = time.Now().Add(a.wait.read), r.URL.Query().Get("refresh") == "1"
	} else {
		ctx = context.WithoutCancel(ctx)
	}
	return r.WithContext(context.WithValue(ctx, ctxWait, pw))
}

var errQuiet = &hopproto.NoAnswerError{Err: errors.New("no answer a moment ago, so it was not asked again yet")}

// tooSoon says a page should not ask this app (or this part of it) now, because it was silent a moment ago.
func (a *App) tooSoon(ctx context.Context, slug, path string) bool {
	pw, ok := ctx.Value(ctxWait).(*pageWait)
	return ok && !pw.fresh && a.quiet.has(slug, path)
}

// within gives ctx a time limit that never goes past the end of the page's time.
func within(ctx context.Context, limit time.Duration) (context.Context, context.CancelFunc) {
	if pw, ok := ctx.Value(ctxWait).(*pageWait); ok && !pw.deadline.IsZero() {
		limit = min(limit, time.Until(pw.deadline))
	}
	return context.WithTimeout(ctx, limit)
}

// send makes one signed call with the time limit that fits it.
func (a *App) send(ctx context.Context, s *db.Session, to hopproto.App, method, path string, body any) (*hopproto.Envelope, error) {
	if a.tooSoon(ctx, to.Slug, path) {
		return nil, errQuiet
	}
	limit := a.wait.back
	if method != http.MethodGet {
		limit = a.wait.act
	} else if ctx.Value(ctxWait) != nil {
		limit = a.wait.read
	}
	ctx, cancel := within(ctx, limit)
	defer cancel()
	start := time.Now()
	env, err := a.hop.Call(ctx, to, actorOf(s), method, path, body)
	var na *hopproto.NoAnswerError
	switch {
	case !errors.As(err, &na):
		a.quiet.answered(to.Slug, path)
	case na.TimedOut() && time.Since(start) >= a.wait.read/2: // a call at the very end of a page's time proves nothing
		if a.quiet.silent(to.Slug, path, start, a.wait.quiet) {
			go a.askAgain(to.Slug)
		}
	}
	if env != nil && s != nil && !seesAddresses(s) {
		env.Data = withoutAddresses(env.Data)
	}
	return env, err
}

// askAgain looks at the health of an app whose answer did not come. One slow page of a working app is then the only
// thing left alone, and the app's tile shows the right state.
func (a *App) askAgain(slug string) {
	ctx, cancel := context.WithTimeout(context.Background(), a.wait.read)
	defer cancel()
	ap, ok := a.source(ctx, slug)
	if !ok {
		return
	}
	if h, ok := a.probe(ctx, nil, *ap); ok {
		a.mu.Lock()
		a.storeHealth(h)
		a.mu.Unlock()
	}
}

// quietApps remembers which apps, and which parts of an app, let a call run out.
type quietApps struct {
	mu    sync.Mutex
	until map[string]time.Time // "pixelhop" for the whole app, "pixelhop content" for one part
	last  map[string]time.Time // the last answer of an app, good or bad
}

// callPart is what a path asks for: "/content/link/9?x" is "content", "/x/ip" is "x/ip".
func callPart(path string) string {
	path, _, _ = strings.Cut(strings.TrimPrefix(path, "/"), "?")
	if strings.HasPrefix(path, "x/") {
		return path
	}
	part, _, _ := strings.Cut(path, "/")
	return part
}

func (q *quietApps) has(slug, path string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	now := time.Now()
	return now.Before(q.until[slug]) || now.Before(q.until[slug+" "+callPart(path)])
}

func (q *quietApps) answered(slug, path string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.last == nil {
		q.last = map[string]time.Time{}
	}
	q.last[slug] = time.Now()
	delete(q.until, slug)
	delete(q.until, slug+" "+callPart(path))
}

// silent notes a call that ran out. The whole app counts as silent unless it answered something else in the
// meantime; true means it was not known to be silent before.
func (q *quietApps) silent(slug, path string, start time.Time, d time.Duration) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.until == nil {
		q.until = map[string]time.Time{}
	}
	now := time.Now()
	q.until[slug+" "+callPart(path)] = now.Add(d)
	if q.last[slug].After(start) {
		return false
	}
	known := now.Before(q.until[slug])
	q.until[slug] = now.Add(d)
	return !known
}

// mayHaveRun says an action got no answer after it was sent, so nobody knows whether it was carried out.
func mayHaveRun(err error) bool {
	var na *hopproto.NoAnswerError
	return errors.As(err, &na) && na.Sent
}

// noAnswer says the app gave no answer at all, whether the request left or not.
func noAnswer(err error) bool {
	var na *hopproto.NoAnswerError
	return errors.As(err, &na)
}

// flashFail tells how an action failed. check is the page that shows what is true now; it is offered as a link when
// the action may have been carried out.
func (a *App) flashFail(w http.ResponseWriter, r *http.Request, app string, err error, check string) {
	msg, unsure := a.failMessage(r, app, err)
	if unsure {
		a.flashCheck(w, msg, check)
		return
	}
	a.flashError(w, msg)
}

// failMessage is the sentence for a failed action, and whether it may have run, all of it or a part.
func (a *App) failMessage(r *http.Request, app string, err error) (msg string, unsure bool) {
	if mayHaveRun(err) {
		return fmt.Sprintf(a.Tr(r, "act.unsure"), app), true
	}
	var ae *hopproto.APIError
	return a.failedText(a.langOf(r), app, err), !noAnswer(err) && (!errors.As(err, &ae) || ae.Status >= 500)
}

// failedText is the sentence for an action that did not go through.
func (a *App) failedText(l, app string, err error) string {
	if noAnswer(err) {
		return fmt.Sprintf(tl(l, "act.not_sent"), app)
	}
	return tl(l, "action.failed") + ": " + actText(l, app, err)
}

// flashNotSent is for a read that failed before the action: nothing was sent, so nothing changed.
func (a *App) flashNotSent(w http.ResponseWriter, r *http.Request, app string, err error) {
	if noAnswer(err) {
		a.flashError(w, fmt.Sprintf(a.Tr(r, "act.not_sent"), app))
		return
	}
	a.flashError(w, a.failedText(a.langOf(r), app, err))
}

// flashCheck is flashError with a link to the page that shows the outcome.
func (a *App) flashCheck(w http.ResponseWriter, msg, check string) {
	a.flashError(w, msg)
	http.SetCookie(w, &http.Cookie{Name: "imp_check", Value: hex.EncodeToString([]byte(freshURL(check))), Path: "/", MaxAge: 60, HttpOnly: true, Secure: a.cfg.Secure, SameSite: http.SameSiteLaxMode})
}

// freshURL is a local page that asks its app again even if the app was silent a moment ago.
func freshURL(path string) string {
	u, err := url.Parse(safeNext(path))
	if err != nil {
		return "/"
	}
	q := u.Query()
	q.Set("refresh", "1")
	u.RawQuery = q.Encode()
	return u.String()
}

// bulkRun carries one action over many rows. It stops at the first row that gets no answer and when the time for
// the whole run is up: waiting out every row of a silent app would take minutes, and the reader would never learn
// what happened. The rest is reported as not sent.
type bulkRun struct {
	done, failed, skipped, unsure int
	left                          []string // the rows that were not sent
	until                         time.Time
	stopped                       bool
	originals                     []string     // after a takedown: the notes the removed copies were made from (noteTakedown)
	closing                       *atomic.Bool // the server is being restarted
}

func (a *App) newBulk() *bulkRun {
	return &bulkRun{until: time.Now().Add(a.wait.bulk), closing: &a.closing}
}

// next says whether the next row is still sent; otherwise it is kept as left.
func (b *bulkRun) next(id string) bool {
	if b.stopped || b.closing.Load() || time.Now().After(b.until) {
		b.stopped = true
		b.left = append(b.left, id)
		return false
	}
	return true
}

// sent counts the outcome of a row's action.
func (b *bulkRun) sent(err error) {
	switch {
	case err == nil:
		b.done++
	case mayHaveRun(err):
		b.unsure++
	default:
		b.failed++
	}
	b.stopped = b.stopped || noAnswer(err)
}

func (b *bulkRun) original(address string) {
	if address != "" && !contains(b.originals, address) {
		b.originals = append(b.originals, address)
	}
}

// notSent counts a row whose own check failed before anything was sent.
func (b *bulkRun) notSent(err error) {
	b.failed++
	b.stopped = b.stopped || noAnswer(err)
}

// Stop ends the bulk actions that are running after their current row; the server is about to close.
func (a *App) Stop() { a.closing.Store(true) }

// bulkSummary puts the result of a bulk action on the next page. A run that stopped early also gets a line in the
// activity log with the rows it did not send: the reader may have left before this page.
func (a *App) bulkSummary(w http.ResponseWriter, r *http.Request, b *bulkRun, app, action, check string) {
	if len(b.left) > 0 {
		s := current(r)
		a.db.AddAudit(r.Context(), &db.Audit{ActorSub: s.Sub, ActorName: s.Username, IP: clientIP(r), App: app, Action: "bulk.stopped",
			Detail: map[string]any{"action": action, "done": b.done, "failed": b.failed, "skipped": b.skipped, "no_answer": b.unsure, "left": b.left}, OK: false})
	}
	msg := fmt.Sprintf(a.Tr(r, "bulk.summary"), b.done, b.skipped)
	if b.failed > 0 || b.unsure > 0 || len(b.left) > 0 {
		msg = fmt.Sprintf(a.Tr(r, "bulk.summary_failed"), b.done, b.failed, b.skipped)
	}
	if b.unsure > 0 {
		msg += " " + fmt.Sprintf(a.Tr(r, "bulk.unsure"), b.unsure)
	}
	if len(b.left) > 0 {
		msg += " " + fmt.Sprintf(a.Tr(r, "bulk.left"), len(b.left))
	}
	msg = a.doneText(r, msg, b.originals...)
	switch {
	case b.unsure > 0 || len(b.left) > 0:
		a.flashCheck(w, msg, check)
	case b.failed > 0:
		a.flashError(w, msg)
	default:
		a.flash(w, msg)
	}
}
