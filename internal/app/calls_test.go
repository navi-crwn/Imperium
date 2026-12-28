package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func onPixelHop(hop *fakeHop, r *http.Request) bool { return "http://"+r.Host == hop.px.URL }

// waitEnv is a signed-in reader with short time limits and a filled registry.
func waitEnv(t *testing.T, roles ...string) *annEnv {
	t.Helper()
	e := newAnnEnv(t, roles...)
	waitRegistrySynced(t, e.a, e.hop)
	e.a.wait.read, e.a.wait.act, e.a.wait.quiet = 400*time.Millisecond, 600*time.Millisecond, time.Minute
	return e
}

func (e *annEnv) timed(t *testing.T, path string) (time.Duration, int, string) {
	t.Helper()
	start := time.Now()
	code, page := e.get(t, path)
	return time.Since(start), code, page
}

// No page waits longer than its one time limit, whoever hangs, and each says who gave no answer.
func TestPagesGiveUpOnAHangingApp(t *testing.T) {
	for _, c := range []struct{ name, path, says string }{
		{"content", "/content", "Could not be read: LinkHop, PixelHop."},
		{"reports", "/reports", "Could not be read: LinkHop, PixelHop."},
		{"search", "/search?q=rani", "Could not be read: LinkHop, PixelHop."},
		{"person", "/users/26?tab=content", "PixelHop did not answer in time"},
		{"app", "/apps/pixelhop", "PixelHop did not answer in time"},
		{"app content", "/apps/pixelhop/content", "PixelHop did not answer in time"},
		{"app settings", "/apps/pixelhop/settings", "PixelHop did not answer in time"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := waitEnv(t, "owner")
			e.hop.hangOn(func(r *http.Request) bool { return onPixelHop(e.hop, r) })
			defer e.hop.hangOn(nil)
			took, _, page := e.timed(t, c.path)
			if took > 1500*time.Millisecond {
				t.Errorf("%s took %s", c.path, took)
			}
			if !strings.Contains(page, c.says) {
				t.Errorf("%s does not say %q", c.path, c.says)
			}
			if strings.Contains(page, "Nothing here") || strings.Contains(page, `class="flash err">context deadline`) {
				t.Errorf("%s says there is nothing, or shows the raw error", c.path)
			}
		})
	}
}

// The merged list shows what the other apps have.
func TestContentShowsWhatItHas(t *testing.T) {
	e := newSearchEnv(t, "owner")
	e.a.wait.read = 400 * time.Millisecond
	e.hop.hangOn(func(r *http.Request) bool { return onPixelHop(e.hop, r) })
	defer e.hop.hangOn(nil)
	_, page := e.get(t, "/content")
	if !strings.Contains(page, "/promo-spam") || !strings.Contains(page, "Could not be read: PixelHop.") {
		t.Error("Content should list LinkHop's items and name PixelHop")
	}
}

// An app that was silent a moment ago is not asked again by the next page; "Try again" and an action do ask.
func TestASilentAppIsLeftAloneForAWhile(t *testing.T) {
	e := waitEnv(t, "owner")
	var asked atomic.Int32
	e.hop.hangOn(func(r *http.Request) bool {
		if onPixelHop(e.hop, r) {
			asked.Add(1)
			return true
		}
		return false
	})
	e.get(t, "/apps/pixelhop/content")
	time.Sleep(600 * time.Millisecond) // the background look at its health has run out too
	n := asked.Load()
	took, code, page := e.timed(t, "/apps/pixelhop/content")
	if took > 200*time.Millisecond || asked.Load() != n {
		t.Errorf("the next page waited again: %s, %d more calls", took, asked.Load()-n)
	}
	if code != http.StatusBadGateway || !strings.Contains(page, `href="/apps/pixelhop/content?refresh=1"`) {
		t.Errorf("no way to ask again: %d", code)
	}
	e.hop.hangOn(nil)
	if code, page := e.get(t, "/apps/pixelhop/content?refresh=1"); code != 200 || !strings.Contains(page, "cat.jpg") {
		t.Errorf("asking again: %d", code)
	}
	if code, _ := e.get(t, "/apps/pixelhop/content"); code != 200 {
		t.Errorf("an answer does not end the pause: %d", code)
	}
}

// One slow page of a working app does not silence the rest of the app.
func TestOneSlowPartDoesNotSilenceTheApp(t *testing.T) {
	e := waitEnv(t, "owner")
	e.hop.hangOn(func(r *http.Request) bool { return onPixelHop(e.hop, r) && strings.HasSuffix(r.URL.Path, "/settings") })
	defer e.hop.hangOn(nil)
	e.get(t, "/apps/pixelhop/settings")
	deadline := time.Now().Add(3 * time.Second)
	for e.a.quiet.has("pixelhop", "/content") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if code, page := e.get(t, "/apps/pixelhop/content"); code != 200 || !strings.Contains(page, "cat.jpg") {
		t.Errorf("content of an app with one slow page: %d", code)
	}
	if took, _, _ := e.timed(t, "/apps/pixelhop/settings"); took > 200*time.Millisecond {
		t.Errorf("the slow page is waited for again: %s", took)
	}
}

