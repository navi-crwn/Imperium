package app

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/navi-crwn/imperium/internal/hopproto"
)

// A failed action says what happened in the reader's language, not the code the app sent.
func TestFailedActionsSpeakTheReadersLanguage(t *testing.T) {
	code := regexp.MustCompile(`[a-z]+_[a-z]+|http_\d|invalid character|%!|%s`)
	a := &App{}
	for _, l := range langOrder {
		seen := map[string]string{}
		for _, e := range []error{
			&hopproto.APIError{Status: 404, Code: "not_found", Message: "No such image."}, &hopproto.APIError{Status: 500, Code: "server_error"}, &hopproto.APIError{Status: 429, Code: "too_many"},
			&hopproto.APIError{Status: 422, Code: "bad_value"}, &hopproto.APIError{Status: 403, Code: "forbidden"}, &hopproto.APIError{Status: 409, Code: "something_new"},
			&hopproto.APIError{Status: 400, Code: "unknown_action", Message: `Unknown image action "x_y".`}, &hopproto.APIError{Status: 409, Code: "no_ip"}, &hopproto.APIError{Status: 403, Code: "owner_protected"},
			&hopproto.APIError{Status: 409, Code: "protected_account"}, &hopproto.APIError{Status: 401, Code: "bad_signature"}, &hopproto.APIError{Status: 405, Code: "http_405"},
		} {
			got := a.failedText(l, "PixelHop", e)
			if code.MatchString(got) {
				t.Errorf("%s, %v: %q", l, e, got)
			}
			if l != "en" && got == a.failedText("en", "PixelHop", e) {
				t.Errorf("%s, %v: still English", l, e)
			}
			seen[got] = e.Error()
		}
		if len(seen) < 11 {
			t.Errorf("%s: only %d different sentences", l, len(seen))
		}
		if got := a.failedText(l, "PixelHop", errors.New("bad_json: invalid character '<'")); code.MatchString(got) {
			t.Errorf("%s, unreadable answer: %q", l, got)
		}
	}
	// What the app says in words stays: it names the field.
	if got := a.failedText("de", "PixelHop", &hopproto.APIError{Status: 422, Code: "bad_value", Message: "guest_ttl_days must be a whole number, 0 or more."}); !strings.Contains(got, "guest_ttl_days must be") {
		t.Errorf("the app's reason is gone: %q", got)
	}
}

// An app that fails halfway may have done it: the message links to the page that shows what is true.
func TestAFaultInTheAppOffersToCheck(t *testing.T) {
	e := newAnnEnv(t, "owner")
	e.hop.failAction = "revoke_sessions"
	_, loc, _ := e.post(t, "/users/26/actions", url.Values{"action": {"revoke_sessions"}, "reason": {"lost phone"}, "ack": {"yes"}, "lang": {"en"}})
	_, page := e.get(t, loc)
	if strings.Contains(page, "server_error") || !strings.Contains(page, "HOP ID ran into a problem") || !strings.Contains(page, `href="/users/26?refresh=1&amp;tab=sessions">Check now</a>`) {
		t.Errorf("after a fault: %s", loc)
	}
	if _, log := e.get(t, "/audit"); !strings.Contains(log, "server_error") {
		t.Error("the activity log lost the code")
	}
}
