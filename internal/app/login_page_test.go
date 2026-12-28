package app

import (
	"net/http"
	"strings"
	"testing"
)

// The sign-in page is read by people who are not signed in: it promises only what this install does.
func TestLoginPageSaysWhatThisInstallDoes(t *testing.T) {
	app, srv := newApp(t, newFakeHop(t))
	defer srv.Close()
	app.cfg.Version = "v9.8.7"
	page := func() string {
		res, err := http.Get(srv.URL + "/login")
		if err != nil {
			t.Fatal(err)
		}
		return body(res)
	}
	p := page()
	if !strings.Contains(p, "2FA is required.") || !strings.Contains(p, "moderator or support role") {
		t.Error("the page does not say who may sign in and that 2FA is needed")
	}
	if strings.Contains(p, "Tailscale") || strings.Contains(p, "9.8.7") {
		t.Error("the page names Tailscale on an install with one address, or shows the version")
	}
	app.cfg.RequireMFA, app.cfg.AltHost = false, "second.example.test"
	p = page()
	if strings.Contains(p, "2FA") {
		t.Error("the page asks for 2FA on an install that does not need it")
	}
	if !strings.Contains(p, "Tailscale") {
		t.Error("with two addresses the page names the one you came through")
	}
}
