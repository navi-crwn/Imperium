package app

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func pageURL(path string, values url.Values, without ...string) string {
	q := url.Values{}
	for key, list := range values {
		if key != "refresh" && !contains(without, key) {
			q[key] = append([]string(nil), list...)
		}
	}
	if encoded := q.Encode(); encoded != "" {
		return path + "?" + encoded
	}
	return path
}

// cursorURL is the next page: the current cursor goes on the "prev" trail (at most maxTrail entries), so the
// next page can go back one page without the app's API knowing about previous pages. "-" stands for the first page.
func cursorURL(path string, values url.Values, cursor string) string {
	q := url.Values{}
	for key, list := range values {
		if key != "cursor" && key != "prev" && key != "refresh" {
			q[key] = append([]string(nil), list...)
		}
	}
	trail := append([]string(nil), values["prev"]...)
	here := values.Get("cursor")
	if here == "" {
		here = "-"
	}
	trail = append(trail, here)
	if len(trail) > maxTrail {
		trail = trail[len(trail)-maxTrail:]
	}
	q["prev"] = trail
	q.Set("cursor", cursor)
	return path + "?" + q.Encode()
}

const maxTrail = 50

// prevURL is the page before this one, from the "prev" trail; "" on the first page. A page reached without a
// trail (an old bookmark) goes back to the first page.
func prevURL(path string, values url.Values) string {
	if values.Get("cursor") == "" {
		return ""
	}
	trail := values["prev"]
	if len(trail) == 0 {
		return pageURL(path, values, "cursor", "prev")
	}
	last := trail[len(trail)-1]
	q := url.Values{}
	for key, list := range values {
		if key != "cursor" && key != "prev" && key != "refresh" {
			q[key] = append([]string(nil), list...)
		}
	}
	if len(trail) > 1 {
		q["prev"] = append([]string(nil), trail[:len(trail)-1]...)
	}
	if last != "-" {
		q.Set("cursor", last)
	}
	return pageURL(path, q)
}

// pageNumber is this page's number from the trail (1 on the first page), or 0 when it is not known.
func pageNumber(values url.Values) int {
	if values.Get("cursor") == "" {
		return 1
	}
	if n := len(values["prev"]); n > 0 && n < maxTrail {
		return n + 1
	}
	return 0
}

func versionLabel(l, version string) string {
	if version == "dev" {
		return tl(l, "version.dev")
	}
	return version
}

// since renders a relative time in the configured catalogue language.
func since(l string, t time.Time) string {
	if t.IsZero() || t.Unix() <= 0 {
		return "\u2013" // en dash; escaped so the source carries no byte-order surprises
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return tl(l, "since.now")
	case d < time.Hour:
		return fmt.Sprintf(tl(l, "since.min"), int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf(tl(l, "since.hour"), int(d.Hours()))
	default:
		return fmt.Sprintf(tl(l, "since.day"), int(d.Hours()/24))
	}
}

// dateWithZone renders an instant in UTC with the zone spelled out, and the raw
// instant in a datetime attribute so the browser can show it in the reader's own
// zone. Times used to appear in the server's zone (CET) with no label at all.
func dateWithZone(l string, t time.Time) template.HTML {
	if t.IsZero() || t.Unix() <= 0 {
		return template.HTML("<span class=\"muted\">–</span>")
	}
	utc := t.UTC()
	return template.HTML(fmt.Sprintf(
		`<time datetime="%s" data-utc-label="%s">%s</time> <span class="time-zone">%s</span>`,
		utc.Format(time.RFC3339), template.HTMLEscapeString(tl(l, "time.utc")),
		utc.Format("2006-01-02 15:04"), template.HTMLEscapeString(tl(l, "time.utc"))))
}

// datesz is dateWithZone for a timestamp that arrives as text from another app,
// which may be RFC 3339 or already formatted. Unparseable text is shown as it
// came, so nothing disappears.
func datesz(l, v string) template.HTML {
	v = strings.TrimSpace(v)
	if v == "" {
		return template.HTML("<span class=\"muted\">–</span>")
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, v); err == nil {
			return dateWithZone(l, t)
		}
	}
	return template.HTML(template.HTMLEscapeString(v))
}

// thousandsSep is the digit-group separator of each language: "1,532" in English, "1.532" in Indonesian.
var thousandsSep = map[string]string{"en": ",", "zh-CN": ",", "ja": ",", "de": ".", "id": ".", "pt-BR": ".", "es": ".", "fr": "\u202f", "ru": "\u00a0"}

// humanIntL writes n with the thousands separator of language l.
func humanIntL(l string, n int64) string {
	sep, ok := thousandsSep[l]
	if !ok {
		sep = ","
	}
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var out []string
	for len(s) > 3 {
		out = append([]string{s[len(s)-3:]}, out...)
		s = s[:len(s)-3]
	}
	if len(out) > 0 {
		s += sep + strings.Join(out, sep)
	}
	if neg {
		s = "-" + s
	}
	return s
}

// humanAnyL formats any integer-ish value with the thousands separator of language l.
func humanAnyL(l string, v any) string {
	switch x := v.(type) {
	case int:
		return humanIntL(l, int64(x))
	case int64:
		return humanIntL(l, x)
	case float64:
		return humanIntL(l, int64(x))
	case string:
		return x
	default:
		return fmt.Sprint(v)
	}
}

// plainText is a value from an app's answer as text: numbers in full, where fmt writes 1e+06 for a million.
func plainText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

func jsonPretty(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return ""
	}
	return string(b)
}

func parseTime(s string) time.Time {
	for _, l := range []string{time.RFC3339, "2006-01-02T15:04:05.000000Z", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(l, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// humanBytes formats a byte count: 0 B, 12,3 KB, 4,5 GB.
func humanBytes(v any) string {
	var n int64
	switch x := v.(type) {
	case int:
		n = int64(x)
	case int64:
		n = x
	case float64:
		n = int64(x)
	case int32:
		n = int64(x)
	case uint64:
		n = int64(x)
	default:
		return fmt.Sprint(v)
	}
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// dayOf keeps the date of an ISO timestamp ("2026-10-28T07:40:00Z" gives "2026-10-28").
func dayOf(v any) string {
	s := str(v)
	if len(s) >= 10 && s[4] == '-' && s[7] == '-' {
		return s[:10]
	}
	return s
}

// returnTo is where an action sends the browser afterwards: the page it was started from (the Referer, when it is
// on this host), else def. Only local paths are followed.
func returnTo(r *http.Request, def string) string {
	if ref := r.Referer(); ref != "" {
		if u, err := url.Parse(ref); err == nil && u.Host == r.Host && strings.HasPrefix(u.Path, "/") {
			return safeNext(u.RequestURI())
		}
	}
	return def
}