// An action that ran out may have been carried out: the page says so, links to the person, and the log does not call it
// a failure. HOP ID did carry it out here.
func TestAnActionThatRunsOutIsNotCalledFailed(t *testing.T) {
	e := waitEnv(t, "owner")
	e.hop.hangOn(func(r *http.Request) bool { return r.Method == http.MethodPost })
	_, loc, _ := e.post(t, "/users/26/actions", url.Values{"action": {"suspend"}, "reason": {"spam"}, "ack": {"yes"}})
	e.hop.hangOn(nil)
	_, page := e.get(t, loc)
	if !strings.Contains(page, "It may have been carried out") || !strings.Contains(page, `href="/users/26?refresh=1">Check now</a>`) {
		t.Errorf("after a suspend without an answer: %s", loc)
	}
	if len(e.hop.actions) != 1 {
		t.Errorf("sent %d actions, want the one", len(e.hop.actions))
	}
	if _, page := e.get(t, loc); strings.Contains(page, "Check now") {
		t.Error("the message comes back on the next page")
	}
	if _, log := e.get(t, "/audit"); !strings.Contains(log, ">No answer</span>") {
		t.Error("the activity log should say that there was no answer")
	}
}

// When the check before the action fails nothing was sent, and the reader is told that.
func TestAnActionThatWasNeverSentSaysSo(t *testing.T) {
	e := waitEnv(t, "owner")
	e.hop.hangOn(func(r *http.Request) bool { return strings.HasSuffix(r.URL.Path, "/users/26") })
	_, loc, _ := e.post(t, "/users/26/actions", url.Values{"action": {"suspend"}, "reason": {"spam"}, "ack": {"yes"}})
	e.hop.hangOn(nil)
	if _, page := e.get(t, loc); !strings.Contains(page, "nothing was changed") || strings.Contains(page, "Check now") {
		t.Error("the page should say that nothing was changed")
	}
	if len(e.hop.actions) != 0 {
		t.Errorf("sent %d actions", len(e.hop.actions))
	}
}

