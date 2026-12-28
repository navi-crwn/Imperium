package app

import (
	"bytes"
	"encoding/json"
	"net/netip"
	"strings"

	"github.com/navi-crwn/imperium/internal/db"
)

// The IP address of a person (who uploaded, who reported, who signed in) is for owners and admins only. The rule is
// kept in one place: send runs every answer of an app through withoutAddresses before a page sees it, so a new page,
// a table or a raw answer cannot show what the fields above it leave out.

// seesAddresses says whether this session may see people's IP addresses.
func seesAddresses(s *db.Session) bool { return s != nil && isAdmin(s) }

// canSeeExt: LinkHop's and PixelHop's list of blocked addresses is nothing but addresses, so it follows the same rule.
func canSeeExt(s *db.Session, ext string) bool { return ext != "ip" || seesAddresses(s) }

// withoutAddresses is the answer without the fields that hold an IP address. An answer it cannot read is left out.
func withoutAddresses(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return raw
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return nil
	}
	v, _ = dropAddresses(v)
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if enc.Encode(v) != nil {
		return nil
	}
	return bytes.TrimSpace(out.Bytes())
}

// dropAddresses takes the addresses out of a decoded answer: fields named after one (ip, uploader_ip) and fields
// that hold nothing but one (the target of a ban in HOP ID's log). keep is false when nothing is left of v itself.
func dropAddresses(v any) (out any, keep bool) {
	switch x := v.(type) {
	case string:
		return x, !isAddress(x)
	case []any:
		kept := make([]any, 0, len(x))
		for _, e := range x {
			if e, ok := dropAddresses(e); ok {
				kept = append(kept, e)
			}
		}
		return kept, true
	case map[string]any:
		for k, e := range x {
			if k == "id" || k == "slug" || k == "title" || k == "name" { // somebody may call a picture 1.1.1.1
				continue
			}
			if e, ok := dropAddresses(e); ok && !(isIPKey(k) && holdsText(e)) {
				x[k] = e
			} else {
				delete(x, k)
			}
		}
	}
	return v, true
}

// holdsText leaves switches and numbers alone: NoteHop's ip_allow only says that a note has a list.
func holdsText(v any) bool {
	switch v.(type) {
	case bool, json.Number, float64, nil:
		return false
	}
	return true
}

// isIPKey is a field that carries a network address (ip, uploader_ip, last_ip).
func isIPKey(k string) bool {
	return k == "ip" || strings.HasSuffix(k, "_ip") || strings.HasPrefix(k, "ip_")
}

// isAddress says whether s is an IP address or a range of them, and nothing else.
func isAddress(s string) bool {
	s = strings.TrimSpace(s)
	if _, err := netip.ParseAddr(s); err == nil {
		return true
	}
	_, err := netip.ParsePrefix(s)
	return err == nil
}

// auditFor is a line of the activity log as this session may read it: an action on an address keeps its line, the
// address and the reader's own trail (from which address) go.
func auditFor(s *db.Session, e db.Audit) db.Audit {
	if seesAddresses(s) {
		return e
	}
	e.IP = ""
	if isAddress(e.Target) {
		e.Target = ""
	}
	if d, ok := dropAddresses(map[string]any(e.Detail)); ok && e.Detail != nil {
		e.Detail = d.(map[string]any)
	}
	return e
}
