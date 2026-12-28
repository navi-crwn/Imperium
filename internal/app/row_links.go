package app

import (
	"html/template"
	"net/url"
	"strings"
	"time"
)

// What a content row may link to and load.

// Picture is the small picture of an item, "" when there is none. NoteHop puts the first words of a public note in the
// same field: they are not an address, and a note that is nothing but an address must not make the reader's browser load it.
func (r row) Picture() string {
	if r.Type == "note" || !webURL(r.Preview) {
		return ""
	}
	return r.Preview
}

// thumb is the small picture in front of a row's name.
func (r row) thumb() string {
	if r.Picture() == "" {
		return ""
	}
	return `<img class="thumb sm" src="` + esc(r.Picture()) + `" alt=""> `
}

// openURL is the item's public address, "" when that page is known to answer "not found": the item has expired, a note
// was read as often as allowed, or its owner is suspended.
func (r row) openURL() string {
	if exp := parseWhen(str(r.Extra["expires"])); !exp.IsZero() && exp.Before(time.Now()) {
		return ""
	}
	if limit := numOf(r.Extra["max_views"]); limit > 0 && float64(r.Views) >= limit {
		return ""
	}
	if r.Owner != nil && str(r.Owner["status"]) == "suspended" {
		return ""
	}
	return r.URL
}

func numOf(v any) float64 {
	n, _ := v.(float64)
	return n
}

// subjectLink links the subject of a finding to its page in Imperium, or is plain text when there is none: LinkHop also
// reports single blocks of a bio page (bio_link), and a person is under People.
func subjectLink(app string, m *Manifest, people bool, typ, id, name string) template.HTML {
	switch {
	case typ == "user" && people:
		return hLink("/users/"+url.PathEscape(id), name)
	case typ != "user" && m != nil && m.ContentType(typ) != nil:
		return hLink("/apps/"+app+"/content/"+url.PathEscape(typ)+"/"+url.PathEscape(id), name)
	}
	return txt(name)
}

// itemName is what to call an item in a title: its own title, else its id.
func itemName(it row, id string) string {
	if t := strings.TrimSpace(it.Title); t != "" {
		return t
	}
	return id
}

// reportLine is one report in the short list of an app's page: what was reported, then why.
func reportLine(l, app string, m *Manifest, people bool, row map[string]any) template.HTML {
	what, _ := reportPreview(l, app, m, people, row)
	why := strings.Join(strings.Fields(str(row["reason"])+" "+str(row["summary"])+" "+str(row["note"])), " ")
	return what + template.HTML(` <span class="muted">`+esc(why)+`</span>`)
}
