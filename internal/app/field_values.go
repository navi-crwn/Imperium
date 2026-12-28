package app

import (
	"html/template"
	"strings"
)

// The values an app sends with an item or in an extension's list, as a reader sees them: words in their language, dates
// with the zone, sizes with a unit, lists as lines. JSON stays in "Raw data".

// wordFields are the fields whose text is a word of the app's API ("frozen", "exact"), never something a person wrote.
var wordFields = []string{"status", "kind", "type", "mode", "action", "worker", "match_type", "block_type", "category", "embed_type", "content_warning"}

// codeFields are numbers that name something and are not counted: no separators ("307", not "3.07").
var codeFields = []string{"redirect_type", "note_id", "id"}

// known is the translated word for a value an app sends, if there is one.
func known(l, v string) (string, bool) {
	if s := keyLabel(l, v); s != plainWords(v) {
		return s, true
	}
	for _, p := range []string{"kpi.", "lbl.", "st."} { // the word is the same in this language
		if tl(l, p+v) != p+v {
			return tl(l, p+v), true
		}
	}
	return v, false
}

// fieldValue is one value as plain text.
func fieldValue(l, k string, v any) string {
	switch x := v.(type) {
	case string:
		if contains(wordFields, k) || k == "flags" || k == "features" {
			s, _ := known(l, x)
			return s
		}
		if k == "threat" { // Google's names: SOCIAL_ENGINEERING, MALWARE
			return keyLabel(l, strings.ToLower(x))
		}
	case float64:
		if contains(codeFields, k) {
			return plainText(x)
		}
		if isBytesKey(k) || k == "size" {
			return humanBytes(x)
		}
	case []any:
		var out []string
		for _, one := range x {
			if s := fieldValue(l, k, one); s != "" {
				out = append(out, s)
			}
		}
		sep := ", "
		if len(x) > 0 {
			if _, ok := x[0].(map[string]any); ok {
				sep = "; "
			}
		}
		return strings.Join(out, sep)
	case map[string]any:
		var out []string
		for _, f := range sortedAnyKeys(x) {
			if f == "id" || f == "sub" || f == "subject" || emptyValue(x[f]) { // numbers of the app, and the item itself
				continue
			}
			s := fieldValue(l, f, x[f])
			if b, ok := x[f].(bool); ok {
				s = onOff(l, b)
			}
			out = append(out, keyLabel(l, f)+": "+s)
		}
		return strings.Join(out, ", ")
	}
	return cell(l, v)
}

func onOff(l string, on bool) string {
	if on {
		return tl(l, "settings.on")
	}
	return tl(l, "settings.off")
}

// fieldHTML is the same value on a page: a date with its zone, an address with its buttons, a list with a line for each.
func fieldHTML(l, k string, v any) template.HTML {
	switch x := v.(type) {
	case bool:
		return txt(onOff(l, x))
	case string:
		if webURL(x) {
			return template.HTML(`<a href="`+esc(x)+`" target="_blank" rel="noopener">`+esc(x)+`</a> `) + visitButtons(l, x)
		}
		if isoTime(x) {
			return datesz(l, x)
		}
	case []any:
		if len(x) == 0 {
			return ""
		}
		if _, ok := x[0].(map[string]any); !ok {
			break
		}
		var b strings.Builder
		b.WriteString(`<ul class="rows">`)
		for _, one := range x {
			b.WriteString(`<li>` + esc(fieldValue(l, k, one)) + `</li>`)
		}
		b.WriteString(`</ul>`)
		return template.HTML(b.String())
	}
	return txt(fieldValue(l, k, v))
}

// isoTime tells a time an app wrote ("2027-01-31T08:00:00Z") from any other text.
func isoTime(s string) bool {
	return len(s) >= 19 && s[4] == '-' && s[10] == 'T' && !parseWhen(s).IsZero()
}