// bulkImages posts a bulk hide of four pictures.
func bulkImages(ctx context.Context, e *annEnv) (*http.Response, error) {
	v := url.Values{"type": {"image"}, "action": {"hide"}, "reason": {"spam"}, "ack": {"yes"}, "confirm": {"yes"}, "pick": {"a", "b", "c", "d"}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, e.srv.URL+"/apps/pixelhop/content/actions", strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return e.noFollow().Do(req)
}

// auditTargets lists the targets of the content actions in the log, oldest first.
func auditTargets(t *testing.T, e *annEnv) (targets string, stopped map[string]any) {
	t.Helper()
	rows, err := e.a.db.Audits(t.Context(), 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		switch r.Action {
		case "image.hide":
			targets = r.Target + targets
		case "bulk.stopped":
			stopped = r.Detail
		}
	}
	return targets, stopped
}

// A bulk action stops at the first row without an answer; the page and the log say which rows were not sent.
func TestBulkStopsAtASilentApp(t *testing.T) {
	e := waitEnv(t, "owner")
	e.hop.pxmux.HandleFunc("POST /hop/content/image/{id}/actions", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"data":{}}`))
	})
	var posts atomic.Int32
	e.hop.hangOn(func(r *http.Request) bool {
		return r.Method == http.MethodPost && onPixelHop(e.hop, r) && posts.Add(1) >= 2
	})
	defer e.hop.hangOn(nil)
	start := time.Now()
	res, err := bulkImages(t.Context(), e)
	if err != nil || res.StatusCode != http.StatusFound || time.Since(start) > 2*time.Second {
		t.Fatalf("bulk: %v %v after %s", err, res, time.Since(start))
	}
	body(res)
	e.hop.hangOn(nil)
	_, page := e.get(t, res.Header.Get("Location"))
	for _, want := range []string{"may have been carried out: 1.", "not sent: 2.", "Check now"} {
		if !strings.Contains(page, want) {
			t.Errorf("the summary does not say %q", want)
		}
	}
	if n := posts.Load(); n != 2 {
		t.Errorf("%d rows were sent, want 2", n)
	}
	if targets, stopped := auditTargets(t, e); targets != "ab" || len(anyList(stopped["left"])) != 2 {
		t.Errorf("the log has rows %q and the stop %v", targets, stopped)
	}
}

func anyList(v any) []any { l, _ := v.([]any); return l }

// The admin closes the tab in the middle of a bulk action: it goes on, and every row has its line in the log.
func TestBulkGoesOnAndIsLoggedWhenTheTabCloses(t *testing.T) {
	e := waitEnv(t, "owner")
	ctx, leave := context.WithCancel(t.Context())
	defer leave()
	var posts atomic.Int32
	e.hop.pxmux.HandleFunc("POST /hop/content/image/{id}/actions", func(w http.ResponseWriter, r *http.Request) {
		if posts.Add(1) == 2 {
			leave()
			time.Sleep(100 * time.Millisecond) // the server notices that the browser is gone
		}
		_, _ = w.Write([]byte(`{"ok":true,"data":{}}`))
	})
	if res, err := bulkImages(ctx, e); err == nil {
		body(res)
	}
	deadline := time.Now().Add(3 * time.Second)
	targets, _ := auditTargets(t, e)
	for targets != "abcd" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		targets, _ = auditTargets(t, e)
	}
	if targets != "abcd" || posts.Load() != 4 {
		t.Errorf("carried out %d rows, the log has %q", posts.Load(), targets)
	}
}

// A restart ends a bulk action after its current row, and the log says where.
func TestBulkStopsForARestart(t *testing.T) {
	e := waitEnv(t, "owner")
	e.hop.pxmux.HandleFunc("POST /hop/content/image/{id}/actions", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") == "b" {
			e.a.Stop()
		}
		_, _ = w.Write([]byte(`{"ok":true,"data":{}}`))
	})
	res, err := bulkImages(t.Context(), e)
	if err != nil {
		t.Fatal(err)
	}
	body(res)
	if targets, stopped := auditTargets(t, e); targets != "ab" || len(anyList(stopped["left"])) != 2 {
		t.Errorf("the log has rows %q and the stop %v", targets, stopped)
	}
}

// Many readers of every role at once share the caches: the race detector watches, and nobody sees another role's page.
func TestParallelPagesOfEveryRole(t *testing.T) {
	hop := newFakeHop(t)
	a, srv := newApp(t, hop)
	defer srv.Close()
	a.wait.read, a.wait.quiet = 300*time.Millisecond, 50*time.Millisecond
	type reader struct {
		role string
		c    *http.Client
	}
	var readers []reader
	for i, role := range []string{"owner", "admin", "moderator", "support", "admin:pixelhop", "admin:linkhop"} {
		hop.ticket = scopedTicket(string(rune('1'+i)), "reader"+string(rune('a'+i)), role)
		c := client(t)
		body(login(t, c, srv))
		readers = append(readers, reader{role, c})
	}
	waitRegistrySynced(t, a, hop)
	var flip atomic.Int32
	hop.hangOn(func(r *http.Request) bool { return onPixelHop(hop, r) && flip.Add(1)%5 == 0 })
	defer hop.hangOn(nil)
	var wg sync.WaitGroup
	for _, rd := range readers {
		for _, path := range []string{"/", "/content", "/reports", "/search?q=rani", "/apps", "/settings", "/users/26?tab=content"} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range 2 {
					res, err := rd.c.Get(srv.URL + path)
					if err != nil {
						t.Error(err)
						return
					}
					b := body(res)
					if res.StatusCode == http.StatusInternalServerError {
						t.Errorf("%s as %s: 500", path, rd.role)
					}
					if strings.HasPrefix(rd.role, "admin:") && strings.Contains(b, `href="/users/26"`) {
						t.Errorf("%s as %s links to a person's page", path, rd.role)
					}
				}
			}()
		}
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for range 5 {
			a.probeAndAlert(t.Context())
		}
	}()
	wg.Wait()
}

// telegram stands in for the bot. sent waits until n messages are there (and a moment for one too many).
func telegram(t *testing.T, a *App) (sent func(n int) []string) {
	t.Helper()
	var mu sync.Mutex
	var got []string
	tg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		mu.Lock()
		got = append(got, r.FormValue("text"))
		mu.Unlock()
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(tg.Close)
	a.cfg.TelegramToken, a.cfg.TelegramChat, a.cfg.TelegramAPI = "tok", "42", tg.URL
	snap := func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), got...) }
	return func(n int) []string {
		for deadline := time.Now().Add(3 * time.Second); len(snap()) < n && time.Now().Before(deadline); {
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(50 * time.Millisecond)
		return snap()
	}
}

// The watcher alerts even when a page noticed the change first, once per change.
func TestWatcherAlertsWhenAPageSawItFirst(t *testing.T) {
	e := waitEnv(t, "owner")
	sent := telegram(t, e.a)
	e.a.probeAndAlert(t.Context())
	e.hop.hangOn(func(r *http.Request) bool { return onPixelHop(e.hop, r) })
	e.get(t, "/")
	e.a.probeAndAlert(t.Context())
	e.a.probeAndAlert(t.Context())
	if s := sent(1); len(s) != 1 || !strings.Contains(s[0], "🔴 PixelHop") {
		t.Fatalf("alerts: %q", s)
	}
	e.hop.hangOn(nil)
	e.get(t, "/?refresh=1")
	e.a.probeAndAlert(t.Context())
	if s := sent(2); len(s) != 2 || !strings.Contains(s[1], "🟢 PixelHop") {
		t.Fatalf("alerts: %q", s)
	}
}

// queue "stale": shown on Today and Apps, told once, and told again only when it is over. PixelHop does not send the
// field and stays quiet.
func TestStoppedBackgroundJobsAreShownAndToldOnce(t *testing.T) {
	e := waitEnv(t, "owner")
	sent := telegram(t, e.a)
	var queue atomic.Value
	queue.Store("stale")
	health := func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"data":{"db":"ok","version":"1","queue":"` + queue.Load().(string) + `"}}`))
	}
	e.hop.queueHealth.Store(&health)
	e.a.probeAndAlert(t.Context())
	if s := sent(0); len(s) != 0 {
		t.Fatalf("told after one check: %q", s)
	}
	for range 4 {
		e.a.probeAndAlert(t.Context())
	}
	told := sent(1)
	if all := strings.Join(told, "\n"); strings.Count(all, "🟠 HOP ID") != 1 || strings.Contains(all, "PixelHop") {
		t.Fatalf("alerts: %q", told)
	}
	for _, path := range []string{"/", "/apps"} {
		if _, page := e.get(t, path); !strings.Contains(page, "Background jobs stopped") || strings.Contains(page, "All apps are working") {
			t.Errorf("%s does not show it", path)
		}
	}
	queue.Store("ok")
	e.a.probeAndAlert(t.Context())
	e.a.probeAndAlert(t.Context())
	if after := sent(len(told) + 1); strings.Count(strings.Join(after, "\n"), "🟢 HOP ID") != 1 {
		t.Fatalf("the end is not told once: %q", after)
	}
	if _, page := e.get(t, "/"); strings.Contains(page, "Background jobs") {
		t.Error("Today still shows it")
	}
}

