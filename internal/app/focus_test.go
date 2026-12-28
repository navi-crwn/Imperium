package app

import (
	"io/fs"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/navi-crwn/imperium/cmd/imperium/webfs"
)

// contrast is the WCAG ratio of two colours written as #rgb or #rrggbb.
func contrast(a, b string) float64 {
	lum := func(s string) float64 {
		s = strings.TrimPrefix(s, "#")
		if len(s) == 3 {
			s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
		}
		n, _ := strconv.ParseUint(s, 16, 32)
		out := 0.0
		for i, w := range []float64{0.2126, 0.7152, 0.0722} {
			v := float64(n>>(16-8*i)&255) / 255
			if v <= 0.03928 {
				v /= 12.92
			} else {
				v = math.Pow((v+0.055)/1.055, 2.4)
			}
			out += w * v
		}
		return out
	}
	x, y := lum(a), lum(b)
	return (math.Max(x, y) + 0.05) / (math.Min(x, y) + 0.05)
}

// Who uses the keyboard has to see where they are: a solid line of 2 px that stands out 3 : 1 or more on every
// background of every theme. It used to be a shadow of the accent at a third of its strength (1.6 to 2.3 : 1).
func TestKeyboardFocusStandsOut(t *testing.T) {
	b, err := fs.ReadFile(webfs.FS, "web/static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	if !strings.Contains(css, ":root{--hop-focus:var(--accent)}:focus-visible{outline:2px solid var(--hop-focus);") {
		t.Error("the line around the focused element is gone")
	}
	for _, gone := range []string{"outline:none", "outline: none", "outline:0"} {
		if strings.Contains(css, gone) {
			t.Errorf("app.css has %q: something can be focused without a sign", gone)
		}
	}
	themes := 0
	for _, m := range regexp.MustCompile(`([^{}]*)\{([^{}]*--bg:#[^{}]*)\}`).FindAllStringSubmatch(css, -1) {
		get := func(name string) string {
			if c := regexp.MustCompile(name + `:(#[0-9a-f]{3,6})\b`).FindStringSubmatch(m[2]); c != nil {
				return c[1]
			}
			return ""
		}
		focus := get("--accent")
		if focus == "" { // the plain look changes the backgrounds only
			focus = map[bool]string{true: "#8b9cff", false: "#4f46e5"}[contrast(get("--bg"), "#fff") > 5]
		}
		for _, on := range []string{"--bg", "--panel", "--panel2"} {
			if c := get(on); c != "" && contrast(focus, c) < 3 {
				t.Errorf("%s: focus %s on %s %s is %.1f : 1", strings.TrimSpace(m[1]), focus, on, c, contrast(focus, c))
			}
		}
		themes++
	}
	if themes < 9 {
		t.Errorf("only %d themes were measured", themes)
	}
}

// After signing out, Back must not show a page of the person who was here: nothing of it is kept in the browser.
func TestSignedInPagesAreNotKept(t *testing.T) {
	_, _, c, srv := ownerApp(t)
	for _, path := range []string{"/", "/me", "/users", "/content", "/search?q=rani", "/api/search?q=rani", "/login", "/nothing-here"} {
		res, err := c.Get(srv + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "no-store") {
			t.Errorf("%s: Cache-Control %q", path, cc)
		}
	}
	// The script keeps one thing in the browser, whether the menu is folded in; it says nothing about the account.
	js, _ := fs.ReadFile(webfs.FS, "web/static/app.js")
	if n := strings.Count(string(js), "localStorage.setItem("); n != 1 || strings.Contains(string(js), "sessionStorage") || strings.Contains(string(js), "indexedDB") || strings.Contains(string(js), "serviceWorker") {
		t.Errorf("app.js keeps more in the browser than the menu's state (%d places): clear it at sign-out", n)
	}
}
