package app

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Saving after the session has ended: signing in leads back to the page with the form, not to the address of the
// action, and the reader hears that nothing was sent.
func TestSignInAfterAnEndedSessionOpensThePageAgain(t *testing.T) {
	e := newAnnEnv(t, "owner")
	if _, err := e.a.db.ExecContext(t.Context(), `DELETE FROM sessions`); err != nil {
		t.Fatal(err)
	}
	send := func(ref string) (string, string) {
		req, _ := http.NewRequest("POST", e.srv.URL+"/users/26/actions", strings.NewReader(url.Values{"action": {"suspend"}, "reason": {"spam"}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", e.srv.URL)
		if ref != "" {
			req.Header.Set("Referer", ref)
		}
		res, err := e.noFollow().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body(res)
		loc := res.Header.Get("Location")
		_, page := e.get(t, loc)
		return loc, page
	}
	loc, page := send(e.srv.URL + "/users/26?tab=sessions")
	if loc != "/login?next="+url.QueryEscape("/users/26?tab=sessions") || !strings.Contains(page, "nothing was sent") {
		t.Errorf("after an ended session: %s", loc)
	}
	for _, ref := range []string{"", "https://evil.example.test/x"} {
		if loc, _ := send(ref); loc != "/login?next=%2F" {
			t.Errorf("referer %q: %s", ref, loc)
		}
	}
	if len(e.hop.actions) != 0 {
		t.Error("the action was sent")
	}
	if _, loc := e.get(t, "/users/26"); loc == "" {
		t.Error("no page")
	}
}
