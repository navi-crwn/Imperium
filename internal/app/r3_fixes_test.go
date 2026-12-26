package app

import (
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