// An app that is already down when Imperium starts (the server was rebooted) is told after the second check, once. After
// a restart in the middle of an outage it is not told again, but its end is.
func TestWatcherTellsWhatWasDownBeforeItStarted(t *testing.T) {
	e := waitEnv(t, "owner")
	sent := telegram(t, e.a)
	e.hop.hangOn(func(r *http.Request) bool { return onPixelHop(e.hop, r) })
	restart := func() { e.a.watched, e.a.failed = map[string]bool{}, map[string]int{} }
	e.a.probeAndAlert(t.Context())
	if s := sent(0); len(s) != 0 {
		t.Fatalf("told while the app may still be starting: %q", s)
	}
	e.a.probeAndAlert(t.Context())
	e.a.probeAndAlert(t.Context())
	if s := sent(1); len(s) != 1 || !strings.Contains(s[0], "🔴 PixelHop") {
		t.Fatalf("alerts: %q", s)
	}
	restart()
	e.a.probeAndAlert(t.Context())
	e.a.probeAndAlert(t.Context())
	if s := sent(1); len(s) != 1 {
		t.Fatalf("told again after a restart: %q", s)
	}
	restart()
	e.hop.hangOn(nil)
	e.a.probeAndAlert(t.Context())
	restart()
	e.a.probeAndAlert(t.Context())
	if s := sent(2); len(s) != 2 || !strings.Contains(s[1], "🟢 PixelHop") {
		t.Fatalf("the end: %q", s)
	}
}

// One check without an answer is no outage: nothing is told, neither the fault nor its end. The messages are in the
// language of the installation.
func TestWatcherWaitsForASecondFailedCheck(t *testing.T) {
	e := waitEnv(t, "owner")
	e.a.cfg.Lang = "de"
	sent := telegram(t, e.a)
	down := func(yes bool) {
		if yes {
			e.hop.hangOn(func(r *http.Request) bool { return onPixelHop(e.hop, r) })
		} else {
			e.hop.hangOn(nil)
		}
		e.a.probeAndAlert(t.Context())
	}
	for range 3 { // up, one failed check, up again
		down(false)
		down(true)
	}
	down(false)
	if s := sent(0); len(s) != 0 {
		t.Fatalf("told about single failed checks: %q", s)
	}
	down(true)
	down(true)
	down(false)
	if s := sent(2); len(s) != 2 || !strings.Contains(s[0], "🔴 PixelHop funktioniert nicht") || !strings.Contains(s[1], "🟢 PixelHop funktioniert wieder") {
		t.Fatalf("alerts: %q", s)
	}
}
