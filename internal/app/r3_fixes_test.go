package app

import (
	"net/http"
	"strings"
	"testing"
)

// IMP2-01: a sign-in, a sign-out and a registry sync that worked are written as done, not as failures,
// and the activity log says so in words.
func TestAuditMarksSuccessfulSessionEventsDone(t *testing.T) {
	hop := newFakeHop(t)
	a, srv := newApp(t, hop)
	defer srv.Close()
	hop.ticket = map[string]any{"sub": "1", "username": "boss", "name": "Boss", "email": "b@x", "roles": []string{"owner"}, "mfa": true, "status": "active"}
	c := client(t)
	body(login(t, c, srv))
	res, err := c.PostForm(srv.URL+"/apps/sync", nil)
	if err != nil {
		t.Fatal(err)
	}
	body(res)
	for _, act := range []string{"login", "apps.sync"} {
		if row := lastAudit(t, a, act); !row.OK {
			t.Errorf("%s audit row has OK=false, want true", act)
		}
	}
	page := mustGet(t, c, srv.URL+"/audit")
	if strings.Contains(page, `chip suspended">login`) {
		t.Error("a successful sign-in is still painted as a failure")
	}
	if !strings.Contains(page, tl("en", "audit.done")) {
		t.Errorf("the activity log does not say %q for a successful row", tl("en", "audit.done"))
	}
	res, err = c.PostForm(srv.URL+"/logout", nil)
	if err != nil {
		t.Fatal(err)
	}
	body(res)
	if row := lastAudit(t, a, "logout"); !row.OK {
		t.Error("logout audit row has OK=false, want true")
	}
}

// ownerApp signs an owner in and returns the client and the server, for the page tests below.
func ownerApp(t *testing.T) (*fakeHop, *App, *http.Client, string) {
	t.Helper()
	hop := newFakeHop(t)
	a, srv := newApp(t, hop)
	t.Cleanup(srv.Close)
	hop.ticket = map[string]any{"sub": "1", "username": "boss", "name": "Boss", "email": "b@x", "roles": []string{"owner"}, "mfa": true, "status": "active"}
	c := client(t)
	body(login(t, c, srv))
	return hop, a, c, srv.URL
}

// IMP2-02: Visit and Copy link sit in a cell of their own, not inside the clipped ("cut") title cell.
func TestVisitButtonsHaveTheirOwnColumn(t *testing.T) {
	_, _, c, base := ownerApp(t)
	page := mustGet(t, c, base+"/apps/pixelhop/content")
	i := strings.Index(page, `class="visit-links"`)
	if i < 0 {
		t.Fatal("no Visit / Copy link on the content row")
	}
	td := page[strings.LastIndex(page[:i], "<td"):i]
	if strings.Contains(td, "cut") {
		t.Fatalf("Visit / Copy link is inside a clipped cell: %s", td)
	}
	if !strings.Contains(td, "w-visit") {
		t.Fatalf("Visit / Copy link is not in its own column: %s", td)
	}
}

// IMP2-06: thousands follow the language: 1,532 in English, 1.532 in Indonesian.
func TestNumbersFollowTheLanguage(t *testing.T) {
	for l, want := range map[string]string{"en": "1,532", "id": "1.532", "de": "1.532", "ja": "1,532", "en ": "1,532"} {
		if got := humanIntL(strings.TrimSpace(l), 1532); got != want {
			t.Errorf("%s: %q, want %q", l, got, want)
		}
	}
	if got := humanIntL("en", 1234567); got != "1,234,567" {
		t.Errorf("en millions: %q", got)
	}
	if got := humanIntL("en", 999); got != "999" {
		t.Errorf("en small: %q", got)
	}
}
