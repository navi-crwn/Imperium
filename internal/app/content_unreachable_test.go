package app

import (
	"strings"
	"testing"
)

// With every app down and no manifest in memory, Content says the apps could not be reached instead of "Nothing here".
func TestContentSaysWhenAppsAreDown(t *testing.T) {
	hop := newFakeHop(t)
	a, srv := newApp(t, hop)
	defer srv.Close()
	hop.ticket = scopedTicket("1", "helena", "owner")
	c := client(t)
	body(login(t, c, srv))
	hop.px.Close()
	hop.px.Listener.Close()
	a.manifests.Lock()
	for k := range a.manifests.m {
		delete(a.manifests.m, k)
	}
	a.manifests.Unlock()
	lh, err := a.db.App(t.Context(), "linkhop") // LinkHop shares the fake hub's server, so it is switched off instead
	if err != nil {
		t.Fatal(err)
	}
	lh.Status = "off"
	if err := a.db.UpsertApp(t.Context(), lh); err != nil {
		t.Fatal(err)
	}
	res, _ := c.Get(srv.URL + "/content")
	b := body(res)
	if res.StatusCode == 404 || strings.Contains(b, "Nothing here") {
		t.Fatalf("Content with PixelHop down: status %d, says there is nothing", res.StatusCode)
	}
}
