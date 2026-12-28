package app

import (
	"net/url"
	"slices"
	"strings"
	"testing"
)

// PixelHop has no watch list and does not read an end date, so neither is offered there; a manifest that names the
// actions decides.
func TestExtensionActionsFollowTheApp(t *testing.T) {
	for name, tc := range map[string]struct {
		slug  string
		acts  map[string][]string
		want  []string
		until bool
	}{
		"LinkHop":           {"linkhop", nil, []string{"ban", "unban", "unwatch"}, true},
		"PixelHop today":    {"pixelhop", nil, []string{"ban", "unban"}, false},
		"PixelHop, dates":   {"pixelhop", map[string][]string{"ip": {"ban", "unban", "ban_until"}}, []string{"ban", "unban"}, true},
		"names one only":    {"newhop", map[string][]string{"ip": {"ban", "zap"}}, []string{"ban"}, false},
		"names other parts": {"linkhop", map[string][]string{"user": {"suspend"}}, []string{"ban", "unban", "unwatch"}, true},
	} {
		m := &Manifest{Actions: tc.acts}
		if got, until := extActionsOf(tc.slug, m, "ip"); !slices.Equal(got, tc.want) || until != tc.until {
			t.Errorf("%s: %v, until=%v", name, got, until)
		}
	}
	e := newAnnEnv(t, "owner")
	chattyApp(t, e)
	_, page := e.get(t, "/apps/pixelhop/x/ip")
	if !strings.Contains(page, `name="p_ip"`) || strings.Contains(page, `name="p_expires_at"`) || strings.Contains(page, `value="unwatch"`) {
		t.Error("the PixelHop page offers what PixelHop does not do")
	}
	_, loc, _ := e.post(t, "/apps/pixelhop/x/ip/actions", url.Values{"action": {"ban"}, "p_ip": {"203.0.113.4"}, "p_expires_at": {"2027-01-01"}, "reason": {"scan"}, "ack": {"yes"}})
	if _, page := e.get(t, loc); !strings.Contains(page, "PixelHop does not know this action") {
		t.Error("an end date that PixelHop ignores was sent")
	}
}
