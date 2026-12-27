package app

import (
	"strings"
	"testing"
	"time"
)

// Today asks the apps and HOP ID at once under one deadline, so hung apps cannot hold it for the sum of every timeout.
func TestTodayAnswersWhileAppsHang(t *testing.T) {
	old := homeWait
	homeWait = 500 * time.Millisecond
	defer func() { homeWait = old }()
	hop := newFakeHop(t)
	_, srv := newApp(t, hop)
	defer srv.Close()
	hop.ticket = scopedTicket("1", "helena", "owner")
	c := client(t)
	body(login(t, c, srv))
	hop.stall.Store(true)
	defer hop.stall.Store(false)
	start := time.Now()
	res, err := c.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	b := body(res)
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("Today took %s with hung apps", took)
	}
	if res.StatusCode != 200 || !strings.Contains(b, "PixelHop") {
		t.Fatalf("Today: status %d, want the page with the app cards", res.StatusCode)
	}
}
