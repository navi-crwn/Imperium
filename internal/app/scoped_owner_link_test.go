package app

import (
	"strings"
	"testing"
)

// admin:<app> may not open /users/<id>, so content lists must not link the owner there.
func TestScopedAdminGetsNoOwnerLinks(t *testing.T) {
	hop := newFakeHop(t)
	_, srv := newApp(t, hop)
	defer srv.Close()
	pages := []string{"/apps/pixelhop", "/apps/pixelhop/content", "/content"}
	links := func(roles ...string) map[string]bool {
		hop.ticket = scopedTicket("27", "dewi", roles...)
		c := client(t)
		body(login(t, c, srv))
		out := map[string]bool{}
		for _, p := range pages {
			res, _ := c.Get(srv.URL + p)
			out[p] = strings.Contains(body(res), `href="/users/`)
		}
		return out
	}
	for p, has := range links("admin:pixelhop") {
		if has {
			t.Errorf("admin:pixelhop GET %s links to a person's page it cannot open", p)
		}
	}
	any := false
	for _, has := range links("admin") {
		any = any || has
	}
	if !any {
		t.Fatal("admin lost the owner links on content pages")
	}
}
