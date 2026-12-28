package app

import (
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/navi-crwn/imperium/internal/db"
)

// Saving sends and logs what the reader changed. Everything else may have been changed by somebody else since the
// page was opened.
func TestSettingsSaveOnlyWhatChanged(t *testing.T) {
	e := newAnnEnv(t, "owner")
	waitRegistrySynced(t, e.a, e.hop)
	var sent []map[string]any
	mb := "2500000"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/hop/manifest":
			_, _ = w.Write([]byte(`{"ok":true,"data":{"app":"pixelhop","settings_schema":[{"key":"read_only","type":"bool"}]}}`))
		case r.URL.Path == "/hop/settings" && r.Method == "PUT":
			b, _ := io.ReadAll(r.Body)
			var m map[string]any
			_ = json.Unmarshal(b, &m)
			sent = append(sent, m)
			_, _ = w.Write([]byte(`{"ok":true,"data":{}}`))
		case r.URL.Path == "/hop/settings":
			_, _ = w.Write([]byte(`{"ok":true,"data":[{"key":"read_only","type":"bool","value":false},{"key":"registration","type":"bool","value":true},
				{"key":"max_upload_mb","type":"int","value":` + mb + `},{"key":"ratio","type":"float","value":0.25},{"key":"announcement","type":"text","value":"\nHello\nworld"}]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	if err := e.a.db.UpsertApp(t.Context(), &db.App{Slug: "pixelhop", Name: "PixelHop", URL: srv.URL, Prefix: "/hop", Secret: "s3cret-that-is-long-enough-1234567890", Status: "active", Capabilities: []string{"admin_api"}}); err != nil {
		t.Fatal(err)
	}
	_, page := e.get(t, "/apps/pixelhop/settings")
	if !strings.Contains(page, `name="s_max_upload_mb" value="2500000"`) || strings.Contains(page, "e+06") {
		t.Error("a number of a million or more is not written out")
	}
	// the form as a browser sends it untouched
	form := func() url.Values {
		v := url.Values{"s_registration": {"1"}, "s_announcement": {"\r\nHello\r\nworld"}}
		for _, m := range regexp.MustCompile(`<input[^>]* name="([tos]_[^"]+)" value="([^"]*)"`).FindAllStringSubmatch(page, -1) {
			if !strings.Contains(m[0], "checkbox") {
				v.Set(m[1], html.UnescapeString(m[2]))
			}
		}
		return v
	}
	if form().Get("o_max_upload_mb") == "" {
		t.Fatal("the form lacks the values it was opened with")
	}
	_, loc, _ := e.post(t, "/apps/pixelhop/settings", form())
	if _, page := e.get(t, loc); len(sent) != 0 || !strings.Contains(page, "Nothing was changed") {
		t.Errorf("an untouched form was sent: %+v", sent)
	}
	v := form()
	v.Set("s_ratio", "0.5")
	v.Del("s_registration")
	e.post(t, "/apps/pixelhop/settings", v)
	if len(sent) != 1 || len(sent[0]) != 2 || sent[0]["ratio"] != "0.5" || sent[0]["registration"] != false {
		t.Errorf("sent %+v, want ratio and registration only", sent)
	}
	if _, detail, _ := auditCount(t, e.a, "settings.update"); len(detail["keys"].([]any)) != 2 {
		t.Errorf("the log names %v", detail["keys"])
	}
	// The activity log says what it was and what it is now.
	if _, page := e.get(t, "/audit"); !strings.Contains(page, "ratio: 0.25 → 0.5") && !strings.Contains(page, "Ratio: 0.25 → 0.5") || !strings.Contains(page, "Yes → No") && !strings.Contains(page, "On → Off") {
		t.Error("the activity log lacks the old and the new value")
	}

	// Somebody else set another value after the page was opened: theirs is not overwritten unseen.
	mb, sent = "300", nil
	v = form()
	v.Set("s_max_upload_mb", "50")
	_, loc, _ = e.post(t, "/apps/pixelhop/settings", v)
	if _, p := e.get(t, loc); len(sent) != 0 || !strings.Contains(p, "somebody else changed this") || !strings.Contains(p, ": 300.") {
		t.Errorf("another admin's value was overwritten: %+v", sent)
	}
	_, page = e.get(t, "/apps/pixelhop/settings") // opened again, it can be saved
	v = form()
	v.Set("s_max_upload_mb", "50")
	if e.post(t, "/apps/pixelhop/settings", v); len(sent) != 1 || sent[0]["max_upload_mb"] != "50" {
		t.Errorf("after opening the page again: %+v", sent)
	}
}

func TestNumbersAreWrittenInFull(t *testing.T) {
	for want, v := range map[string]any{"1000000": 1e6, "12345678901": 12345678901.0, "0.25": 0.25, "": nil, "x": "x", "true": true} {
		if got := plainText(v); got != want {
			t.Errorf("plainText(%v) = %q, want %q", v, got, want)
		}
	}
	if got := cell("en", 1234567.5); got != "1234567.5" {
		t.Errorf("cell = %q", got)
	}
	if h, _ := reportPreview("en", "linkhop", &Manifest{ContentTypes: []ContentType{{Type: "link"}}}, true, map[string]any{"id": 7.0, "subject": map[string]any{"type": "link", "id": 1e6}}); !strings.Contains(string(h), "/content/link/1000000") {
		t.Errorf("report subject: %s", h)
	}
}
